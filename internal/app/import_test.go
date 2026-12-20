package app

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"strings"
	"testing"
	"time"
)

// upload mengirim file sebagai form-data key "file" ke endpoint import.
func (s *services) upload(filename string, content io.Reader, headers map[string]string) (int, map[string]any) {
	s.t.Helper()
	pr, pw := io.Pipe()
	mw := multipart.NewWriter(pw)
	go func() {
		part, err := mw.CreateFormFile("file", filename)
		if err == nil {
			_, err = io.Copy(part, content)
		}
		if err == nil {
			err = mw.Close()
		}
		pw.CloseWithError(err)
	}()
	req, _ := http.NewRequest(http.MethodPost, s.master.URL+"/api/v1/patients/import", pr)
	req.Header.Set("Content-Type", mw.FormDataContentType())
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		s.t.Fatal(err)
	}
	defer resp.Body.Close()
	var out struct {
		Data   map[string]any `json:"data"`
		Errors any            `json:"errors"`
	}
	_ = json.NewDecoder(resp.Body).Decode(&out)
	if out.Data == nil {
		out.Data = map[string]any{"errors": out.Errors}
	}
	return resp.StatusCode, out.Data
}

// nik membuat NIK 16 digit dan nomor BPJS 13 digit yang unik untuk nomor urut i.
func nik(prefix string, i int) (string, string) {
	return fmt.Sprintf("%s%010d", prefix, i), fmt.Sprintf("8%012d", i)
}

func TestImportPatients(t *testing.T) {
	s := startServices(t)
	admin := s.login("admin_menteng")

	csv := strings.Join([]string{
		"\ufeffNIK,no_bpjs,full_name,birth_date,gender,phone", // BOM dan huruf besar dari Excel tetap diterima
		"3171990000000001,8000000000001,Andi Import,1990-01-01,L,0812",
		"3171990000000002,8000000000002,Budi Import,1991-02-02,p,",   // gender huruf kecil diterima
		"12345,8000000000003,NIK Pendek,1990-01-01,L,",               // NIK salah
		"3171990000000004,8000000000004,Tanggal Salah,1990-13-40,L,", // tanggal salah
		"3171990000000005,8000000000005,Gender Salah,1990-01-01,X,",  // gender salah
		"3171990000000001,8000000000006,NIK Kembar,1990-01-01,L,",    // NIK sama dengan baris 2
		"3171990000000007,8000000000001,BPJS Kembar,1990-01-01,L,",   // BPJS sama dengan baris 2
		"3171011505900001,8000000000008,Sudah Ada,1990-01-01,L,",     // NIK sudah terdaftar (data contoh)
		"3171990000000009,8000000000009,Kolom Kurang,1990-01-01",     // jumlah kolom salah
		"3171990000000010,8000000000010,Cici Import,2000-10-10,P,0813",
	}, "\n") + "\n"

	status, data := s.upload("pasien.csv", strings.NewReader(csv), admin)
	if status != http.StatusOK {
		t.Fatalf("status = %d, data = %v", status, data)
	}
	if data["total_rows"] != 10.0 || data["imported"] != 3.0 || data["failed"] != 7.0 {
		t.Errorf("ringkasan = total %v, imported %v, failed %v", data["total_rows"], data["imported"], data["failed"])
	}
	errs, _ := data["errors"].([]any)
	lines := map[float64]string{}
	for _, raw := range errs {
		e := raw.(map[string]any)
		lines[e["line"].(float64)] = e["message"].(string)
		if n, _ := e["nik"].(string); n != "" && !strings.Contains(n, "*") {
			t.Errorf("NIK di ringkasan error tidak disamarkan: %s", n)
		}
	}
	for line, want := range map[float64]string{4: "NIK", 5: "tanggal", 6: "gender", 7: "baris 2", 8: "baris 2", 9: "sudah terdaftar", 10: "kolom"} {
		if !strings.Contains(strings.ToLower(lines[line]), strings.ToLower(want)) {
			t.Errorf("baris %v: pesan = %q, harus memuat %q", line, lines[line], want)
		}
	}

	// Semua pasien hasil import terikat ke tenant dari token.
	var count int64
	s.db.Raw("SELECT COUNT(*) FROM patients WHERE nik LIKE '317199%' AND tenant_id = ?", tenantMenteng).Scan(&count)
	if count != 3 {
		t.Errorf("pasien tersimpan di Menteng = %d, want 3", count)
	}
	var gender string
	s.db.Raw("SELECT gender FROM patients WHERE nik = '3171990000000002'").Scan(&gender)
	if gender != "P" {
		t.Errorf("gender disimpan %q, want P", gender)
	}
	s.want("Gambir tidak melihat", 404, http.MethodPost, s.master.URL+"/api/v1/patients/search", `{"nik":"3171990000000001"}`, s.login("admin_gambir"))
	var audits int64
	s.db.Raw("SELECT COUNT(*) FROM audit_logs WHERE action = 'IMPORT_PATIENTS' AND tenant_id = ?", tenantMenteng).Scan(&audits)
	if audits != 1 {
		t.Errorf("audit IMPORT_PATIENTS = %d, want 1", audits)
	}

	// File yang sama diimport lagi: semua baris valid sekarang sudah terdaftar.
	_, again := s.upload("pasien.csv", strings.NewReader(csv), admin)
	if again["imported"] != 0.0 {
		t.Errorf("import ulang menambah %v pasien", again["imported"])
	}
}

