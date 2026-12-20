package app

import (
	"GoLang/internal/contract"
	"GoLang/pkg/middleware"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"sync"
	"testing"
)

// File ini memuat 8 skenario wajib Hari 4, masing-masing dengan kasus positif dan negatif.
// Semua:       go test -v -run Skenario ./internal/app
// Satu saja:   go test -v -run Skenario4 ./internal/app

type kasus struct {
	name    string
	want    int
	method  string
	url     string
	body    string
	headers map[string]string
	has     string // potongan teks yang wajib ada di data respons
}

// jalankan mengirim setiap kasus secara berurutan, karena kasus berikutnya bisa memakai hasil sebelumnya.
func jalankan(t *testing.T, s *services, tests []kasus) {
	t.Helper()
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			status, data := s.call(tc.method, tc.url, tc.body, tc.headers)
			if status != tc.want {
				t.Fatalf("status = %d, want %d", status, tc.want)
			}
			if !strings.Contains(string(data), tc.has) {
				t.Fatalf("data tidak memuat %q: %s", tc.has, data)
			}
		})
	}
}

// kunjunganBaru mendaftarkan satu pasien dan mengembalikan ID kunjungan serta dokternya.
func kunjunganBaru(s *services) (visitID string, doctor person) {
	s.t.Helper()
	loket := s.login("loket_menteng")
	doctor = s.list("/api/v1/doctors", loket)[0]
	patient := s.list("/api/v1/patients", loket)[0]
	v := s.want("daftar", 201, http.MethodPost, s.visit.URL+"/api/v1/visits", registerBody(patient, doctor), loket)
	return v["id"].(string), doctor
}

func bodyPasien(nik, bpjs string) string {
	return `{"nik":"` + nik + `","no_bpjs":"` + bpjs + `","full_name":"Pasien Skenario","birth_date":"1990-01-01","gender":"L"}`
}

func TestSkenario1Login(t *testing.T) {
	s := startServices(t)
	if err := s.db.Exec("UPDATE users SET is_active = false WHERE username = 'apoteker_gambir'").Error; err != nil {
		t.Fatal(err)
	}
	url := s.master.URL + "/api/v1/auth/login"
	body := func(username, password string) string {
		return `{"username":"` + username + `","password":"` + password + `"}`
	}
	jalankan(t, s, []kasus{
		{"positif: login benar", 200, http.MethodPost, url, body("loket_menteng", "Puskesmas123!"), nil, `"role":"PETUGAS"`},
		{"positif: token bisa dipakai", 200, http.MethodGet, s.master.URL + "/api/v1/patients", "", s.login("loket_menteng"), ""},
		{"negatif: password salah", 401, http.MethodPost, url, body("loket_menteng", "salah"), nil, ""},
		{"negatif: username tidak ada", 401, http.MethodPost, url, body("tidak_ada", "Puskesmas123!"), nil, ""},
		{"negatif: akun nonaktif", 401, http.MethodPost, url, body("apoteker_gambir", "Puskesmas123!"), nil, ""},
		{"negatif: password kosong", 400, http.MethodPost, url, body("loket_menteng", ""), nil, ""},
	})
}

func TestSkenario2Pasien(t *testing.T) {
	s := startServices(t)
	loket, gambir := s.login("loket_menteng"), s.login("admin_gambir")
	url := s.master.URL + "/api/v1/patients"
	const nik, bpjs = "3171010101900099", "0009998887776"
	jalankan(t, s, []kasus{
		{"positif: tambah pasien", 201, http.MethodPost, url, bodyPasien(nik, bpjs), loket, `"nik_masked":"3171********0099"`},
		{"positif: cari NIK", 200, http.MethodPost, url + "/search", `{"nik":"` + nik + `"}`, loket, `"nik_masked":"3171********0099"`},
		{"positif: cari BPJS tersamarkan", 200, http.MethodPost, url + "/search-bpjs", `{"no_bpjs":"` + bpjs + `"}`, loket, `"no_bpjs_masked":"0009*****7776"`},
		{"negatif: NIK 15 digit", 400, http.MethodPost, url, bodyPasien(nik[:15], "0009998887777"), loket, ""},
		{"negatif: NIK berisi huruf", 400, http.MethodPost, url, bodyPasien(nik[:15]+"A", "0009998887777"), loket, ""},
		{"negatif: NIK ganda", 409, http.MethodPost, url, bodyPasien(nik, "0009998887777"), loket, ""},
		{"negatif: NIK tidak ditemukan", 404, http.MethodPost, url + "/search", `{"nik":"9999999999999999"}`, loket, ""},
		{"negatif: dicari puskesmas lain", 404, http.MethodPost, url + "/search", `{"nik":"` + nik + `"}`, gambir, ""},
	})
}

