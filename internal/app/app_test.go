package app

import (
	"GoLang/internal/contract"
	"GoLang/pkg/middleware"
	"GoLang/pkg/testdb"
	"GoLang/pkg/token"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

const testKey = "kunci-internal-khusus-test-1234567890"

type services struct {
	t                      *testing.T
	db                     *gorm.DB
	master, visit, medical *httptest.Server
	mu                     sync.Mutex
	internalCalls          []http.Header // header yang diterima rute /internal
}

// startServices menjalankan ketiga service pada port sementara dengan database sementara.
func startServices(t *testing.T) *services {
	t.Helper()
	gin.SetMode(gin.TestMode)
	s := &services{t: t, db: testdb.Open(t, "001_init_master.sql", "002_seed_master.sql", "003_init_visit_medical.sql", "004_add_bpjs_active.sql")}
	tokens, err := token.NewManager(strings.Repeat("s", token.MinSecretLength), time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	cfg := Config{DB: s.db, Tokens: tokens, InternalKey: testKey}
	start := func(build func(Config) (*gin.Engine, error)) *httptest.Server {
		router, err := build(cfg)
		if err != nil {
			t.Fatal(err)
		}
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if strings.HasPrefix(r.URL.Path, "/internal/") {
				s.mu.Lock()
				s.internalCalls = append(s.internalCalls, r.Header.Clone())
				s.mu.Unlock()
			}
			router.ServeHTTP(w, r)
		}))
		t.Cleanup(srv.Close)
		return srv
	}
	s.master = start(MasterRouter)
	cfg.MasterURL = s.master.URL
	s.visit = start(VisitRouter)
	cfg.VisitURL = s.visit.URL
	s.medical = start(MedicalRouter)
	return s
}

// call mengirim request dan mengembalikan status beserta isi data.
func (s *services) call(method, url, body string, headers map[string]string) (int, json.RawMessage) {
	req, err := http.NewRequest(method, url, strings.NewReader(body))
	if err != nil {
		s.t.Error(err)
		return 0, nil
	}
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		s.t.Error(err)
		return 0, nil
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(resp.Body)
	var out struct {
		Data json.RawMessage `json:"data"`
	}
	_ = json.Unmarshal(raw, &out)
	return resp.StatusCode, out.Data
}

func (s *services) login(username string) map[string]string {
	s.t.Helper()
	status, data := s.call(http.MethodPost, s.master.URL+"/api/v1/auth/login", `{"username":"`+username+`","password":"Puskesmas123!"}`, nil)
	var login struct {
		AccessToken string `json:"access_token"`
	}
	_ = json.Unmarshal(data, &login)
	if status != http.StatusOK || login.AccessToken == "" {
		s.t.Fatalf("login %s status = %d", username, status)
	}
	return map[string]string{"Authorization": "Bearer " + login.AccessToken}
}

func (s *services) want(name string, want int, method, url, body string, headers map[string]string) map[string]any {
	s.t.Helper()
	status, data := s.call(method, url, body, headers)
	if status != want {
		s.t.Fatalf("%s: status = %d, want %d", name, status, want)
	}
	var out map[string]any
	_ = json.Unmarshal(data, &out)
	return out
}

type person struct {
	ID       string `json:"id"`
	ClinicID string `json:"clinic_id"`
}

func (s *services) list(path string, headers map[string]string) []person {
	s.t.Helper()
	status, data := s.call(http.MethodGet, s.master.URL+path, "", headers)
	var out []person
	_ = json.Unmarshal(data, &out)
	if status != http.StatusOK || len(out) < 2 {
		s.t.Fatalf("GET %s status = %d, jumlah = %d", path, status, len(out))
	}
	return out
}

func registerBody(patient, doctor person) string {
	return `{"patient_id":"` + patient.ID + `","clinic_id":"` + doctor.ClinicID + `","doctor_id":"` + doctor.ID + `"}`
}

const ttvBody = `{"chief_complaint":"demam","systolic_bp":120,"diastolic_bp":80,"temperature_c":38.5,"weight_kg":60,"height_cm":165}`

func diagnosisBody(doctorID string) string {
	return `{"doctor_id":"` + doctorID + `","anamnesis":"demam 3 hari","icd10_code":"j00","diagnosis_notes":"batuk pilek","status":"COMPLETED"}`
}

