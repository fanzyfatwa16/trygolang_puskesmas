package app

import (
	"GoLang/pkg/logger"
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"github.com/gin-gonic/gin"
	"go.uber.org/zap"
)

type safeBuffer struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

func (b *safeBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.Write(p)
}

func (b *safeBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.String()
}

func captureLogs(t *testing.T) *safeBuffer {
	t.Helper()
	out := &safeBuffer{}
	t.Cleanup(zap.ReplaceGlobals(logger.New("uji", out)))
	return out
}

// Semua log berupa JSON, satu correlation ID terlihat di HTTP dan gRPC, dan rahasia tidak ikut tercatat.
func TestStructuredLogs(t *testing.T) {
	out := captureLogs(t)
	s := startServices(t)
	loket := s.login("loket_menteng")
	doctor, patient := s.list("/api/v1/doctors", loket)[0], s.list("/api/v1/patients", loket)[0]
	loket["X-Correlation-ID"] = "uji-log"
	s.want("cari NIK", 200, http.MethodPost, s.master.URL+"/api/v1/patients/search", `{"nik":"3171011505900001"}`, loket)
	s.want("daftar", 201, http.MethodPost, s.visit.URL+"/api/v1/visits?nik=3171011505900001", registerBody(patient, doctor), loket)
	s.want("loket membuat resep", 403, http.MethodPost, s.medical.URL+"/api/v1/visits/x/prescriptions", "{}", loket)

	found := map[string]bool{}
	for _, line := range strings.Split(strings.TrimSpace(out.String()), "\n") {
		var entry map[string]any
		if err := json.Unmarshal([]byte(line), &entry); err != nil {
			t.Fatalf("log bukan JSON: %q", line)
		}
		if entry["correlation_id"] == "uji-log" {
			if entry["role"] != "PETUGAS" {
				t.Errorf("role = %v, want PETUGAS", entry["role"])
			}
			found[entry["msg"].(string)+" "+entry["level"].(string)] = true
		}
	}
	for _, want := range []string{"http_request info", "http_request warn", "grpc_request info"} {
		if !found[want] {
			t.Errorf("log %q dengan correlation ID uji-log tidak ditemukan", want)
		}
	}
	for _, secret := range []string{"Puskesmas123!", strings.TrimPrefix(loket["Authorization"], "Bearer "), testKey, "3171011505900001"} {
		if strings.Contains(out.String(), secret) {
			t.Error("log memuat password, token, kunci, atau NIK")
		}
	}
}

func TestPanicIsLoggedNotLeaked(t *testing.T) {
	out := captureLogs(t)
	gin.SetMode(gin.TestMode)
	r, v1 := NewEngine("uji", nil)
	v1.GET("/panic", func(*gin.Context) { panic("detail rahasia") })
	w := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/api/v1/panic", nil)
	req.Header.Set("X-Correlation-ID", "uji-panic")
	r.ServeHTTP(w, req)

	if w.Code != http.StatusInternalServerError || strings.Contains(w.Body.String(), "rahasia") {
		t.Fatalf("status = %d, body = %s", w.Code, w.Body.String())
	}
	logs := out.String()
	if !strings.Contains(logs, "detail rahasia") || !strings.Contains(logs, `"status":500`) || strings.Count(logs, "uji-panic") != 2 {
		t.Fatalf("log panic tidak lengkap: %s", logs)
	}
}