func TestSkenario3Pendaftaran(t *testing.T) {
	s := startServices(t)
	loket := s.login("loket_menteng")
	doctors, patients := s.list("/api/v1/doctors", loket), s.list("/api/v1/patients", loket)
	doctor := doctors[0]
	url := s.visit.URL + "/api/v1/visits"
	var other person
	for _, d := range doctors {
		if d.ClinicID != doctor.ClinicID {
			other = d
		}
	}
	if other.ID == "" {
		t.Fatal("data contoh harus punya dokter di dua poli")
	}
	jalankan(t, s, []kasus{
		{"positif: pasien pertama A-001", 201, http.MethodPost, url, registerBody(patients[0], doctor), loket, `"queue_code":"A-001"`},
		{"positif: pasien kedua A-002", 201, http.MethodPost, url, registerBody(patients[1], doctor), loket, `"queue_code":"A-002"`},
		{"negatif: daftar dua kali di hari yang sama", 409, http.MethodPost, url, registerBody(patients[0], doctor), loket, ""},
		{"negatif: dokter bukan dari poli itu", 400, http.MethodPost, url, registerBody(patients[0], person{ID: doctor.ID, ClinicID: other.ClinicID}), loket, ""},
		{"negatif: pasien tidak ada", 404, http.MethodPost, url, registerBody(person{ID: "00000000-0000-4000-8000-000000000001"}, doctor), loket, ""},
	})
}

func TestSkenario4Pemeriksaan(t *testing.T) {
	s := startServices(t)
	perawat := s.login("perawat_menteng")
	visitID, _ := kunjunganBaru(s)
	url := s.visit.URL + "/api/v1/visits/" + visitID + "/vital-signs"
	jalankan(t, s, []kasus{
		{"negatif: suhu 65 derajat", 400, http.MethodPost, url, strings.Replace(ttvBody, "38.5", "65", 1), perawat, ""},
		{"negatif: keluhan kosong", 400, http.MethodPost, url, strings.Replace(ttvBody, "demam", "", 1), perawat, ""},
		{"positif: TTV normal", 201, http.MethodPost, url, ttvBody, perawat, `"status":"` + contract.StatusTTVDone + `"`},
		{"negatif: TTV diisi dua kali", 409, http.MethodPost, url, ttvBody, perawat, ""},
	})
}

func TestSkenario5Diagnosis(t *testing.T) {
	s := startServices(t)
	perawat, dokter := s.login("perawat_menteng"), s.login("dokter_menteng")
	visitID, doctor := kunjunganBaru(s)
	otherDoctor := s.list("/api/v1/doctors", dokter)[1]
	url := s.medical.URL + "/api/v1/visits/" + visitID + "/diagnoses"
	jalankan(t, s, []kasus{
		{"negatif: sebelum TTV", 409, http.MethodPost, url, diagnosisBody(doctor.ID), dokter, ""},
		{"persiapan: isi TTV", 201, http.MethodPost, s.visit.URL + "/api/v1/visits/" + visitID + "/vital-signs", ttvBody, perawat, ""},
		{"negatif: kode ICD-10 salah", 400, http.MethodPost, url, strings.Replace(diagnosisBody(doctor.ID), "j00", "flu", 1), dokter, ""},
		{"negatif: bukan dokter pemeriksa", 403, http.MethodPost, url, diagnosisBody(otherDoctor.ID), dokter, ""},
		{"positif: setelah TTV", 201, http.MethodPost, url, diagnosisBody(doctor.ID), dokter, `"visit_status":"` + contract.StatusExamined + `"`},
		{"negatif: diagnosis kedua", 409, http.MethodPost, url, diagnosisBody(doctor.ID), dokter, ""},
	})
}

