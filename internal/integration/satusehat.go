// Package integration berisi client untuk API eksternal. Komunikasi antar-service kita sendiri
// memakai gRPC; API milik pihak luar seperti SATUSEHAT memakai REST/JSON lewat go-resty.
package integration

import (
	"GoLang/internal/fhir"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"os"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/go-resty/resty/v2"
	"github.com/google/uuid"
)

const (
	tokenPath  = "/oauth2/v1/accesstoken"
	fhirPath   = "/fhir-r4/v1"
	maxBody    = 1 << 20 // respons lebih dari 1 MB ditolak (OWASP API10:2023)
	retryCount = 2
)

// DefaultAllowedHosts adalah domain resmi SATUSEHAT (production dan staging).
var DefaultAllowedHosts = []string{"api-satusehat.kemkes.go.id", "api-satusehat-stg.dto.kemkes.go.id"}

var (
	// ErrNotConfigured menandakan alamat SATUSEHAT belum diatur.
	ErrNotConfigured = errors.New("integrasi SATUSEHAT belum dikonfigurasi")
	// ErrHostNotAllowed menandakan alamat SATUSEHAT di luar allowlist (pencegahan SSRF, OWASP API7:2023).
	ErrHostNotAllowed = errors.New("alamat SATUSEHAT tidak diizinkan")
	// ErrPatientNotRegistered menandakan NIK pasien belum terdaftar di SATUSEHAT.
	ErrPatientNotRegistered = errors.New("pasien belum terdaftar di SATUSEHAT")
	// ErrUnavailable menandakan SATUSEHAT mati, terlalu lama menjawab, atau menolak kredensial kita.
	ErrUnavailable = errors.New("SATUSEHAT sedang tidak dapat dihubungi, coba lagi")
	// ErrRejected menandakan SATUSEHAT menolak data yang dikirim (HTTP 4xx).
	ErrRejected = errors.New("data ditolak oleh SATUSEHAT")
	// ErrInvalidResponse menandakan jawaban SATUSEHAT tidak sesuai format yang diharapkan.
	ErrInvalidResponse = errors.New("jawaban SATUSEHAT tidak valid")
)

var (
	nikRegex = regexp.MustCompile(`^[0-9]{16}$`)
	ihsRegex = regexp.MustCompile(`^P[0-9]{11}$`)
)

// Config adalah pengaturan client SATUSEHAT.
type Config struct {
	BaseURL      string
	ClientID     string
	ClientSecret string
	AllowedHosts []string
	// AllowLocal mengizinkan http://localhost untuk simulator. Selalu false di production.
	AllowLocal bool
	Timeout    time.Duration
}

// ConfigFromEnv membaca SATUSEHAT_* dari environment. ok bernilai false jika SATUSEHAT_BASE_URL kosong.
func ConfigFromEnv() (cfg Config, ok bool) {
	cfg = Config{
		BaseURL:      strings.TrimSpace(os.Getenv("SATUSEHAT_BASE_URL")),
		ClientID:     os.Getenv("SATUSEHAT_CLIENT_ID"),
		ClientSecret: os.Getenv("SATUSEHAT_CLIENT_SECRET"),
		AllowedHosts: slices.Clone(DefaultAllowedHosts),
		AllowLocal:   os.Getenv("APP_ENV") != "production",
		Timeout:      10 * time.Second,
	}
	for _, h := range strings.Split(os.Getenv("SATUSEHAT_ALLOWED_HOSTS"), ",") {
		if h = strings.TrimSpace(strings.ToLower(h)); h != "" {
			cfg.AllowedHosts = append(cfg.AllowedHosts, h)
		}
	}
	return cfg, cfg.BaseURL != ""
}

// SatusehatClient memanggil API SATUSEHAT: token OAuth2, pencarian pasien (GET), dan kirim Bundle (POST).
type SatusehatClient struct {
	client       *resty.Client
	clientID     string
	clientSecret string

	mu          sync.Mutex
	token       string
	tokenExpiry time.Time
}

