package integration

import (
	"GoLang/internal/fhir"
	"GoLang/internal/satusehatsim"
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/google/uuid"
)

const (
	testClientID = "puskesmas-test"
	testSecret   = "rahasia-uji-0123456789"
	testNIK      = "3171010101900001"
)

func newClient(t *testing.T, baseURL string) *SatusehatClient {
	t.Helper()
	c, err := NewSatusehatClient(Config{
		BaseURL: baseURL, ClientID: testClientID, ClientSecret: testSecret, AllowLocal: true, Timeout: time.Second,
	})
	if err != nil {
		t.Fatal(err)
	}
	return c
}

// simulator menjalankan satusehat-sim asli di port acak, sambil menghitung request per path.
func simulator(t *testing.T) (*httptest.Server, map[string]*atomic.Int32) {
	t.Helper()
	hits := map[string]*atomic.Int32{"/oauth2/v1/accesstoken": {}, "/fhir-r4/v1/Patient": {}, "/fhir-r4/v1": {}}
	h := satusehatsim.New(testClientID, testSecret).Handler()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if c, ok := hits[r.URL.Path]; ok {
			c.Add(1)
		}
		h.ServeHTTP(w, r)
	}))
	t.Cleanup(srv.Close)
	return srv, hits
}

func encounterBundle(subject string) fhir.Bundle {
	return fhir.Bundle{ResourceType: "Bundle", Type: "transaction", Entry: []fhir.Entry{{
		FullURL:  "urn:uuid:" + uuid.NewString(),
		Resource: map[string]any{"resourceType": "Encounter", "status": "finished", "subject": map[string]string{"reference": subject}},
		Request:  fhir.EntryRequest{Method: "POST", URL: "Encounter"},
	}}}
}

func TestSatusehatFlow(t *testing.T) {
	srv, hits := simulator(t)
	c := newClient(t, srv.URL)
	ctx := context.Background()

	ihs, err := c.FindPatientIHS(ctx, testNIK)
	if err != nil || ihs != satusehatsim.IHSFromNIK(testNIK) {
		t.Fatalf("FindPatientIHS = %q, %v", ihs, err)
	}
	if _, err := c.FindPatientIHS(ctx, "9971010101900001"); !errors.Is(err, ErrPatientNotRegistered) {
		t.Errorf("NIK belum terdaftar: err = %v", err)
	}
	if _, err := c.FindPatientIHS(ctx, "12345"); !errors.Is(err, ErrRejected) {
		t.Errorf("NIK salah format: err = %v", err)
	}
	id, err := c.SendBundle(ctx, encounterBundle("Patient/"+ihs))
	if err != nil || uuid.Validate(id) != nil {
		t.Fatalf("SendBundle = %q, %v", id, err)
	}
	// Token dipakai ulang, tidak diminta setiap request.
	if n := hits["/oauth2/v1/accesstoken"].Load(); n != 1 {
		t.Errorf("permintaan token = %d, want 1", n)
	}
	// Bundle yang ditolak simulator (subject bukan IHS) menjadi ErrRejected.
	if _, err := c.SendBundle(ctx, encounterBundle("urn:uuid:"+uuid.NewString())); !errors.Is(err, ErrRejected) {
		t.Errorf("Bundle tanpa IHS: err = %v", err)
	}
}

func TestSatusehatWrongCredentials(t *testing.T) {
	srv, _ := simulator(t)
	c, _ := NewSatusehatClient(Config{BaseURL: srv.URL, ClientID: testClientID, ClientSecret: "salah-salah-salah-salah", AllowLocal: true})
	if _, err := c.FindPatientIHS(context.Background(), testNIK); !errors.Is(err, ErrUnavailable) {
		t.Errorf("secret salah: err = %v, want ErrUnavailable", err)
	}
}

// GET diulang maksimal 2 kali saat server sibuk; POST Bundle tidak pernah diulang otomatis.
func TestSatusehatRetry(t *testing.T) {
	sim, _ := simulator(t)
	var patientCalls, bundleCalls atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/fhir-r4/v1/Patient":
			if patientCalls.Add(1) < 3 {
				w.WriteHeader(http.StatusServiceUnavailable)
				return
			}
		case "/fhir-r4/v1":
			bundleCalls.Add(1)
			w.WriteHeader(http.StatusServiceUnavailable)
			return
		}
		proxy(w, r, sim.URL)
	}))
	defer srv.Close()
	c := newClient(t, srv.URL)

	if _, err := c.FindPatientIHS(context.Background(), testNIK); err != nil {
		t.Fatalf("GET seharusnya berhasil pada percobaan ke-3: %v", err)
	}
	if n := patientCalls.Load(); n != 3 {
		t.Errorf("GET dipanggil %d kali, want 3", n)
	}
	if _, err := c.SendBundle(context.Background(), encounterBundle("Patient/P01234567890")); !errors.Is(err, ErrUnavailable) {
		t.Errorf("POST 503: err = %v", err)
	}
	if n := bundleCalls.Load(); n != 1 {
		t.Errorf("POST Bundle dipanggil %d kali, want 1 (tidak boleh diulang, bisa jadi Encounter ganda)", n)
	}
}

// proxy meneruskan request ke simulator asli.
func proxy(w http.ResponseWriter, r *http.Request, target string) {
	req, _ := http.NewRequestWithContext(r.Context(), r.Method, target+r.URL.RequestURI(), r.Body)
	req.Header = r.Header.Clone()
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		w.WriteHeader(http.StatusBadGateway)
		return
	}
	defer resp.Body.Close()
	for k, v := range resp.Header {
		w.Header()[k] = v
	}
	w.WriteHeader(resp.StatusCode)
	buf := make([]byte, 32<<10)
	for {
		n, err := resp.Body.Read(buf)
		_, _ = w.Write(buf[:n])
		if err != nil {
			return
		}
	}
}

