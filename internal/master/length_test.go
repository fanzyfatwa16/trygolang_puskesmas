package master

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"github.com/google/uuid"
)

func TestInputLengthLimits(t *testing.T) {
	patient := map[string]string{
		"nik": "3201010101900001", "full_name": "Budi", "birth_date": "1990-01-01",
		"gender": "L", "no_bpjs": "0001234567890", "phone": "0812",
	}
	clinic := map[string]string{"code": "UMUM", "name": "Poli Umum"}
	doctor := map[string]string{"sip_number": "SIP-1", "full_name": "dr. Ani", "specialization": "Umum"}

	tests := []struct {
		path  string
		base  map[string]string
		field string
		max   int
	}{
		{"/api/v1/patients", patient, "full_name", 150},
		{"/api/v1/patients", patient, "phone", 20},
		{"/api/v1/clinics", clinic, "code", 20},
		{"/api/v1/clinics", clinic, "name", 100},
		{"/api/v1/doctors", doctor, "sip_number", 50},
		{"/api/v1/doctors", doctor, "full_name", 150},
		{"/api/v1/doctors", doctor, "specialization", 100},
	}

	for _, tc := range tests {
		t.Run(tc.path+"/"+tc.field, func(t *testing.T) {
			// Karakter multibyte memastikan batas dihitung per karakter, bukan per byte.
			for length, wantOK := range map[int]bool{tc.max: true, tc.max + 1: false} {
				r := setupTestRouter()
				body := map[string]string{"clinic_id": uuid.NewString()}
				for k, v := range tc.base {
					body[k] = v
				}
				want := http.StatusBadRequest
				if wantOK {
					want = http.StatusCreated
					if tc.path == "/api/v1/doctors" {
						// Lolos validasi panjang, lalu berhenti di clinic_id yang tidak ada.
						want = http.StatusNotFound
					}
				}
				body[tc.field] = strings.Repeat("é", length)
				payload, err := json.Marshal(body)
				if err != nil {
					t.Fatal(err)
				}
				w := performJSON(r, http.MethodPost, tc.path, string(payload), nil)
				if w.Code != want {
					t.Fatalf("panjang %d: status = %d, want %d, body = %s", length, w.Code, want, w.Body.String())
				}
			}
		})
	}
}
