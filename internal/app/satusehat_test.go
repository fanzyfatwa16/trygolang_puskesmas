package app

import (
	"GoLang/internal/satusehatsim"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
)

// kunjunganSelesai menjalankan alur lengkap sampai resep terbit dan mengembalikan ID kunjungan.
func kunjunganSelesai(s *services, patient person) string {
	s.t.Helper()
	loket, perawat, dokter := s.login("loket_menteng"), s.login("perawat_menteng"), s.login("dokter_menteng")
	doctor := s.list("/api/v1/doctors", loket)[0]
	v := s.want("daftar", 201, http.MethodPost, s.visit.URL+"/api/v1/visits", registerBody(patient, doctor), loket)
	id := v["id"].(string)
	s.want("TTV", 201, http.MethodPost, s.visit.URL+"/api/v1/visits/"+id+"/vital-signs", ttvBody, perawat)
	medical := s.medical.URL + "/api/v1/visits/" + id
	s.want("diagnosis", 201, http.MethodPost, medical+"/diagnoses", diagnosisBody(doctor.ID), dokter)
	s.want("resep", 201, http.MethodPost, medical+"/prescriptions", prescriptionBody(doctor.ID, goodItems), dokter)
	return id
}

// patientNIK membaca NIK pasien langsung dari database test.
func (s *services) patientNIK(id string) string {
	s.t.Helper()
	var nik string
	if err := s.db.Raw("SELECT nik FROM patients WHERE id = ?", id).Scan(&nik).Error; err != nil {
		s.t.Fatal(err)
	}
	return nik
}

func TestSatusehatFlow(t *testing.T) {
	out := captureLogs(t)
	s := startServices(t)
	loket, dokter, admin := s.login("loket_menteng"), s.login("dokter_menteng"), s.login("admin_menteng")
	patient := s.list("/api/v1/patients", loket)[0]
	nik := s.patientNIK(patient.ID)

	// Pratinjau saat kunjungan baru terdaftar: Encounter masih "arrived", belum ada data klinis.
	doctor := s.list("/api/v1/doctors", loket)[0]
	early := s.want("daftar", 201, http.MethodPost, s.visit.URL+"/api/v1/visits", registerBody(s.list("/api/v1/patients", loket)[1], doctor), loket)
	earlyURL := s.medical.URL + "/api/v1/visits/" + early["id"].(string)
	_, data := s.call(http.MethodGet, earlyURL+"/fhir", "", dokter)
	if !strings.Contains(string(data), `"status":"arrived"`) || strings.Contains(string(data), "Condition") {
		t.Errorf("pratinjau kunjungan baru: %s", data)
	}
	s.want("kirim sebelum selesai", 409, http.MethodPost, earlyURL+"/satusehat", "", dokter)

	id := kunjunganSelesai(s, patient)
	url := s.medical.URL + "/api/v1/visits/" + id
	jalankan(t, s, []kasus{
		{"pratinjau oleh dokter", 200, http.MethodGet, url + "/fhir", "", dokter, `"system":"http://fhir.kemkes.go.id/id/bpjs"`},
		{"pratinjau oleh admin", 200, http.MethodGet, url + "/fhir", "", admin, `"status":"finished"`},
		{"pratinjau memuat ICD-10", 200, http.MethodGet, url + "/fhir", "", dokter, `"code":"J00"`},
		{"perawat tidak boleh", 403, http.MethodGet, url + "/fhir", "", s.login("perawat_menteng"), ""},
		{"apoteker tidak boleh kirim", 403, http.MethodPost, url + "/satusehat", "", s.login("apoteker_menteng"), ""},
		{"puskesmas lain", 404, http.MethodPost, url + "/satusehat", "", s.login("admin_gambir"), ""},
		{"ID bukan UUID", 400, http.MethodGet, s.medical.URL + "/api/v1/visits/abc/fhir", "", dokter, ""},
		{"kunjungan tidak ada", 404, http.MethodGet, s.medical.URL + "/api/v1/visits/00000000-0000-4000-8000-000000000009/fhir", "", dokter, ""},
		{"kirim ke SATUSEHAT", 201, http.MethodPost, url + "/satusehat", "", dokter, `"patient_ihs":"` + satusehatsim.IHSFromNIK(nik) + `"`},
		{"kirim kedua kali", 409, http.MethodPost, url + "/satusehat", "", admin, ""},
	})

	var row struct {
		Status        string
		EncounterID   string
		ResourceCount int
	}
	s.db.Raw("SELECT status, encounter_id, resource_count FROM satusehat_submissions WHERE visit_id = ?", id).Scan(&row)
	// Organization, Practitioner, Location + Encounter + 5 TTV + Condition + 1 obat. Patient tidak
	// ikut karena SATUSEHAT sudah memilikinya (dirujuk lewat nomor IHS).
	if row.Status != "SENT" || row.EncounterID == "" || row.ResourceCount != 11 {
		t.Errorf("submission = %+v", row)
	}
	var audits int64
	s.db.Raw("SELECT COUNT(*) FROM audit_logs WHERE action = 'SEND_SATUSEHAT' AND entity_id = ?", id).Scan(&audits)
	if audits != 1 {
		t.Errorf("audit SEND_SATUSEHAT = %d, want 1", audits)
	}
	if n := s.simBundles.Load(); n != 1 {
		t.Errorf("Bundle diterima simulator = %d, want 1", n)
	}

	logs := out.String()
	if !strings.Contains(logs, `"msg":"satusehat_sent"`) {
		t.Error("pengiriman tidak tercatat di log")
	}
	if strings.Contains(logs, nik) {
		t.Error("NIK asli tercatat di log")
	}
}