func TestSkenario6Resep(t *testing.T) {
	s := startServices(t)
	perawat, dokter, apoteker := s.login("perawat_menteng"), s.login("dokter_menteng"), s.login("apoteker_menteng")
	visitID, doctor := kunjunganBaru(s)
	medical := s.medical.URL + "/api/v1/visits/" + visitID
	url := medical + "/prescriptions"
	jalankan(t, s, []kasus{
		{"persiapan: isi TTV", 201, http.MethodPost, s.visit.URL + "/api/v1/visits/" + visitID + "/vital-signs", ttvBody, perawat, ""},
		{"negatif: sebelum diagnosis", 409, http.MethodPost, url, prescriptionBody(doctor.ID, goodItems), dokter, ""},
		{"persiapan: isi diagnosis", 201, http.MethodPost, medical + "/diagnoses", diagnosisBody(doctor.ID), dokter, ""},
		{"negatif: belum ada resep", 404, http.MethodGet, url, "", apoteker, ""},
		{"negatif: items kosong", 400, http.MethodPost, url, prescriptionBody(doctor.ID, `[]`), dokter, ""},
		{"negatif: quantity 0", 400, http.MethodPost, url, prescriptionBody(doctor.ID, strings.Replace(goodItems, "10}", "0}", 1)), dokter, ""},
		{"positif: resep terbit", 201, http.MethodPost, url, prescriptionBody(doctor.ID, goodItems), dokter, `"visit_status":"` + contract.StatusCompleted + `"`},
		{"positif: apoteker membaca resep", 200, http.MethodGet, url, "", apoteker, "Paracetamol"},
		{"negatif: resep kedua", 409, http.MethodPost, url, prescriptionBody(doctor.ID, goodItems), dokter, ""},
	})
}

// Matriks lengkap semua rute dan role ada di TestRBACMatrix; di sini contoh 401 dan 403 per role.
func TestSkenario7HakAkses(t *testing.T) {
	s := startServices(t)
	visitID, doctor := kunjunganBaru(s)
	master, visit := s.master.URL+"/api/v1", s.visit.URL+"/api/v1/visits"
	medical := s.medical.URL + "/api/v1/visits/" + visitID
	searchBPJS, nomor := master+"/patients/search-bpjs", `{"no_bpjs":"9999999999999"}`
	role := func(name string) map[string]string { return s.as(tenantMenteng, name) }
	lintas := role(middleware.RolePetugas)
	lintas["X-Tenant-ID"] = tenantGambir

	jalankan(t, s, []kasus{
		{"positif: ADMIN membaca audit", 200, http.MethodGet, master + "/audit-logs", "", role(middleware.RoleAdmin), ""},
		{"negatif: tanpa token 401", 401, http.MethodGet, master + "/patients", "", nil, ""},
		{"negatif: token palsu 401", 401, http.MethodGet, master + "/patients", "", map[string]string{"Authorization": "Bearer abc"}, ""},
		{"negatif: PETUGAS membaca audit 403", 403, http.MethodGet, master + "/audit-logs", "", role(middleware.RolePetugas), ""},
		{"negatif: PETUGAS mengisi TTV 403", 403, http.MethodPost, visit + "/" + visitID + "/vital-signs", ttvBody, role(middleware.RolePetugas), ""},
		{"negatif: PERAWAT mengisi diagnosis 403", 403, http.MethodPost, medical + "/diagnoses", diagnosisBody(doctor.ID), role(middleware.RolePerawat), ""},
		{"negatif: APOTEKER menulis resep 403", 403, http.MethodPost, medical + "/prescriptions", prescriptionBody(doctor.ID, goodItems), role(middleware.RoleApoteker), ""},
		// 404 berarti lolos pemeriksaan hak akses, nomornya saja yang tidak terdaftar.
		{"positif: PETUGAS boleh cari BPJS", 404, http.MethodPost, searchBPJS, nomor, role(middleware.RolePetugas), ""},
		{"positif: ADMIN boleh cari BPJS", 404, http.MethodPost, searchBPJS, nomor, role(middleware.RoleAdmin), ""},
		{"negatif: PERAWAT cari BPJS 403", 403, http.MethodPost, searchBPJS, nomor, role(middleware.RolePerawat), ""},
		{"negatif: DOKTER cari BPJS 403", 403, http.MethodPost, searchBPJS, nomor, role(middleware.RoleDokter), ""},
		{"negatif: APOTEKER cari BPJS 403", 403, http.MethodPost, searchBPJS, nomor, role(middleware.RoleApoteker), ""},
		{"negatif: cari BPJS lintas puskesmas 403", 403, http.MethodPost, searchBPJS, nomor, lintas, ""},
		{"negatif: kunjungan puskesmas lain 404", 404, http.MethodGet, visit + "/" + visitID, "", s.as(tenantGambir, middleware.RoleAdmin), ""},
	})
}

