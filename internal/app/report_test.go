package app

import (
	"GoLang/pkg/validator"
	"bytes"
	"compress/zlib"
	"io"
	"net/http"
	"regexp"
	"strings"
	"testing"
	"time"
)

// download mengambil isi mentah respons (PDF), bukan JSON.
func (s *services) download(url string, headers map[string]string) (int, http.Header, []byte) {
	s.t.Helper()
	req, _ := http.NewRequest(http.MethodGet, url, nil)
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		s.t.Fatal(err)
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(resp.Body)
	return resp.StatusCode, resp.Header, body
}

// textOfPDF membuka stream terkompresi di PDF agar teks yang tergambar bisa diperiksa.
func textOfPDF(pdf []byte) string {
	var out strings.Builder
	for _, s := range regexp.MustCompile(`(?s)stream\r?\n(.*?)\r?\nendstream`).FindAllSubmatch(pdf, -1) {
		if r, err := zlib.NewReader(bytes.NewReader(s[1])); err == nil {
			data, _ := io.ReadAll(r)
			out.Write(data)
		}
	}
	return out.String()
}

func TestVisitReportPDF(t *testing.T) {
	out := captureLogs(t)
	s := startServices(t)
	loket, admin := s.login("loket_menteng"), s.login("admin_menteng")
	doctor, patient := s.list("/api/v1/doctors", loket)[0], s.list("/api/v1/patients", loket)[0]
	s.want("daftar", 201, http.MethodPost, s.visit.URL+"/api/v1/visits", registerBody(patient, doctor), loket)

	var p struct {
		FullName string
		NIK      string `gorm:"column:nik"`
	}
	s.db.Raw("SELECT full_name, nik FROM patients WHERE id = ?", patient.ID).Scan(&p)
	today := time.Now().In(time.FixedZone("WIB", 7*3600)).Format(time.DateOnly)
	url := s.visit.URL + "/api/v1/reports/visits/pdf?start_date=" + today + "&end_date=" + today

	code, header, pdf := s.download(url, admin)
	if code != http.StatusOK || header.Get("Content-Type") != "application/pdf" || !bytes.HasPrefix(pdf, []byte("%PDF-")) {
		t.Fatalf("status = %d, Content-Type = %q, awal = %q", code, header.Get("Content-Type"), pdf[:min(len(pdf), 60)])
	}
	text := textOfPDF(pdf)
	for _, want := range []string{"Puskesmas Kecamatan Menteng", p.FullName, validator.MaskNIK(p.NIK), "Terdaftar"} {
		if !strings.Contains(text, want) {
			t.Errorf("PDF tidak memuat %q", want)
		}
	}
	if strings.Contains(text, p.NIK) || bytes.Contains(pdf, []byte(p.NIK)) {
		t.Error("NIK asli tidak boleh ada di PDF")
	}

	// Puskesmas lain mendapat laporannya sendiri, tanpa pasien Menteng.
	code, _, pdf = s.download(url, s.login("admin_gambir"))
	if gambir := textOfPDF(pdf); code != 200 || strings.Contains(gambir, p.FullName) || !strings.Contains(gambir, "Tidak ada kunjungan") {
		t.Errorf("laporan Gambir: status %d, memuat pasien Menteng = %v", code, strings.Contains(gambir, p.FullName))
	}

	jalankan(t, s, []kasus{
		{"petugas", 403, http.MethodGet, url, "", loket, ""},
		{"dokter", 403, http.MethodGet, url, "", s.login("dokter_menteng"), ""},
		{"tanpa token", 401, http.MethodGet, url, "", nil, ""},
		{"lebih dari 31 hari", 400, http.MethodGet, s.visit.URL + "/api/v1/reports/visits/pdf?start_date=2026-01-01&end_date=2026-03-01", "", admin, ""},
		{"tanggal terbalik", 400, http.MethodGet, s.visit.URL + "/api/v1/reports/visits/pdf?start_date=2026-12-20&end_date=2026-12-01", "", admin, ""},
	})

	var audits int64
	s.db.Table("audit_logs").Where("action = ?", "EXPORT_VISIT_REPORT").Count(&audits)
	if audits != 2 {
		t.Errorf("audit ekspor = %d, mau 2 (Menteng dan Gambir)", audits)
	}
	if strings.Contains(out.String(), p.NIK) {
		t.Error("NIK asli bocor ke log")
	}

	// master-svc mati: laporan tidak bisa diberi nama, jadi 503, bukan PDF setengah jadi.
	s.stopMasterGRPC()
	s.want("master mati", 503, http.MethodGet, url, "", admin)
}