func TestImportPatientsRejected(t *testing.T) {
	s := startServices(t)
	admin := s.login("admin_menteng")
	good := "nik,no_bpjs,full_name,birth_date,gender\n3171990000000001,8000000000001,Andi,1990-01-01,L\n"

	cases := []struct {
		name, file, content string
		headers             map[string]string
		want                int
		has                 string
	}{
		{"petugas tidak boleh", "a.csv", good, s.login("loket_menteng"), 403, ""},
		{"tanpa token", "a.csv", good, nil, 401, ""},
		{"bukan .csv", "a.txt", good, admin, 400, ".csv"},
		{"file Excel diganti nama", "a.csv", "PK\x03\x04\x14\x00\x06\x00\x08\x00\x00\x00!\x00binary\x00\x00\x00", admin, 400, ".csv"},
		{"kolom tidak dikenal", "a.csv", "nik,no_bpjs,full_name,birth_date,gender,bpjs_active\n", admin, 400, "bpjs_active"},
		{"kolom wajib hilang", "a.csv", "nik,full_name,birth_date,gender\n", admin, 400, "no_bpjs"},
		{"kolom ganda", "a.csv", "nik,nik,no_bpjs,full_name,birth_date,gender\n", admin, 400, "dua kali"},
		{"file kosong", "a.csv", "", admin, 400, ""},
		{"hanya judul", "a.csv", "nik,no_bpjs,full_name,birth_date,gender\n", admin, 400, "tidak berisi data"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			status, data := s.upload(tc.file, strings.NewReader(tc.content), tc.headers)
			if status != tc.want {
				t.Fatalf("status = %d, want %d (%v)", status, tc.want, data)
			}
			if raw, _ := json.Marshal(data); !strings.Contains(string(raw), tc.has) {
				t.Errorf("respons tidak memuat %q: %s", tc.has, raw)
			}
		})
	}

	// Baris panjang (alamat 300 huruf) supaya 20 MB terlampaui sebelum batas 100.000 baris.
	bigCSV := func(prefix string) []byte {
		var b bytes.Buffer
		b.WriteString("nik,no_bpjs,full_name,birth_date,gender,address\n")
		address := strings.Repeat("x", 300)
		for i := 0; b.Len() < 21<<20; i++ {
			n, bp := nik(prefix, i)
			fmt.Fprintf(&b, "%s,%s,Pasien Besar,1990-01-01,L,%s\n", n, bp, address)
		}
		return b.Bytes()
	}

	t.Run("lebih dari 20 MB, ukuran dikirim di header", func(t *testing.T) {
		// Seperti Postman: Content-Length diketahui, jadi ditolak sebelum ada yang disimpan.
		var body bytes.Buffer
		mw := multipart.NewWriter(&body)
		part, _ := mw.CreateFormFile("file", "besar.csv")
		_, _ = part.Write(bigCSV("317197"))
		_ = mw.Close()
		req, _ := http.NewRequest(http.MethodPost, s.master.URL+"/api/v1/patients/import", bytes.NewReader(body.Bytes()))
		req.Header.Set("Content-Type", mw.FormDataContentType())
		req.Header.Set("Authorization", admin["Authorization"])
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		resp.Body.Close()
		if resp.StatusCode != http.StatusRequestEntityTooLarge {
			t.Errorf("status = %d, want 413", resp.StatusCode)
		}
		var saved int64
		s.db.Raw("SELECT COUNT(*) FROM patients WHERE nik LIKE '317197%'").Scan(&saved)
		if saved != 0 {
			t.Errorf("file terlalu besar tetap menyimpan %d pasien", saved)
		}
	})

	t.Run("lebih dari 20 MB, dikirim streaming tanpa ukuran", func(t *testing.T) {
		status, data := s.upload("besar.csv", bytes.NewReader(bigCSV("317196")), admin)
		if status != http.StatusRequestEntityTooLarge {
			t.Fatalf("status = %d, want 413", status)
		}
		// Batch yang sudah tersimpan dilaporkan, supaya admin tahu import berhenti di tengah.
		raw, _ := json.Marshal(data)
		if !strings.Contains(string(raw), "imported_before_stop") {
			t.Errorf("respons tidak menyebut jumlah yang sudah tersimpan: %s", raw)
		}
	})

	t.Run("form-data tanpa key file", func(t *testing.T) {
		var body bytes.Buffer
		mw := multipart.NewWriter(&body)
		_ = mw.WriteField("foto", "x")
		_ = mw.Close()
		headers := map[string]string{"Content-Type": mw.FormDataContentType()}
		for k, v := range admin {
			headers[k] = v
		}
		status, _ := s.call(http.MethodPost, s.master.URL+"/api/v1/patients/import", body.String(), headers)
		if status != http.StatusBadRequest {
			t.Errorf("status = %d, want 400", status)
		}
	})

	var count int64
	s.db.Raw("SELECT COUNT(*) FROM patients WHERE nik LIKE '317199%'").Scan(&count)
	if count != 0 {
		t.Errorf("file yang ditolak tetap menyimpan %d pasien", count)
	}
}

