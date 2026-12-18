package main

import (
	"GoLang/internal/auth"
	"GoLang/internal/master"
	"GoLang/internal/medical"
	"GoLang/internal/visit"
	"GoLang/pkg/middleware"
	"GoLang/pkg/token"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"golang.org/x/crypto/bcrypt"
)

const testPassword = "rahasia-test"

var (
	tenant01 = uuid.MustParse("11111111-1111-1111-1111-111111111111")
	tenant02 = uuid.MustParse("22222222-2222-2222-2222-222222222222")
)

type fakeUsers map[string]*master.User

func (f fakeUsers) FindByUsername(_ context.Context, username string) (*master.User, error) {
	if username == "db_error" {
		return nil, errors.New("koneksi terputus")
	}
	if u, ok := f[username]; ok {
		return u, nil
	}
	return nil, auth.ErrUserNotFound
}

func (fakeUsers) RecordLogin(context.Context, *master.User) error { return nil }

type fakeTenants struct{}

func (fakeTenants) FindByIDOrCode(_ context.Context, identifier string) (*master.Tenant, error) {
	id, err := uuid.Parse(identifier)
	if err != nil {
		return nil, master.ErrTenantNotFound
	}
	return &master.Tenant{ID: id, IsActive: true}, nil
}

// fakeClinics mengembalikan satu poli milik tenant yang diminta.
type fakeClinics struct{ master.ClinicRepository }

func (fakeClinics) List(_ context.Context, tenantID uuid.UUID, _, _ int) ([]master.Clinic, int64, error) {
	return []master.Clinic{{ID: uuid.New(), TenantID: tenantID, Code: "UMUM"}}, 1, nil
}