func prescriptionBody(doctorID, items string) string {
	return `{"doctor_id":"` + doctorID + `","items":` + items + `}`
}

const goodItems = `[{"medicine_name":"Paracetamol","dosage":"500 mg","frequency":"3x sehari","quantity":10}]`

func TestThreeServicesFullFlow(t *testing.T) {
	s := startServices(t)
	menteng, gambir := s.login("admin_menteng"), s.login("admin_gambir")
	doctors, patients := s.list("/api/v1/doctors", menteng), s.list("/api/v1/patients", menteng)
	doctor, otherDoctor := doctors[0], doctors[1]
	visits := s.visit.URL + "/api/v1/visits"

	// Pendaftaran: visit-svc bertanya ke master-svc, tenant dan correlation ID ikut diteruskan.
	headers := map[string]string{"Authorization": menteng["Authorization"], "X-Correlation-ID": "uji-123", "X-Tenant-ID": "palsu"}
	v := s.want("daftar", 201, http.MethodPost, visits, registerBody(patients[0], doctor), headers)
	if v["queue_code"] != "A-001" || len(s.internalCalls) != 1 {
		t.Fatalf("kunjungan = %v, panggilan internal = %d", v, len(s.internalCalls))
	}
	got := s.internalCalls[0]
	if got.Get(middleware.HeaderCorrelationID) != "uji-123" || got.Get(middleware.HeaderInternalKey) != testKey ||
		got.Get(middleware.HeaderTenantID) != "11111111-1111-1111-1111-111111111111" {
		t.Fatal("header antar-service tidak diteruskan dengan benar")
	}
	s.want("daftar ganda", 409, http.MethodPost, visits, registerBody(patients[0], doctor), menteng)
	s.want("pasien puskesmas lain", 404, http.MethodPost, visits, registerBody(patients[1], doctor), gambir)

	visitID := v["id"].(string)
	visitURL := visits + "/" + visitID
	medicalURL := s.medical.URL + "/api/v1/visits/" + visitID
	post := func(name string, want int, path, body string, h map[string]string) map[string]any {
		t.Helper()
		return s.want(name, want, http.MethodPost, medicalURL+path, body, h)
	}

	post("diagnosis sebelum TTV", 409, "/diagnoses", diagnosisBody(doctor.ID), menteng)
	s.want("TTV", 201, http.MethodPost, visitURL+"/vital-signs", ttvBody, menteng)
	post("resep sebelum diagnosis", 409, "/prescriptions", prescriptionBody(doctor.ID, goodItems), menteng)
	post("bukan dokter pemeriksa", 403, "/diagnoses", diagnosisBody(otherDoctor.ID), menteng)
	post("diagnosis puskesmas lain", 404, "/diagnoses", diagnosisBody(doctor.ID), gambir)
	post("ICD-10 salah", 400, "/diagnoses", strings.Replace(diagnosisBody(doctor.ID), "j00", "flu", 1), menteng)
	post("diagnosis kosong", 400, "/diagnoses", `{}`, menteng)
	post("tanpa token", 401, "/diagnoses", diagnosisBody(doctor.ID), nil)

	// Sepuluh klik bersamaan: hanya satu diagnosis yang tersimpan.
	results := make([]int, 10)
	var wg sync.WaitGroup
	for i := range results {
		wg.Add(1)
		go func() {
			defer wg.Done()
			results[i], _ = s.call(http.MethodPost, medicalURL+"/diagnoses", diagnosisBody(doctor.ID), menteng)
		}()
	}
	wg.Wait()
	counts := map[int]int{}
	for _, code := range results {
		counts[code]++
	}
	if counts[201] != 1 || counts[409] != 9 {
		t.Fatalf("diagnosis bersamaan = %v, want 1x201 dan 9x409", counts)
	}
	if d := s.want("status EXAMINED", 200, http.MethodGet, visitURL, "", menteng); d["status"] != contract.StatusExamined {
		t.Fatalf("status = %v, want EXAMINED", d["status"])
	}

	post("resep kosong", 400, "/prescriptions", prescriptionBody(doctor.ID, `[]`), menteng)
	post("resep tanpa items", 400, "/prescriptions", `{"doctor_id":"`+doctor.ID+`"}`, menteng)
	post("quantity 0", 400, "/prescriptions", prescriptionBody(doctor.ID, strings.Replace(goodItems, "10}", "0}", 1)), menteng)
	p := post("resep", 201, "/prescriptions", prescriptionBody(doctor.ID, goodItems), menteng)
	if p["visit_status"] != contract.StatusCompleted || len(p["items"].([]any)) != 1 {
		t.Fatalf("resep = %v", p)
	}
	post("resep ganda", 409, "/prescriptions", prescriptionBody(doctor.ID, goodItems), menteng)
	post("diagnosis setelah selesai", 409, "/diagnoses", diagnosisBody(doctor.ID), menteng)
	if d := s.want("status COMPLETED", 200, http.MethodGet, visitURL, "", menteng); d["status"] != contract.StatusCompleted {
		t.Fatalf("status = %v, want COMPLETED", d["status"])
	}
}