// 100.000 baris: dibaca streaming, diproses worker pool, disimpan per 500 baris.
// Dilewati dengan go test -short karena butuh beberapa detik.
func TestImport100kPatients(t *testing.T) {
	if testing.Short() {
		t.Skip("dilewati pada -short")
	}
	s := startServices(t)
	pr, pw := io.Pipe()
	go func() {
		_, _ = io.WriteString(pw, "nik,no_bpjs,full_name,birth_date,gender\n")
		for i := range 100_000 {
			n, b := nik("317298", i)
			g := "L"
			if i%2 == 1 {
				g = "P"
			}
			if i%10_000 == 0 {
				n = "123" // satu dari 10.000 baris sengaja salah
			}
			fmt.Fprintf(pw, "%s,%s,Pasien Massal %d,1990-01-01,%s\n", n, b, i, g)
		}
		pw.Close()
	}()

	start := time.Now()
	status, data := s.upload("massal.csv", pr, s.login("admin_menteng"))
	if status != http.StatusOK {
		t.Fatalf("status = %d, data = %v", status, data)
	}
	t.Logf("100.000 baris selesai dalam %v dengan %v worker", time.Since(start).Round(time.Millisecond), data["workers"])
	if data["total_rows"] != 100_000.0 || data["imported"] != 99_990.0 || data["failed"] != 10.0 {
		t.Errorf("ringkasan = total %v, imported %v, failed %v", data["total_rows"], data["imported"], data["failed"])
	}
	var count int64
	s.db.Raw("SELECT COUNT(*) FROM patients WHERE nik LIKE '317298%'").Scan(&count)
	if count != 99_990 {
		t.Errorf("tersimpan %d, want 99990", count)
	}
}
