package app

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"
)

// Satu alur pasien menghasilkan enam jenis catatan dengan pelaku yang benar, tanpa data sensitif.
func TestAuditTrail(t *testing.T) {
	s := startServices(t)
	admin, loket, perawat, dokter := s.login("admin_menteng"), s.login("loket_menteng"), s.login("perawat_menteng"), s.login("dokter_menteng")
	doctor := s.list("/api/v1/doctors", admin)[0]
	patients, visits := s.master.URL+"/api/v1/patients", s.visit.URL+"/api/v1/visits"

	const nik, bpjs = "3171010101900099", "0009998887776"
	loket["X-Correlation-ID"] = "uji-audit"
	body := `{"nik":"` + nik + `","no_bpjs":"` + bpjs + `","full_name":"Pasien Audit","birth_date":"1990-01-01","gender":"L"}`
	p := s.want("tambah pasien", 201, http.MethodPost, patients, body, loket)
	s.want("pasien ganda", 409, http.MethodPost, patients, body, loket) // yang gagal tidak dicatat
	patient := person{ID: p["id"].(string)}
	s.want("ubah pasien", 200, http.MethodPut, patients+"/"+patient.ID, `{"full_name":"Pasien Audit","birth_date":"1990-01-01","gender":"L","phone":"0812"}`, loket)
	v := s.want("daftar", 201, http.MethodPost, visits, registerBody(patient, doctor), loket)
	id := v["id"].(string)
	s.want("TTV", 201, http.MethodPost, visits+"/"+id+"/vital-signs", ttvBody, perawat)
	medical := s.medical.URL + "/api/v1/visits/" + id
	s.want("diagnosis", 201, http.MethodPost, medical+"/diagnoses", diagnosisBody(doctor.ID), dokter)
	s.want("resep", 201, http.MethodPost, medical+"/prescriptions", prescriptionBody(doctor.ID, goodItems), dokter)

	type entry struct {
		ActorRole     string `json:"actor_role"`
		Action        string `json:"action"`
		EntityID      string `json:"entity_id"`
		CorrelationID string `json:"correlation_id"`
		Detail        map[string]any
	}
	read := func(query string, headers map[string]string) ([]entry, string) {
		t.Helper()
		status, raw := s.call(http.MethodGet, s.master.URL+"/api/v1/audit-logs"+query, "", headers)
		var out []entry
		if err := json.Unmarshal(raw, &out); status != http.StatusOK || err != nil {
			t.Fatalf("audit-logs%s: status = %d, error = %v", query, status, err)
		}
		return out, string(raw)
	}
	logs, raw := read("?limit=100", admin)
	got := map[string]entry{}
	count := map[string]int{}
	for _, l := range logs {
		got[l.Action] = l
		count[l.Action]++
	}
	for action, role := range map[string]string{
		"CREATE_PATIENT": "PETUGAS", "UPDATE_PATIENT": "PETUGAS", "CREATE_VISIT": "PETUGAS",
		"CREATE_DIAGNOSIS": "DOKTER", "CREATE_PRESCRIPTION": "DOKTER",
	} {
		if count[action] != 1 || got[action].ActorRole != role {
			t.Errorf("%s: jumlah = %d, role = %s, want 1 oleh %s", action, count[action], got[action].ActorRole, role)
		}
	}
	if count["LOGIN"] != 4 {
		t.Errorf("LOGIN = %d, want 4", count["LOGIN"])
	}
	if got["CREATE_VISIT"].EntityID != id || got["CREATE_VISIT"].CorrelationID != "uji-audit" {
		t.Errorf("CREATE_VISIT = %+v", got["CREATE_VISIT"])
	}
	if f, _ := got["UPDATE_PATIENT"].Detail["changed_fields"].([]any); len(f) != 1 || f[0] != "phone" {
		t.Errorf("changed_fields = %v, want [phone]", f)
	}
	for _, secret := range []string{nik, bpjs, "Puskesmas123!", "eyJ", "demam", "j00", "J00"} {
		if strings.Contains(raw, secret) {
			t.Errorf("audit memuat data sensitif %q", secret)
		}
	}

	if only, _ := read("?action=login", admin); len(only) != 4 {
		t.Errorf("filter LOGIN = %d, want 4", len(only))
	}
	if other, _ := read("", s.login("admin_gambir")); len(other) != 1 {
		t.Errorf("Gambir melihat %d catatan, want 1 (login sendiri)", len(other))
	}

	for _, sql := range []string{"UPDATE audit_logs SET action = 'X'", "DELETE FROM audit_logs", "TRUNCATE audit_logs"} {
		if s.db.Exec(sql).Error == nil {
			t.Errorf("%s seharusnya ditolak database", sql)
		}
	}
}

// Jika audit tidak bisa ditulis, aksinya ikut batal.
func TestActionRollsBackWithoutAudit(t *testing.T) {
	s := startServices(t)
	loket := s.login("loket_menteng")
	doctor, patient := s.list("/api/v1/doctors", loket)[0], s.list("/api/v1/patients", loket)[0]
	if err := s.db.Exec("ALTER TABLE audit_logs RENAME TO audit_logs_rusak").Error; err != nil {
		t.Fatal(err)
	}
	s.want("daftar tanpa audit", 500, http.MethodPost, s.visit.URL+"/api/v1/visits", registerBody(patient, doctor), loket)
	var visits int64
	s.db.Table("visits").Count(&visits)
	if visits != 0 {
		t.Fatalf("visits = %d, want 0", visits)
	}
}
