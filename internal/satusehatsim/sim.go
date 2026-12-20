// Package satusehatsim adalah tiruan API SATUSEHAT untuk latihan dan pengujian. Bentuk alamat dan
// jawabannya mengikuti SATUSEHAT asli, tetapi datanya hanya disimpan di memori.
//
// Aturan simulasi:
//   - Pasien dengan NIK berawalan 99 dianggap belum terdaftar di SATUSEHAT.
//   - Nomor IHS pasien dibuat dari NIK, sehingga NIK yang sama selalu mendapat IHS yang sama.
package satusehatsim

import (
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"regexp"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"
)

const (
	tokenTTL     = time.Hour
	maxBody      = 1 << 20
	maxEncounter = 1000 // batas penyimpanan di memori
	systemNIK    = "https://fhir.kemkes.go.id/id/nik"
)

var nikRegex = regexp.MustCompile(`^[0-9]{16}$`)

// Server adalah simulator SATUSEHAT.
type Server struct {
	clientID, clientSecret string

	mu         sync.Mutex
	tokens     map[string]time.Time
	encounters map[string]json.RawMessage
	order      []string
}

// New membuat simulator yang hanya menerima client_id dan client_secret yang diberikan.
func New(clientID, clientSecret string) *Server {
	return &Server{
		clientID: clientID, clientSecret: clientSecret,
		tokens: map[string]time.Time{}, encounters: map[string]json.RawMessage{},
	}
}

// Handler mengembalikan rute simulator.
func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /health", func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, http.StatusOK, map[string]string{"service": "satusehat-sim", "status": "UP"})
	})
	mux.HandleFunc("POST /oauth2/v1/accesstoken", s.accessToken)
	mux.HandleFunc("GET /fhir-r4/v1/Patient", s.auth(s.searchPatient))
	mux.HandleFunc("POST /fhir-r4/v1", s.auth(s.transaction))
	mux.HandleFunc("GET /fhir-r4/v1/Encounter/{id}", s.auth(s.getEncounter))
	return mux
}

// accessToken meniru OAuth2 client_credentials SATUSEHAT.
func (s *Server) accessToken(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, 4096)
	if r.URL.Query().Get("grant_type") != "client_credentials" || r.ParseForm() != nil {
		outcome(w, http.StatusBadRequest, "invalid", "grant_type harus client_credentials")
		return
	}
	id, secret := r.PostForm.Get("client_id"), r.PostForm.Get("client_secret")
	// Perbandingan waktu-konstan agar secret tidak bisa ditebak dari lama jawaban.
	if subtle.ConstantTimeCompare([]byte(id), []byte(s.clientID)) != 1 ||
		subtle.ConstantTimeCompare([]byte(secret), []byte(s.clientSecret)) != 1 {
		outcome(w, http.StatusUnauthorized, "login", "client_id atau client_secret salah")
		return
	}
	buf := make([]byte, 24)
	_, _ = rand.Read(buf)
	token := hex.EncodeToString(buf)

	s.mu.Lock()
	now := time.Now()
	for t, exp := range s.tokens {
		if now.After(exp) {
			delete(s.tokens, t)
		}
	}
	s.tokens[token] = now.Add(tokenTTL)
	s.mu.Unlock()

	writeJSON(w, http.StatusOK, map[string]string{
		"access_token": token, "token_type": "BearerToken", "expires_in": fmt.Sprint(int(tokenTTL.Seconds()) - 1),
	})
}

// auth menolak request tanpa token yang masih berlaku.
func (s *Server) auth(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		token, ok := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
		s.mu.Lock()
		exp, found := s.tokens[token]
		s.mu.Unlock()
		if !ok || !found || time.Now().After(exp) {
			outcome(w, http.StatusUnauthorized, "login", "token tidak valid atau kedaluwarsa")
			return
		}
		next(w, r)
	}
}

// searchPatient meniru GET /Patient?identifier=https://fhir.kemkes.go.id/id/nik|{NIK}.
func (s *Server) searchPatient(w http.ResponseWriter, r *http.Request) {
	system, nik, _ := strings.Cut(r.URL.Query().Get("identifier"), "|")
	if system != systemNIK || !nikRegex.MatchString(nik) {
		outcome(w, http.StatusBadRequest, "invalid", "identifier harus "+systemNIK+"|<16 digit NIK>")
		return
	}
	bundle := map[string]any{"resourceType": "Bundle", "type": "searchset", "total": 0, "entry": []any{}}
	if !strings.HasPrefix(nik, "99") {
		bundle["total"] = 1
		bundle["entry"] = []any{map[string]any{"resource": map[string]any{
			"resourceType": "Patient", "id": IHSFromNIK(nik), "active": true,
		}}}
	}
	writeJSON(w, http.StatusOK, bundle)
}