// Dua klik bersamaan hanya boleh menghasilkan satu Encounter di SATUSEHAT.
func TestSatusehatConcurrentSend(t *testing.T) {
	s := startServices(t)
	loket := s.login("loket_menteng")
	id := kunjunganSelesai(s, s.list("/api/v1/patients", loket)[0])
	dokter := s.login("dokter_menteng")

	const n = 8
	codes := make([]int, n)
	var wg sync.WaitGroup
	for i := range n {
		wg.Add(1)
		go func() {
			defer wg.Done()
			codes[i], _ = s.call(http.MethodPost, s.medical.URL+"/api/v1/visits/"+id+"/satusehat", "", dokter)
		}()
	}
	wg.Wait()
	count := map[int]int{}
	for _, c := range codes {
		count[c]++
	}
	if count[201] != 1 || count[409] != n-1 {
		t.Errorf("status = %v, want satu 201 dan sisanya 409", count)
	}
	if got := s.simBundles.Load(); got != 1 {
		t.Errorf("Bundle diterima simulator = %d, want 1", got)
	}
}

// SATUSEHAT mati: 503, dan kunjungan tetap bisa dikirim ulang setelah SATUSEHAT hidup lagi.
func TestSatusehatDown(t *testing.T) {
	s := startServices(t)
	loket, dokter := s.login("loket_menteng"), s.login("dokter_menteng")
	id := kunjunganSelesai(s, s.list("/api/v1/patients", loket)[0])
	url := s.medical.URL + "/api/v1/visits/" + id

	s.simDown.Store(true)
	s.want("SATUSEHAT mati", 503, http.MethodPost, url+"/satusehat", "", dokter)
	s.want("pratinjau tetap jalan", 200, http.MethodGet, url+"/fhir", "", dokter)
	var pending int64
	s.db.Raw("SELECT COUNT(*) FROM satusehat_submissions WHERE visit_id = ?", id).Scan(&pending)
	if pending != 0 {
		t.Errorf("tanda PENDING tidak dilepas setelah gagal: %d baris", pending)
	}

	s.simDown.Store(false)
	s.want("kirim ulang", 201, http.MethodPost, url+"/satusehat", "", dokter)
}

// Pasien yang belum terdaftar di SATUSEHAT (simulasi: NIK berawalan 99) ditolak 422.
func TestSatusehatPatientNotRegistered(t *testing.T) {
	s := startServices(t)
	loket := s.login("loket_menteng")
	p := s.want("pasien baru", 201, http.MethodPost, s.master.URL+"/api/v1/patients", bodyPasien("9971010101900001", "9990001234567"), loket)
	raw, _ := json.Marshal(p)
	var patient person
	_ = json.Unmarshal(raw, &patient)

	id := kunjunganSelesai(s, patient)
	dokter := s.login("dokter_menteng")
	s.want("belum terdaftar", 422, http.MethodPost, s.medical.URL+"/api/v1/visits/"+id+"/satusehat", "", dokter)
	if n := s.simBundles.Load(); n != 0 {
		t.Errorf("Bundle tetap dikirim: %d", n)
	}
}

// Tanpa SATUSEHAT_BASE_URL: pratinjau FHIR tetap jalan, pengiriman ditolak 503.
func TestSatusehatNotConfigured(t *testing.T) {
	s := startServices(t)
	cfg := s.cfg
	cfg.Satusehat = nil
	router, err := MedicalRouter(cfg)
	if err != nil {
		t.Fatal(err)
	}
	medical := httptest.NewServer(router)
	defer medical.Close()

	loket, dokter := s.login("loket_menteng"), s.login("dokter_menteng")
	id := kunjunganSelesai(s, s.list("/api/v1/patients", loket)[0])
	s.want("pratinjau", 200, http.MethodGet, medical.URL+"/api/v1/visits/"+id+"/fhir", "", dokter)
	s.want("kirim", 503, http.MethodPost, medical.URL+"/api/v1/visits/"+id+"/satusehat", "", dokter)
}