func newTestRouter(t *testing.T, dbPing func(context.Context) error) *gin.Engine {
	t.Helper()
	gin.SetMode(gin.TestMode)
	hash, err := bcrypt.GenerateFromPassword([]byte(testPassword), bcrypt.MinCost)
	if err != nil {
		t.Fatal(err)
	}
	user := func(tenantID uuid.UUID, userActive, tenantActive bool) *master.User {
		return &master.User{
			ID: uuid.New(), TenantID: tenantID, PasswordHash: string(hash), Role: "ADMIN", IsActive: userActive,
			Tenant: &master.Tenant{ID: tenantID, IsActive: tenantActive},
		}
	}
	tokens, err := token.NewManager(strings.Repeat("s", token.MinSecretLength), time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	authSvc, err := auth.NewService(fakeUsers{
		"menteng":         user(tenant01, true, true),
		"gambir":          user(tenant02, true, true),
		"user_nonaktif":   user(tenant01, false, true),
		"tenant_nonaktif": user(tenant01, true, false),
	}, tokens)
	if err != nil {
		t.Fatal(err)
	}
	return NewRouter(master.NewService(fakeTenants{}, nil, fakeClinics{}, nil), visit.NewService(nil, nil), medical.NewService(nil, nil), authSvc, nil, tokens, dbPing)
}

func do(r http.Handler, method, path, body string, headers map[string]string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	return w
}

func loginBody(username, password string) string {
	b, _ := json.Marshal(auth.LoginRequest{Username: username, Password: password})
	return string(b)
}

func TestHealthEndpointWithoutToken(t *testing.T) {
	w := do(newTestRouter(t, func(context.Context) error { return nil }), http.MethodGet, "/api/v1/health", "", nil)
	if w.Code != http.StatusOK {
		t.Fatalf("GET /api/v1/health status = %d, want 200", w.Code)
	}
	if w.Header().Get(middleware.HeaderCorrelationID) == "" {
		t.Fatal("expected X-Correlation-ID response header to be set")
	}
	var resp struct {
		Success bool              `json:"success"`
		Data    map[string]string `json:"data"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &resp); err != nil {
		t.Fatalf("unmarshal health response: %v", err)
	}
	if !resp.Success || resp.Data["service"] != "puskesmas-api" || resp.Data["status"] != "UP" || resp.Data["database"] != "UP" {
		t.Fatalf("unexpected health payload: %+v", resp)
	}
}

func TestHealthEndpointDatabaseDown(t *testing.T) {
	r := newTestRouter(t, func(context.Context) error { return errors.New("connection refused") })
	if w := do(r, http.MethodGet, "/api/v1/health", "", nil); w.Code != http.StatusServiceUnavailable {
		t.Fatalf("GET /api/v1/health status = %d, want 503", w.Code)
	}
}

func TestLoginRejections(t *testing.T) {
	r := newTestRouter(t, nil)
	tests := []struct {
		name, body string
		want       int
	}{
		{"password salah", loginBody("menteng", "salah"), http.StatusUnauthorized},
		{"username tidak ada", loginBody("siapa", testPassword), http.StatusUnauthorized},
		{"user nonaktif", loginBody("user_nonaktif", testPassword), http.StatusUnauthorized},
		{"tenant nonaktif", loginBody("tenant_nonaktif", testPassword), http.StatusUnauthorized},
		{"password kosong", loginBody("menteng", ""), http.StatusBadRequest},
		{"JSON rusak", `{"username":`, http.StatusBadRequest},
		{"database error", loginBody("db_error", testPassword), http.StatusInternalServerError},
	}
	var unauthorizedBody string
	for _, tc := range tests {
		w := do(r, http.MethodPost, "/api/v1/auth/login", tc.body, nil)
		if w.Code != tc.want {
			t.Errorf("%s: status = %d, want %d", tc.name, w.Code, tc.want)
		}
		if tc.want == http.StatusUnauthorized {
			if unauthorizedBody == "" {
				unauthorizedBody = w.Body.String()
			}
			if w.Body.String() != unauthorizedBody {
				t.Errorf("%s: pesan 401 harus sama untuk semua penyebab, got %s", tc.name, w.Body.String())
			}
		}
	}
}

func TestTenantComesFromTokenNotHeader(t *testing.T) {
	r := newTestRouter(t, nil)
	for username, want := range map[string]uuid.UUID{"menteng": tenant01, "gambir": tenant02} {
		w := do(r, http.MethodPost, "/api/v1/auth/login", loginBody(username, testPassword), nil)
		if w.Code != http.StatusOK {
			t.Fatalf("login %s status = %d, body = %s", username, w.Code, w.Body.String())
		}
		var login struct {
			Data auth.LoginResponse `json:"data"`
		}
		if err := json.Unmarshal(w.Body.Bytes(), &login); err != nil {
			t.Fatal(err)
		}

		for _, header := range []uuid.UUID{tenant01, tenant02} {
			w = do(r, http.MethodGet, "/api/v1/clinics", "", map[string]string{
				"Authorization": "Bearer " + login.Data.AccessToken,
				"X-Tenant-ID":   header.String(),
			})
			// Header milik Puskesmas lain ditolak, bukan diabaikan.
			if header != want {
				if w.Code != http.StatusForbidden {
					t.Fatalf("%s dengan X-Tenant-ID %s: status = %d, want 403", username, header, w.Code)
				}
				continue
			}
			var list struct {
				Data []master.ClinicResponse `json:"data"`
			}
			if err := json.Unmarshal(w.Body.Bytes(), &list); err != nil {
				t.Fatal(err)
			}
			if w.Code != http.StatusOK || len(list.Data) != 1 || list.Data[0].TenantID != want.String() {
				t.Fatalf("%s: status = %d, data = %+v, want tenant %s", username, w.Code, list.Data, want)
			}
		}
	}
}

// Setiap rute, termasuk yang ditambahkan kelak, harus menolak request tanpa token kecuali terdaftar publik.
func TestAllRoutesRequireTokenExceptPublic(t *testing.T) {
	r := newTestRouter(t, nil)
	public := map[string]bool{"GET /api/v1/health": true, "POST /api/v1/auth/login": true}
	for _, route := range r.Routes() {
		if !strings.HasPrefix(route.Path, "/api/v1/") {
			continue // Swagger UI dan openapi.yaml memang publik di development
		}
		if public[route.Method+" "+route.Path] {
			continue
		}
		for _, header := range []string{"", "Bearer", "Bearer abc", "Basic abc"} {
			w := do(r, route.Method, route.Path, "{}", map[string]string{"Authorization": header, "X-Tenant-ID": tenant01.String()})
			if w.Code != http.StatusUnauthorized {
				t.Errorf("%s %s Authorization=%q status = %d, want 401", route.Method, route.Path, header, w.Code)
			}
		}
	}
}

// Memastikan password contoh yang didokumentasikan di file seed cocok dengan hash-nya.
func TestSeedPasswordMatchesHash(t *testing.T) {
	var sql []byte
	for _, file := range []string{"002_seed_master.sql", "006_seed_role_accounts.sql"} {
		content, err := os.ReadFile("../../migrations/" + file)
		if err != nil {
			t.Fatal(err)
		}
		sql = append(sql, content...)
	}
	hashes := regexp.MustCompile(`'(\$2a\$10\$[./A-Za-z0-9]{53})'`).FindAllSubmatch(sql, -1)
	if len(hashes) != 10 {
		t.Fatalf("jumlah hash valid = %d, want 10", len(hashes))
	}
	for _, h := range hashes {
		if err := bcrypt.CompareHashAndPassword(h[1], []byte("Puskesmas123!")); err != nil {
			t.Fatalf("hash seed tidak cocok: %v", err)
		}
	}
}

func TestCurrentTenantFollowsToken(t *testing.T) {
	r := newTestRouter(t, nil)
	for username, want := range map[string]uuid.UUID{"menteng": tenant01, "gambir": tenant02} {
		w := do(r, http.MethodPost, "/api/v1/auth/login", loginBody(username, testPassword), nil)
		var login struct {
			Data auth.LoginResponse `json:"data"`
		}
		if err := json.Unmarshal(w.Body.Bytes(), &login); err != nil {
			t.Fatal(err)
		}

		w = do(r, http.MethodGet, "/api/v1/tenants/me", "", map[string]string{
			"Authorization": "Bearer " + login.Data.AccessToken,
		})
		var got struct {
			Data master.TenantResponse `json:"data"`
		}
		if err := json.Unmarshal(w.Body.Bytes(), &got); err != nil {
			t.Fatal(err)
		}
		if w.Code != http.StatusOK || got.Data.ID != want.String() {
			t.Fatalf("%s: status = %d, data = %+v, want tenant %s", username, w.Code, got.Data, want)
		}
	}
}
