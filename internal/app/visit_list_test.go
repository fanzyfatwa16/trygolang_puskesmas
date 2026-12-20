package app

import (
	"encoding/json"
	"net/http"
	"testing"
)

// Daftar kunjungan terbagi per halaman, tanpa TTV, dan tidak pernah memuat data Puskesmas lain.
func TestListVisits(t *testing.T) {
	s := startServices(t)
	menteng, gambir := s.login("admin_menteng"), s.login("admin_gambir")
	doctor, patients := s.list("/api/v1/doctors", menteng)[0], s.list("/api/v1/patients", menteng)
	url := s.visit.URL + "/api/v1/visits"
	for _, p := range patients[:3] {
		s.want("daftar", 201, http.MethodPost, url, registerBody(p, doctor), menteng)
	}

	list := func(query string, headers map[string]string) []map[string]any {
		t.Helper()
		status, data := s.call(http.MethodGet, url+query, "", headers)
		var out []map[string]any
		if err := json.Unmarshal(data, &out); status != http.StatusOK || err != nil {
			t.Fatalf("GET visits%s: status = %d, error = %v", query, status, err)
		}
		return out
	}
	seen := map[any]bool{}
	for _, v := range append(list("?page=1&limit=2", menteng), list("?page=2&limit=2", menteng)...) {
		seen[v["queue_code"]] = true
		if _, ok := v["vital_signs"]; ok || v["tenant_id"] != tenantMenteng {
			t.Fatalf("isi daftar tidak sesuai: %v", v)
		}
	}
	if len(seen) != 3 || !seen["A-001"] || !seen["A-002"] || !seen["A-003"] {
		t.Fatalf("antrean = %v, want A-001 sampai A-003", seen)
	}
	if got := list("", gambir); len(got) != 0 {
		t.Fatalf("Gambir melihat %d kunjungan Menteng", len(got))
	}
	s.want("limit salah", 400, http.MethodGet, url+"?limit=0", "", menteng)
}
