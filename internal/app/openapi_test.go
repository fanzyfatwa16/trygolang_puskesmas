package app

import (
	"GoLang/docs"
	"context"
	"net/http"
	"net/http/httptest"
	"net/url"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/getkin/kin-openapi/openapi3"
	"github.com/gin-gonic/gin"
)

// Dokumen OpenAPI harus sah dan sama persis dengan rute di kode: setiap rute terdokumentasi,
// tidak ada endpoint hantu di dokumen, dan setiap endpoint diarahkan ke port service pemiliknya.
func TestOpenAPIMatchesRoutes(t *testing.T) {
	spec, err := openapi3.NewLoader().LoadFromData(docs.OpenAPI)
	if err != nil {
		t.Fatalf("openapi.yaml tidak bisa dibaca: %v", err)
	}
	if err := spec.Validate(context.Background()); err != nil {
		t.Fatalf("openapi.yaml tidak sah: %v", err)
	}

	s := startServices(t)
	param := regexp.MustCompile(`:([a-z_]+)`)
	inCode := map[string]bool{}
	for port, build := range map[string]func(Config) (*gin.Engine, error){"8081": MasterRouter, "8082": VisitRouter, "8083": MedicalRouter, "8084": NotificationRouter} {
		router, err := build(s.cfg)
		if err != nil {
			t.Fatal(err)
		}
		for _, route := range router.Routes() {
			p, ok := strings.CutPrefix(route.Path, "/api/v1")
			if !ok {
				continue
			}
			p = param.ReplaceAllString(p, "{$1}")
			name := route.Method + " " + p
			inCode[name] = true

			item := spec.Paths.Find(p)
			if item == nil || item.GetOperation(route.Method) == nil {
				t.Errorf("%s belum ada di docs/openapi.yaml", name)
				continue
			}
			servers := item.Servers
			if len(servers) == 0 {
				servers = spec.Servers
			}
			if !slices.ContainsFunc(servers, func(sv *openapi3.Server) bool {
				u, err := url.Parse(sv.URL)
				return err == nil && u.Port() == port
			}) {
				t.Errorf("%s: server di dokumen tidak mengarah ke port %s", name, port)
			}
		}
	}
	for p, item := range spec.Paths.Map() {
		for method := range item.Operations() {
			if !inCode[method+" "+p] {
				t.Errorf("%s %s ada di dokumen tetapi tidak ada di kode", method, p)
			}
		}
	}
}

func TestSwaggerUI(t *testing.T) {
	gin.SetMode(gin.TestMode)
	r, _ := NewEngine("uji", nil)
	get := func(path, origin string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(http.MethodGet, path, nil)
		if origin != "" {
			req.Header.Set("Origin", origin)
		}
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)
		return w
	}
	for path, want := range map[string]string{
		"/swagger/index.html":             "text/html",
		"/swagger/swagger-ui-bundle.js":   "javascript",
		"/swagger/swagger-initializer.js": "javascript",
		"/openapi.yaml":                   "yaml",
	} {
		if w := get(path, ""); w.Code != http.StatusOK || !strings.Contains(w.Header().Get("Content-Type"), want) {
			t.Errorf("GET %s: status = %d, content-type = %s", path, w.Code, w.Header().Get("Content-Type"))
		}
	}
	if w := get("/swagger/swagger-initializer.js", ""); !strings.Contains(w.Body.String(), `"/openapi.yaml"`) {
		t.Error("Swagger UI harus membuka /openapi.yaml, bukan contoh Petstore")
	}
	if w := get("/swagger/tidak-ada.js", ""); w.Code != http.StatusNotFound {
		t.Errorf("file tidak ada: status = %d", w.Code)
	}

	// CORS hanya untuk halaman dari localhost.
	preflight := func(origin string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(http.MethodOptions, "/api/v1/visits", nil)
		req.Header.Set("Origin", origin)
		req.Header.Set("Access-Control-Request-Method", http.MethodPost)
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)
		return w
	}
	if w := preflight("http://localhost:8081"); w.Code != http.StatusNoContent || w.Header().Get("Access-Control-Allow-Origin") != "http://localhost:8081" {
		t.Errorf("preflight localhost: status = %d, allow-origin = %q", w.Code, w.Header().Get("Access-Control-Allow-Origin"))
	}
	for _, origin := range []string{"https://situs-jahat.example", "http://localhost.situs-jahat.example:8081", "http://192.168.1.5:8081"} {
		if got := preflight(origin).Header().Get("Access-Control-Allow-Origin"); got != "" {
			t.Errorf("origin %s diizinkan: %q", origin, got)
		}
	}

	// Di production, Swagger UI dan CORS tidak dipasang sama sekali.
	t.Setenv("APP_ENV", "production")
	prod, _ := NewEngine("uji", nil)
	for _, path := range []string{"/swagger/index.html", "/openapi.yaml"} {
		w := httptest.NewRecorder()
		prod.ServeHTTP(w, httptest.NewRequest(http.MethodGet, path, nil))
		if w.Code != http.StatusNotFound {
			t.Errorf("production GET %s: status = %d, want 404", path, w.Code)
		}
	}
}