// IHSFromNIK membuat nomor IHS tiruan (P + 11 digit) yang selalu sama untuk NIK yang sama.
func IHSFromNIK(nik string) string {
	sum := sha256.Sum256([]byte(nik))
	return fmt.Sprintf("P%011d", binary.BigEndian.Uint64(sum[:8])%100_000_000_000)
}

type bundleIn struct {
	ResourceType string `json:"resourceType"`
	Type         string `json:"type"`
	Entry        []struct {
		FullURL  string          `json:"fullUrl"`
		Resource json.RawMessage `json:"resource"`
		Request  struct {
			Method string `json:"method"`
			URL    string `json:"url"`
		} `json:"request"`
	} `json:"entry"`
}

// allowedResources adalah resource yang boleh dikirim lewat Bundle kunjungan.
var allowedResources = map[string]bool{
	"Organization": true, "Practitioner": true, "Location": true, "Patient": true,
	"Encounter": true, "Observation": true, "Condition": true, "MedicationRequest": true,
}

// transaction meniru POST Bundle transaction: memeriksa isi lalu memberi ID baru untuk setiap resource.
func (s *Server) transaction(w http.ResponseWriter, r *http.Request) {
	var in bundleIn
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxBody))
	if err := dec.Decode(&in); err != nil {
		outcome(w, http.StatusBadRequest, "structure", "body bukan JSON Bundle yang valid")
		return
	}
	if in.ResourceType != "Bundle" || in.Type != "transaction" || len(in.Entry) == 0 {
		outcome(w, http.StatusBadRequest, "structure", "resourceType harus Bundle dengan type transaction")
		return
	}

	type responseEntry struct {
		Response map[string]string `json:"response"`
	}
	out := make([]responseEntry, 0, len(in.Entry))
	var encounterID string
	var encounter json.RawMessage
	for i, e := range in.Entry {
		var head struct {
			ResourceType string `json:"resourceType"`
			Subject      *struct {
				Reference string `json:"reference"`
			} `json:"subject"`
		}
		if err := json.Unmarshal(e.Resource, &head); err != nil || !allowedResources[head.ResourceType] {
			outcome(w, http.StatusBadRequest, "not-supported", fmt.Sprintf("entry %d: resourceType tidak didukung", i))
			return
		}
		if e.Request.Method != http.MethodPost || e.Request.URL != head.ResourceType {
			outcome(w, http.StatusBadRequest, "invalid", fmt.Sprintf("entry %d: request harus POST %s", i, head.ResourceType))
			return
		}
		// Seperti SATUSEHAT asli: data klinis harus merujuk pasien lewat nomor IHS.
		if head.ResourceType == "Encounter" {
			if head.Subject == nil || !strings.HasPrefix(head.Subject.Reference, "Patient/P") {
				outcome(w, http.StatusBadRequest, "invalid", "Encounter.subject harus Patient/{nomor IHS}")
				return
			}
			if encounterID != "" {
				outcome(w, http.StatusBadRequest, "invalid", "satu Bundle hanya boleh berisi satu Encounter")
				return
			}
			encounterID, encounter = uuid.NewString(), e.Resource
		}
		id := uuid.NewString()
		if head.ResourceType == "Encounter" {
			id = encounterID
		}
		out = append(out, responseEntry{Response: map[string]string{
			"status": "201 Created", "resourceType": head.ResourceType, "resourceID": id,
			"location": head.ResourceType + "/" + id + "/_history/1",
		}})
	}
	if encounterID == "" {
		outcome(w, http.StatusBadRequest, "required", "Bundle wajib berisi Encounter")
		return
	}

	s.mu.Lock()
	if len(s.order) >= maxEncounter {
		delete(s.encounters, s.order[0])
		s.order = s.order[1:]
	}
	s.encounters[encounterID] = encounter
	s.order = append(s.order, encounterID)
	s.mu.Unlock()

	writeJSON(w, http.StatusOK, map[string]any{"resourceType": "Bundle", "type": "transaction-response", "entry": out})
}

// getEncounter mengembalikan Encounter yang pernah diterima, untuk dicek lewat Postman.
func (s *Server) getEncounter(w http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	enc, ok := s.encounters[r.PathValue("id")]
	s.mu.Unlock()
	if !ok {
		outcome(w, http.StatusNotFound, "not-found", "Encounter tidak ditemukan")
		return
	}
	var resource map[string]any
	_ = json.Unmarshal(enc, &resource)
	resource["id"] = r.PathValue("id")
	writeJSON(w, http.StatusOK, resource)
}

// outcome menulis OperationOutcome, format error standar FHIR.
func outcome(w http.ResponseWriter, status int, code, message string) {
	writeJSON(w, status, map[string]any{
		"resourceType": "OperationOutcome",
		"issue":        []any{map[string]string{"severity": "error", "code": code, "diagnostics": message}},
	})
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/fhir+json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}
