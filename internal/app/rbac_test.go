package app

import (
	"GoLang/pkg/middleware"
	"context"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
)

// rbacMatrix berisi role yang boleh memanggil setiap rute. Rute baru wajib ditambahkan di sini,
// sehingga tidak ada rute yang lolos tanpa keputusan hak akses.
var rbacMatrix = map[string]string{
	"GET /api/v1/tenants/me":                   "ADMIN PETUGAS PERAWAT DOKTER APOTEKER",
	"GET /api/v1/audit-logs":                   "ADMIN",
	"GET /api/v1/patients":                     "ADMIN PETUGAS PERAWAT DOKTER",
	"GET /api/v1/patients/:id":                 "ADMIN PETUGAS PERAWAT DOKTER",
	"POST /api/v1/patients":                    "ADMIN PETUGAS",
	"POST /api/v1/patients/import":             "ADMIN",
	"PUT /api/v1/patients/:id":                 "ADMIN PETUGAS",
	"POST /api/v1/patients/search":             "ADMIN PETUGAS",
	"POST /api/v1/patients/search-bpjs":        "ADMIN PETUGAS",
	"POST /api/v1/master/patients/search-bpjs": "ADMIN PETUGAS",
	"POST /api/v1/patients/validate-bpjs":      "ADMIN PETUGAS",
	"GET /api/v1/clinics":                      "ADMIN PETUGAS PERAWAT DOKTER",
	"POST /api/v1/clinics":                     "ADMIN",
	"GET /api/v1/doctors":                      "ADMIN PETUGAS PERAWAT DOKTER",
	"POST /api/v1/doctors":                     "ADMIN",
	"POST /api/v1/visits":                      "ADMIN PETUGAS",
	"GET /api/v1/visits":                       "ADMIN PETUGAS PERAWAT DOKTER",
	"GET /api/v1/reports/visits/pdf":           "ADMIN",
	"GET /api/v1/visits/:id":                   "ADMIN PETUGAS PERAWAT DOKTER",
	"POST /api/v1/visits/:id/vital-signs":      "PERAWAT",
	"POST /api/v1/visits/:id/diagnoses":        "DOKTER",
	"POST /api/v1/visits/:id/prescriptions":    "DOKTER",
	"GET /api/v1/visits/:id/prescriptions":     "DOKTER APOTEKER",
	"POST /api/v1/users":                       "ADMIN",
	"GET /api/v1/users":                        "ADMIN",
	"GET /api/v1/users/me":                     "ADMIN PETUGAS PERAWAT DOKTER APOTEKER",
	// Role lain hanya boleh untuk fotonya sendiri; ID acak di test ini milik orang lain, jadi 403.
	"PUT /api/v1/users/:id/photo": "ADMIN",
	"GET /api/v1/users/:id/photo": "ADMIN PETUGAS PERAWAT DOKTER APOTEKER",
	// Semua role boleh berlangganan, tapi hanya menerima notifikasi tenant-nya sendiri.
	"GET /api/v1/notifications/stream": "ADMIN PETUGAS PERAWAT DOKTER APOTEKER",
	// Rekam medis lengkap dalam format FHIR, termasuk NIK dan diagnosis.
	"GET /api/v1/visits/:id/fhir":       "ADMIN DOKTER",
	"POST /api/v1/visits/:id/satusehat": "ADMIN DOKTER",
}

func TestRBACMatrix(t *testing.T) {
	s := startServices(t)
	roles := []string{middleware.RoleAdmin, middleware.RolePetugas, middleware.RolePerawat, middleware.RoleDokter, middleware.RoleApoteker, "ROLE_LAIN"}
	checked := map[string]bool{}

	for _, build := range []func(Config) (*gin.Engine, error){MasterRouter, VisitRouter, MedicalRouter, NotificationRouter} {
		router, err := build(s.cfg)
		if err != nil {
			t.Fatal(err)
		}
		send := func(method, path string, headers map[string]string) int {
			return serveOnce(router, method, strings.Replace(path, ":id", uuid.NewString(), 1), "{}", headers)
		}
		for _, route := range router.Routes() {
			name := route.Method + " " + route.Path
			if !strings.HasPrefix(route.Path, "/api/v1/") {
				continue // Swagger UI dan openapi.yaml memang publik di development
			}
			if name == "GET /api/v1/health" || name == "POST /api/v1/auth/login" {
				continue
			}
			allowed, ok := rbacMatrix[name]
			if !ok {
				t.Errorf("%s belum ada di rbacMatrix", name)
				continue
			}
			checked[name] = true
			t.Run(name, func(t *testing.T) {
				if got := send(route.Method, route.Path, nil); got != http.StatusUnauthorized {
					t.Errorf("tanpa token: status = %d, want 401", got)
				}
				for _, role := range roles {
					headers := s.as(tenantMenteng, role)
					got := send(route.Method, route.Path, headers)
					// tenants/me tidak membatasi role, cukup sudah login.
					permitted := containsWord(allowed, role) || name == "GET /api/v1/tenants/me"
					if permitted && (got == http.StatusUnauthorized || got == http.StatusForbidden || got >= 500) {
						t.Errorf("%s: status = %d, seharusnya diizinkan", role, got)
					}
					if !permitted && got != http.StatusForbidden {
						t.Errorf("%s: status = %d, want 403", role, got)
					}
					headers["X-Tenant-ID"] = tenantGambir
					if got := send(route.Method, route.Path, headers); got != http.StatusForbidden {
						t.Errorf("%s dengan X-Tenant-ID lain: status = %d, want 403", role, got)
					}
				}
			})
		}
	}
	if len(checked) != len(rbacMatrix) {
		t.Errorf("rute teruji = %d, isi rbacMatrix = %d", len(checked), len(rbacMatrix))
	}
}

func containsWord(list, word string) bool { return slices.Contains(strings.Fields(list), word) }

// serveOnce menjalankan satu request langsung ke router dan mengembalikan status HTTP-nya.
func serveOnce(h http.Handler, method, path, body string, headers map[string]string) int {
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	if strings.HasSuffix(path, "/stream") {
		// Stream SSE tidak pernah selesai sendiri; diputus setelah sebentar untuk membaca status awalnya.
		ctx, cancel := context.WithTimeout(req.Context(), 100*time.Millisecond)
		defer cancel()
		req = req.WithContext(ctx)
	}
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	w := httptest.NewRecorder()
	h.ServeHTTP(w, req)
	return w.Code
}