// NewSatusehatClient memeriksa alamat terhadap allowlist lalu menyiapkan client dengan timeout dan retry.
func NewSatusehatClient(cfg Config) (*SatusehatClient, error) {
	base, err := ValidateBaseURL(cfg.BaseURL, cfg.AllowedHosts, cfg.AllowLocal)
	if err != nil {
		return nil, err
	}
	if cfg.ClientID == "" || cfg.ClientSecret == "" {
		return nil, fmt.Errorf("%w: SATUSEHAT_CLIENT_ID dan SATUSEHAT_CLIENT_SECRET wajib diisi", ErrNotConfigured)
	}
	if cfg.Timeout <= 0 {
		cfg.Timeout = 10 * time.Second
	}

	c := resty.New().
		SetBaseURL(base).
		SetTimeout(cfg.Timeout).   // tanpa timeout, server lambat membuat goroutine menggantung
		SetRetryCount(retryCount). // retry terbatas untuk gangguan sementara
		SetRetryWaitTime(500*time.Millisecond).
		SetRetryMaxWaitTime(2*time.Second).
		SetRedirectPolicy(resty.NoRedirectPolicy()). // redirect bisa dipakai membelokkan request ke alamat internal
		SetResponseBodyLimit(maxBody).
		SetHeader("User-Agent", "puskesmas-api/1.0").
		AddRetryCondition(retryable)
	return &SatusehatClient{client: c, clientID: cfg.ClientID, clientSecret: cfg.ClientSecret}, nil
}

// ValidateBaseURL memastikan alamat SATUSEHAT aman dipanggil (pencegahan SSRF):
// hanya https ke domain di allowlist, tanpa user:password, query, maupun fragment.
// http hanya untuk localhost/127.0.0.1 (simulator) dan hanya jika allowLocal bernilai true.
func ValidateBaseURL(raw string, allowedHosts []string, allowLocal bool) (string, error) {
	if raw == "" {
		return "", ErrNotConfigured
	}
	u, err := url.Parse(raw)
	if err != nil || u.Host == "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" || (u.Path != "" && u.Path != "/") {
		return "", fmt.Errorf("%w: format alamat harus https://host[:port]", ErrHostNotAllowed)
	}
	host := strings.ToLower(u.Hostname())
	local := host == "localhost" || host == "127.0.0.1"
	allowed := slices.Contains(allowedHosts, host) || (allowLocal && local)
	if !allowed {
		return "", fmt.Errorf("%w: %s tidak ada di allowlist", ErrHostNotAllowed, host)
	}
	if u.Scheme != "https" && !(u.Scheme == "http" && allowLocal && (local || !isPublicSatusehat(host))) {
		return "", fmt.Errorf("%w: wajib memakai https", ErrHostNotAllowed)
	}
	if port := u.Port(); port != "" {
		if _, err := strconv.Atoi(port); err != nil {
			return "", fmt.Errorf("%w: port tidak valid", ErrHostNotAllowed)
		}
	}
	return u.Scheme + "://" + net.JoinHostPort(host, portOrDefault(u)), nil
}

// isPublicSatusehat: domain resmi SATUSEHAT selalu wajib https, bahkan di development.
func isPublicSatusehat(host string) bool { return slices.Contains(DefaultAllowedHosts, host) }

func portOrDefault(u *url.URL) string {
	if p := u.Port(); p != "" {
		return p
	}
	if u.Scheme == "https" {
		return "443"
	}
	return "80"
}

