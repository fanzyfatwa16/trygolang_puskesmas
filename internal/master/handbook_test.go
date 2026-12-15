package master

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"
)

const patientA = `{"nik":"3201010101900001","full_name":"Budi Santoso","birth_date":"1990-01-01","gender":"L","no_bpjs":"0001234567890"}`

func TestCreatePatientBindingRules(t *testing.T) {
	tests := []struct{ name, old, new, wantMsg string }{
		{"nik kosong", `"nik":"3201010101900001"`, `"nik":""`, "nik wajib diisi"},
		{"nama terlalu pendek", "Budi Santoso", "Bu", "full_name minimal 3 karakter"},
		{"gender tidak dikenal", `"gender":"L"`, `"gender":"X"`, "gender harus salah satu dari: L, P"},
		{"tanggal lahir salah", "1990-01-01", "bukan-tanggal", "tanggal lahir"},
		{"alamat terlalu panjang", `"gender":"L"`, `"gender":"L","address":"` + strings.Repeat("a", 501) + `"`, "address maksimal 500 karakter"},
	}
	for _, tc := range tests {
		w := performJSON(setupTestRouter(), http.MethodPost, "/api/v1/patients", strings.Replace(patientA, tc.old, tc.new, 1), nil)
		if w.Code != http.StatusBadRequest || !strings.Contains(w.Body.String(), tc.wantMsg) {
			t.Errorf("%s: status = %d, body = %s, want 400 berisi %q", tc.name, w.Code, w.Body.String(), tc.wantMsg)
		}
	}
}

func TestUpdatePatientAndMaskedNIK(t *testing.T) {
	r := setupTestRouter()
	w := performJSON(r, http.MethodPost, "/api/v1/patients", patientA, nil)
	if w.Code != http.StatusCreated {
		t.Fatalf("create status = %d, body = %s", w.Code, w.Body.String())
	}
	var created struct {
		Data PatientResponse `json:"data"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &created); err != nil {
		t.Fatal(err)
	}
	patientB := strings.NewReplacer("3201010101900001", "3201010101900002", "0001234567890", "0001234567891").Replace(patientA)
	if w := performJSON(r, http.MethodPost, "/api/v1/patients", patientB, nil); w.Code != http.StatusCreated {
		t.Fatalf("create kedua status = %d", w.Code)
	}

	path := "/api/v1/patients/" + created.Data.ID
	body := func(extra string) string {
		return `{"full_name":"Budi Baru","birth_date":"1991-02-03","gender":"L"` + extra + `}`
	}
	tests := []struct {
		name, path, body, tenant string
		want                     int
	}{
		{"tanpa NIK", path, body(""), "", http.StatusOK},
		{"NIK tersamar dikirim balik", path, body(`,"nik":"3201********0001"`), "", http.StatusBadRequest},
		{"NIK milik pasien lain", path, body(`,"nik":"3201010101900002"`), "", http.StatusConflict},
		{"BPJS milik pasien lain", path, body(`,"no_bpjs":"0001234567891"`), "", http.StatusConflict},
		{"tenant lain", path, body(""), "puskesmas-02", http.StatusNotFound},
		{"ID bukan UUID", "/api/v1/patients/1", body(""), "", http.StatusBadRequest},
		{"field wajib kosong", path, `{}`, "", http.StatusBadRequest},
	}
	for _, tc := range tests {
		w := performJSON(r, http.MethodPut, tc.path, tc.body, map[string]string{"X-Tenant-ID": tc.tenant})
		if w.Code != tc.want {
			t.Errorf("%s: status = %d, want %d, body = %s", tc.name, w.Code, tc.want, w.Body.String())
		}
	}

	// NIK lama tetap tersimpan, nama berubah, dan NIK utuh tidak pernah muncul di response.
	w = performJSON(r, http.MethodPost, "/api/v1/patients/search", `{"nik":"3201010101900001"}`, nil)
	got := w.Body.String()
	if w.Code != http.StatusOK || !strings.Contains(got, "Budi Baru") || !strings.Contains(got, `"nik_masked":"3201********0001"`) {
		t.Fatalf("hasil update tidak sesuai: %d %s", w.Code, got)
	}
	if strings.Contains(got, "3201010101900001") {
		t.Fatalf("NIK utuh bocor di response: %s", got)
	}
}