// Server yang lambat tidak boleh membuat request menggantung (timeout 1 detik di test).
func TestSatusehatTimeout(t *testing.T) {
	sim, _ := simulator(t)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/fhir-r4/v1" {
			select {
			case <-time.After(5 * time.Second):
			case <-r.Context().Done():
			}
			return
		}
		proxy(w, r, sim.URL)
	}))
	defer srv.Close()
	c := newClient(t, srv.URL)
	start := time.Now()
	_, err := c.SendBundle(context.Background(), encounterBundle("Patient/P01234567890"))
	if !errors.Is(err, ErrUnavailable) {
		t.Errorf("err = %v, want ErrUnavailable", err)
	}
	if d := time.Since(start); d > 3*time.Second {
		t.Errorf("menunggu %v, timeout tidak bekerja", d)
	}
}

// Jawaban pihak luar adalah input tidak tepercaya (OWASP API10:2023).
func TestSatusehatUntrustedResponses(t *testing.T) {
	sim, _ := simulator(t)
	cases := map[string]http.HandlerFunc{
		"IHS bukan format P+11 digit": func(w http.ResponseWriter, _ *http.Request) {
			_, _ = w.Write([]byte(`{"resourceType":"Bundle","entry":[{"resource":{"resourceType":"Patient","id":"../../admin"}}]}`))
		},
		"bukan JSON": func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`<html>bukan json</html>`))
		},
		"lebih dari 1 MB": func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"resourceType":"Bundle","pad":"` + strings.Repeat("x", 2<<20) + `"}`))
		},
	}
	// Redirect ke "server internal" yang menjawab dengan data valid: client tetap harus menolak
	// dan server internal tidak boleh tersentuh sama sekali.
	var internalHits atomic.Int32
	internal := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		internalHits.Add(1)
		_, _ = w.Write([]byte(`{"resourceType":"Bundle","entry":[{"resource":{"resourceType":"Patient","id":"P01234567890"}}]}`))
	}))
	defer internal.Close()
	cases["redirect ke alamat internal"] = func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, internal.URL+"/latest/meta-data", http.StatusFound)
	}
	defer func() {
		if n := internalHits.Load(); n != 0 {
			t.Errorf("redirect diikuti: server internal dipanggil %d kali", n)
		}
	}()
	for name, bad := range cases {
		t.Run(name, func(t *testing.T) {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Path == "/fhir-r4/v1/Patient" {
					bad(w, r)
					return
				}
				proxy(w, r, sim.URL)
			}))
			defer srv.Close()
			_, err := newClient(t, srv.URL).FindPatientIHS(context.Background(), testNIK)
			if err == nil {
				t.Fatal("jawaban rusak diterima")
			}
			if strings.Contains(err.Error(), testNIK) {
				t.Errorf("pesan error memuat NIK: %v", err)
			}
		})
	}
}

// Pesan error jaringan tidak boleh memuat URL, karena query pencarian pasien berisi NIK.
func TestSatusehatErrorHasNoNIK(t *testing.T) {
	sim, _ := simulator(t)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/fhir-r4/v1/Patient" {
			// Memutus koneksi tanpa jawaban.
			conn, _, _ := w.(http.Hijacker).Hijack()
			conn.Close()
			return
		}
		proxy(w, r, sim.URL)
	}))
	defer srv.Close()
	_, err := newClient(t, srv.URL).FindPatientIHS(context.Background(), testNIK)
	if !errors.Is(err, ErrUnavailable) || strings.Contains(err.Error(), testNIK) {
		t.Errorf("err = %v", err)
	}
}

// Pencegahan SSRF (OWASP API7:2023): hanya domain SATUSEHAT, https, dan localhost untuk simulator.
func TestValidateBaseURL(t *testing.T) {
	allowed := slices.Concat(DefaultAllowedHosts, []string{"satusehat-sim"})
	cases := []struct {
		url        string
		allowLocal bool
		ok         bool
	}{
		{"https://api-satusehat-stg.dto.kemkes.go.id", false, true},
		{"https://api-satusehat.kemkes.go.id/", false, true},
		{"http://api-satusehat.kemkes.go.id", true, false}, // domain resmi selalu https
		{"http://localhost:8085", true, true},
		{"http://127.0.0.1:8085", true, true},
		{"http://localhost:8085", false, false}, // production tidak boleh ke localhost
		{"https://localhost:8085", false, false},
		{"https://127.0.0.1", false, false},
		{"http://satusehat-sim:8085", true, true},
		{"http://satusehat-sim:8085", false, false},
		{"http://169.254.169.254", true, false},
		{"https://evil.example.com", true, false},
		{"https://api-satusehat.kemkes.go.id.evil.com", false, false},
		{"https://user:pass@api-satusehat.kemkes.go.id", false, false},
		{"https://api-satusehat.kemkes.go.id/fhir?x=1", false, false},
		{"https://api-satusehat.kemkes.go.id/lain", false, false},
		{"ftp://api-satusehat.kemkes.go.id", false, false},
		{"", true, false},
	}
	for _, tc := range cases {
		_, err := ValidateBaseURL(tc.url, allowed, tc.allowLocal)
		if (err == nil) != tc.ok {
			t.Errorf("ValidateBaseURL(%q, allowLocal=%v) err = %v, want ok=%v", tc.url, tc.allowLocal, err, tc.ok)
		}
	}
}