// retryable: GET dan permintaan token boleh diulang. Kiriman Bundle tidak diulang otomatis,
// karena jika SATUSEHAT sebenarnya sudah menyimpan, pengulangan membuat Encounter ganda.
func retryable(resp *resty.Response, err error) bool {
	if resp == nil || resp.Request == nil {
		return false
	}
	req := resp.Request
	if req.Method != http.MethodGet && !strings.HasSuffix(req.URL, tokenPath) {
		return false
	}
	if errors.Is(err, resty.ErrResponseBodyTooLarge) || isDecodeError(err) {
		return false
	}
	if err != nil {
		return true
	}
	switch resp.StatusCode() {
	case http.StatusTooManyRequests, http.StatusBadGateway, http.StatusServiceUnavailable, http.StatusGatewayTimeout:
		return true
	}
	return false
}

// accessToken mengambil token OAuth2 client_credentials dan menyimpannya sampai hampir kedaluwarsa.
// Client secret dikirim di body form, bukan di URL, supaya tidak tercatat di log server mana pun.
func (s *SatusehatClient) accessToken(ctx context.Context) (string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.token != "" && time.Now().Before(s.tokenExpiry) {
		return s.token, nil
	}

	var result struct {
		AccessToken string `json:"access_token"`
		ExpiresIn   any    `json:"expires_in"` // SATUSEHAT mengirim angka dalam bentuk teks, mis. "3599"
	}
	resp, err := s.client.R().
		SetContext(ctx).
		SetQueryParam("grant_type", "client_credentials").
		SetFormData(map[string]string{"client_id": s.clientID, "client_secret": s.clientSecret}).
		SetResult(&result).
		Post(tokenPath)
	if err != nil {
		return "", callError("token", err)
	}
	if resp.IsError() {
		// 401 di sini berarti kredensial kita salah: masalah konfigurasi, bukan kesalahan pengguna.
		return "", fmt.Errorf("%w: token: status %d", ErrUnavailable, resp.StatusCode())
	}
	if result.AccessToken == "" || len(result.AccessToken) > 4096 {
		return "", fmt.Errorf("%w: token kosong", ErrInvalidResponse)
	}
	ttl := 300 * time.Second
	switch v := result.ExpiresIn.(type) {
	case string:
		if n, err := strconv.Atoi(v); err == nil {
			ttl = time.Duration(n) * time.Second
		}
	case float64:
		ttl = time.Duration(v) * time.Second
	}
	// Diperbarui 60 detik lebih awal agar token tidak habis di tengah request.
	s.token, s.tokenExpiry = result.AccessToken, time.Now().Add(max(ttl-60*time.Second, 30*time.Second))
	return s.token, nil
}

// FindPatientIHS mencari nomor IHS pasien berdasarkan NIK (HTTP GET).
func (s *SatusehatClient) FindPatientIHS(ctx context.Context, nik string) (string, error) {
	if !nikRegex.MatchString(nik) {
		return "", fmt.Errorf("%w: NIK harus 16 digit", ErrRejected)
	}
	token, err := s.accessToken(ctx)
	if err != nil {
		return "", err
	}
	var result struct {
		ResourceType string `json:"resourceType"`
		Entry        []struct {
			Resource struct {
				ResourceType string `json:"resourceType"`
				ID           string `json:"id"`
			} `json:"resource"`
		} `json:"entry"`
	}
	resp, err := s.client.R().
		SetContext(ctx).
		SetAuthToken(token). // token lewat header Authorization, bukan query parameter
		SetHeader("Accept", "application/fhir+json").
		SetQueryParam("identifier", fhir.SystemNIK+"|"+nik).
		SetResult(&result).
		Get(fhirPath + "/Patient")
	if err != nil {
		return "", callError("cari pasien", err)
	}
	if err := statusError(resp, "cari pasien"); err != nil {
		return "", err
	}
	// Jawaban pihak luar adalah input yang tidak tepercaya: format IHS diperiksa sebelum dipakai.
	if result.ResourceType != "Bundle" {
		return "", fmt.Errorf("%w: cari pasien: bukan Bundle", ErrInvalidResponse)
	}
	if len(result.Entry) == 0 {
		return "", ErrPatientNotRegistered
	}
	p := result.Entry[0].Resource
	if p.ResourceType != "Patient" || !ihsRegex.MatchString(p.ID) {
		return "", fmt.Errorf("%w: cari pasien: nomor IHS tidak valid", ErrInvalidResponse)
	}
	return p.ID, nil
}