// Sepuluh goroutine lewat HTTP dan gRPC sungguhan. Jalankan dengan -race untuk mencari data race.
func TestSkenario8Concurrency(t *testing.T) {
	const n = 10
	s := startServices(t)
	loket := s.login("loket_menteng")
	doctor := s.list("/api/v1/doctors", loket)[0]
	url := s.visit.URL + "/api/v1/visits"
	patients := make([]person, n+1)
	for i := range patients {
		p := s.want("tambah pasien", 201, http.MethodPost, s.master.URL+"/api/v1/patients",
			bodyPasien(fmt.Sprintf("31710101019001%02d", i), fmt.Sprintf("00099988877%02d", i)), loket)
		patients[i] = person{ID: p["id"].(string)}
	}

	// serentak mendaftarkan n kunjungan bersamaan, lalu menghitung status dan kode antrean yang terbit.
	serentak := func(pick func(i int) person) (status map[int]int, queues map[string]int) {
		status, queues = map[int]int{}, map[string]int{}
		var mu sync.Mutex
		var wg sync.WaitGroup
		start := make(chan struct{})
		for i := range n {
			wg.Add(1)
			go func() {
				defer wg.Done()
				<-start
				code, data := s.call(http.MethodPost, url, registerBody(pick(i), doctor), loket)
				var v struct {
					QueueCode string `json:"queue_code"`
				}
				_ = json.Unmarshal(data, &v)
				mu.Lock()
				defer mu.Unlock()
				status[code]++
				if code == http.StatusCreated {
					queues[v.QueueCode]++
				}
			}()
		}
		close(start)
		wg.Wait()
		return status, queues
	}

	t.Run("positif: 10 pasien berbeda dapat A-001 sampai A-010", func(t *testing.T) {
		status, queues := serentak(func(i int) person { return patients[i] })
		if status[201] != n {
			t.Fatalf("status = %v, want %dx201", status, n)
		}
		for i := 1; i <= n; i++ {
			if code := fmt.Sprintf("A-%03d", i); queues[code] != 1 {
				t.Errorf("antrean %s terbit %d kali, want 1", code, queues[code])
			}
		}
	})
	t.Run("negatif: pasien sama diklik 10 kali hanya tersimpan satu", func(t *testing.T) {
		status, _ := serentak(func(int) person { return patients[n] })
		if status[201] != 1 || status[409] != n-1 {
			t.Fatalf("status = %v, want 1x201 dan %dx409", status, n-1)
		}
	})
}