func TestInactiveBPJSIsRejected(t *testing.T) {
	s := startServices(t)
	menteng := s.login("admin_menteng")
	doctor, patient := s.list("/api/v1/doctors", menteng)[0], s.list("/api/v1/patients", menteng)[0]
	url := s.master.URL + "/api/v1/patients/" + patient.ID
	update := func(active string) {
		t.Helper()
		p := s.want("ubah BPJS", 200, http.MethodPut, url, `{"full_name":"Pasien Uji","birth_date":"1990-01-01","gender":"L"`+active+`}`, menteng)
		if p["bpjs_active"] != false {
			t.Fatalf("bpjs_active = %v, want false", p["bpjs_active"])
		}
	}
	update(`,"bpjs_active":false`)
	update("") // tidak dikirim berarti tidak berubah
	s.want("BPJS tidak aktif", 400, http.MethodPost, s.visit.URL+"/api/v1/visits", registerBody(patient, doctor), menteng)
}

func TestInternalRoutesRequireKey(t *testing.T) {
	s := startServices(t)
	menteng := s.login("admin_menteng")
	for _, url := range []string{s.master.URL + "/internal/v1/master/validate", s.visit.URL + "/internal/v1/visits/" + "x" + "/state"} {
		s.want("tanpa kunci", 401, http.MethodGet, url, "", nil)
		s.want("token pengguna saja", 401, http.MethodGet, url, "", menteng)
		s.want("kunci salah", 401, http.MethodGet, url, "", map[string]string{middleware.HeaderInternalKey: "salah"})
		s.want("kunci benar, tenant kosong", 400, http.MethodGet, url, "", map[string]string{middleware.HeaderInternalKey: testKey})
	}
}

// Satu service mati tidak menjatuhkan service lain dan tidak meninggalkan data setengah jadi.
func TestServiceDown(t *testing.T) {
	s := startServices(t)
	menteng := s.login("admin_menteng")
	doctor, patients := s.list("/api/v1/doctors", menteng)[0], s.list("/api/v1/patients", menteng)
	visits := s.visit.URL + "/api/v1/visits"
	v := s.want("daftar", 201, http.MethodPost, visits, registerBody(patients[0], doctor), menteng)

	s.master.Close()
	s.want("master mati", 503, http.MethodPost, visits, registerBody(patients[1], doctor), menteng)
	s.want("visit tetap hidup", 200, http.MethodGet, visits+"/"+v["id"].(string), "", menteng)
	s.want("TTV tetap bisa", 201, http.MethodPost, visits+"/"+v["id"].(string)+"/vital-signs", ttvBody, menteng)

	s.visit.Close()
	s.want("visit mati", 503, http.MethodPost, s.medical.URL+"/api/v1/visits/"+v["id"].(string)+"/diagnoses", diagnosisBody(doctor.ID), menteng)
	s.want("medical tetap hidup", 200, http.MethodGet, s.medical.URL+"/api/v1/health", "", nil)
	var visitsCount, diagnoses int64
	s.db.Table("visits").Count(&visitsCount)
	s.db.Table("diagnoses").Count(&diagnoses)
	if visitsCount != 1 || diagnoses != 0 {
		t.Fatalf("visits = %d, diagnoses = %d, want 1 dan 0", visitsCount, diagnoses)
	}
}