// SendBundle mengirim Bundle transaction (HTTP POST) dan mengembalikan ID Encounter dari SATUSEHAT.
func (s *SatusehatClient) SendBundle(ctx context.Context, bundle fhir.Bundle) (string, error) {
	token, err := s.accessToken(ctx)
	if err != nil {
		return "", err
	}
	var result struct {
		ResourceType string `json:"resourceType"`
		Type         string `json:"type"`
		Entry        []struct {
			Response struct {
				Status       string `json:"status"`
				ResourceType string `json:"resourceType"`
				ResourceID   string `json:"resourceID"`
			} `json:"response"`
		} `json:"entry"`
	}
	resp, err := s.client.R().
		SetContext(ctx).
		SetAuthToken(token).
		SetHeader("Content-Type", "application/fhir+json").
		SetHeader("Accept", "application/fhir+json").
		SetBody(bundle).
		SetResult(&result).
		Post(fhirPath)
	if err != nil {
		return "", callError("kirim Bundle", err)
	}
	if err := statusError(resp, "kirim Bundle"); err != nil {
		return "", err
	}
	if result.ResourceType != "Bundle" || result.Type != "transaction-response" || len(result.Entry) != len(bundle.Entry) {
		return "", fmt.Errorf("%w: kirim Bundle: jumlah entry tidak sesuai", ErrInvalidResponse)
	}
	for _, e := range result.Entry {
		if e.Response.ResourceType == "Encounter" {
			if _, err := uuid.Parse(e.Response.ResourceID); err != nil {
				return "", fmt.Errorf("%w: kirim Bundle: ID Encounter tidak valid", ErrInvalidResponse)
			}
			return e.Response.ResourceID, nil
		}
	}
	return "", fmt.Errorf("%w: kirim Bundle: Encounter tidak ada di jawaban", ErrInvalidResponse)
}

// statusError mengubah status HTTP menjadi error. go-resty tidak menganggap 4xx/5xx sebagai error Go.
func statusError(resp *resty.Response, step string) error {
	code := resp.StatusCode()
	switch {
	case code == http.StatusOK || code == http.StatusCreated:
		return nil
	case code == http.StatusUnauthorized || code == http.StatusForbidden || code == http.StatusTooManyRequests || code >= 500:
		return fmt.Errorf("%w: %s: status %d", ErrUnavailable, step, code)
	case code >= 400:
		return fmt.Errorf("%w: %s: status %d", ErrRejected, step, code)
	}
	return fmt.Errorf("%w: %s: status %d", ErrInvalidResponse, step, code)
}

// callError membedakan jawaban rusak atau terlalu besar dari kegagalan jaringan. URL dibuang dari
// pesan error karena query pencarian pasien berisi NIK, dan pesan ini akan masuk ke log.
func callError(step string, err error) error {
	if errors.Is(err, resty.ErrResponseBodyTooLarge) || isDecodeError(err) {
		return fmt.Errorf("%w: %s: %s", ErrInvalidResponse, step, withoutURL(err))
	}
	return fmt.Errorf("%w: %s: %s", ErrUnavailable, step, withoutURL(err))
}

func withoutURL(err error) string {
	var urlErr *url.Error
	if errors.As(err, &urlErr) {
		return urlErr.Op + ": " + urlErr.Err.Error()
	}
	return err.Error()
}

func isDecodeError(err error) bool {
	var syntaxErr *json.SyntaxError
	var typeErr *json.UnmarshalTypeError
	return errors.As(err, &syntaxErr) || errors.As(err, &typeErr)
}
