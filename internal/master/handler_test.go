package master

import (
	"GoLang/pkg/middleware"
	"GoLang/pkg/response"
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
)

func setupTestRouter() *gin.Engine {
	gin.SetMode(gin.TestMode)
	r := gin.New()
	r.Use(gin.Recovery())
	r.Use(middleware.CorrelationID())
	// Pengganti RequireAuth khusus test: tenant dipilih lewat header.
	r.Use(func(c *gin.Context) {
		tenant := c.GetHeader("X-Tenant-ID")
		if tenant == "" {
			tenant = "puskesmas-01"
		}
		c.Set(middleware.ContextTenantID, tenant)
		c.Set(middleware.ContextRole, middleware.RoleAdmin)
	})

	svc := newTestService()
	h := NewHandler(svc)

	v1 := r.Group("/api/v1")
	h.RegisterRoutes(v1)
	return r
}

func performJSON(r *gin.Engine, method, target, body string, headers map[string]string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, target, bytes.NewBufferString(body))
	req.Header.Set("Content-Type", "application/json")
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	return w
}

func TestValidateBPJSEndpoint(t *testing.T) {
	r := setupTestRouter()

	tests := []struct {
		name       string
		payload    string
		wantStatus int
		wantMasked string
	}{
		{
			name:       "valid BPJS returns 200 with masked BPJS",
			payload:    `{"nik":"3201010101900001","no_bpjs":"0001234567890","gender":"L"}`,
			wantStatus: http.StatusOK,
			wantMasked: "0001*****7890",
		},
		{
			name:       "invalid NIK returns 400",
			payload:    `{"nik":"12345","no_bpjs":"0001234567890","gender":"L"}`,
			wantStatus: http.StatusBadRequest,
		},
		{
			name:       "invalid BPJS returns 400",
			payload:    `{"nik":"3201010101900001","no_bpjs":"123","gender":"P"}`,
			wantStatus: http.StatusBadRequest,
		},
		{
			name:       "invalid gender returns 400",
			payload:    `{"nik":"3201010101900001","no_bpjs":"0001234567890","gender":"X"}`,
			wantStatus: http.StatusBadRequest,
		},
		{
			name:       "malformed JSON returns 400",
			payload:    `{"nik":`,
			wantStatus: http.StatusBadRequest,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			w := performJSON(r, http.MethodPost, "/api/v1/patients/validate-bpjs", tc.payload, nil)
			if w.Code != tc.wantStatus {
				t.Fatalf("status = %d, want %d, body = %s", w.Code, tc.wantStatus, w.Body.String())
			}

			if tc.wantStatus == http.StatusOK {
				var resp struct {
					Success bool                 `json:"success"`
					Data    ValidateBPJSResponse `json:"data"`
				}
				if err := json.Unmarshal(w.Body.Bytes(), &resp); err != nil {
					t.Fatalf("unmarshal response: %v", err)
				}
				if !resp.Success || resp.Data.NoBPJSMasked != tc.wantMasked {
					t.Fatalf("unexpected response: %+v", resp)
				}
			}
		})
	}
}

func TestPatientLifecycleUUIDAndNegativeMatrix(t *testing.T) {
	r := setupTestRouter()

	// Menyertakan field internal "id" dan "deleted_at" untuk menguji mitigasi Mass Assignment (BOPLA).
	massAssignmentID := "99999999-9999-9999-9999-999999999999"
	validPayload := `{
		"id": "` + massAssignmentID + `",
		"deleted_at": "2020-01-01T00:00:00Z",
		"nik": "3201010101900001",
		"full_name": "Budi Santoso",
		"birth_date": "1990-01-01",
		"address": "Jl. Kesehatan No. 10",
		"no_bpjs": "0001234567890",
		"gender": "L"
	}`

	// 1. Register patient in default tenant -> 201 Created, ID di-generate server (mass assignment diabaikan).
	w := performJSON(r, http.MethodPost, "/api/v1/patients", validPayload, nil)
	if w.Code != http.StatusCreated {
		t.Fatalf("register status = %d, want 201, body = %s", w.Code, w.Body.String())
	}
	var regResp struct {
		Success bool            `json:"success"`
		Data    PatientResponse `json:"data"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &regResp); err != nil {
		t.Fatalf("unmarshal register response: %v", err)
	}
	if regResp.Data.ID == "" || regResp.Data.ID == massAssignmentID {
		t.Fatalf("server must generate UUID and ignore client-supplied id; got %q", regResp.Data.ID)
	}
	if regResp.Data.NoBPJSMasked != "0001*****7890" {
		t.Fatalf("NoBPJSMasked = %q, want 0001*****7890", regResp.Data.NoBPJSMasked)
	}

	// 2. Duplicate NIK -> 409 Conflict.
	if wDup := performJSON(r, http.MethodPost, "/api/v1/patients", validPayload, nil); wDup.Code != http.StatusConflict {
		t.Fatalf("duplicate status = %d, want 409", wDup.Code)
	}

	// 3. Same NIK on another tenant -> 201 Created.
	if wOther := performJSON(r, http.MethodPost, "/api/v1/patients", validPayload, map[string]string{
		"X-Tenant-ID": "puskesmas-02",
	}); wOther.Code != http.StatusCreated {
		t.Fatalf("other tenant status = %d, want 201", wOther.Code)
	}

	// 4. Search by NIK & Search by BPJS (termasuk rute /master/patients/search-bpjs) -> 200 OK.
	if wSearch := performJSON(r, http.MethodPost, "/api/v1/patients/search", `{"nik":"3201010101900001"}`, nil); wSearch.Code != http.StatusOK {
		t.Fatalf("search NIK status = %d, want 200", wSearch.Code)
	}
	if wBPJS := performJSON(r, http.MethodPost, "/api/v1/master/patients/search-bpjs", `{"no_bpjs":"0001234567890"}`, nil); wBPJS.Code != http.StatusOK {
		t.Fatalf("search BPJS status = %d, want 200, body = %s", wBPJS.Code, wBPJS.Body.String())
	}

	// 5. Get by UUID on owner tenant -> 200 OK; cross-tenant -> 404 Not Found; integer ID -> 400 Bad Request.
	if wGet := performJSON(r, http.MethodGet, "/api/v1/patients/"+regResp.Data.ID, "", nil); wGet.Code != http.StatusOK {
		t.Fatalf("get by uuid status = %d, want 200", wGet.Code)
	}
	if wCross := performJSON(r, http.MethodGet, "/api/v1/patients/"+regResp.Data.ID, "", map[string]string{
		"X-Tenant-ID": "puskesmas-02",
	}); wCross.Code != http.StatusNotFound {
		t.Fatalf("cross tenant get status = %d, want 404", wCross.Code)
	}
	if wBadID := performJSON(r, http.MethodGet, "/api/v1/patients/1", "", nil); wBadID.Code != http.StatusBadRequest {
		t.Fatalf("non-UUID id status = %d, want 400", wBadID.Code)
	}

	// 6. List pagination valid -> 200 OK; invalid pagination -> 400 Bad Request.
	wList := performJSON(r, http.MethodGet, "/api/v1/patients?page=1&limit=10", "", nil)
	if wList.Code != http.StatusOK {
		t.Fatalf("list status = %d, want 200", wList.Code)
	}
	var listResp struct {
		Success bool                    `json:"success"`
		Data    []PatientResponse       `json:"data"`
		Meta    response.PaginationMeta `json:"meta"`
	}
	if err := json.Unmarshal(wList.Body.Bytes(), &listResp); err != nil {
		t.Fatalf("unmarshal list: %v", err)
	}
	if len(listResp.Data) != 1 || listResp.Meta.Total != 1 {
		t.Fatalf("unexpected list response: %+v", listResp)
	}
	for _, target := range []string{
		"/api/v1/patients?page=-1&limit=10",
		"/api/v1/patients?page=1&limit=500",
	} {
		if wNeg := performJSON(r, http.MethodGet, target, "", nil); wNeg.Code != http.StatusBadRequest {
			t.Fatalf("GET %s status = %d, want 400", target, wNeg.Code)
		}
	}
}

func TestClinicsAndDoctorsEndpoints(t *testing.T) {
	r := setupTestRouter()

	// 1. Create clinic -> 201 Created.
	wClinic := performJSON(r, http.MethodPost, "/api/v1/clinics", `{"code":"POLI-UMUM","name":"Poli Umum","description":"Umum"}`, nil)
	if wClinic.Code != http.StatusCreated {
		t.Fatalf("create clinic status = %d, want 201, body = %s", wClinic.Code, wClinic.Body.String())
	}
	var clinicResp struct {
		Data ClinicResponse `json:"data"`
	}
	if err := json.Unmarshal(wClinic.Body.Bytes(), &clinicResp); err != nil {
		t.Fatalf("unmarshal clinic: %v", err)
	}

	// 2. Duplicate clinic code -> 409 Conflict.
	if wDup := performJSON(r, http.MethodPost, "/api/v1/clinics", `{"code":"POLI-UMUM","name":"Poli Umum 2"}`, nil); wDup.Code != http.StatusConflict {
		t.Fatalf("duplicate clinic status = %d, want 409", wDup.Code)
	}

	// 3. Create doctor with non-existent clinic_id -> 404 Not Found.
	fictionalDoctor := `{"clinic_id":"` + uuid.NewString() + `","sip_number":"SIP-001","full_name":"dr. Ani","specialization":"Umum"}`
	if wBadDoc := performJSON(r, http.MethodPost, "/api/v1/doctors", fictionalDoctor, nil); wBadDoc.Code != http.StatusNotFound {
		t.Fatalf("doctor with fictional clinic_id status = %d, want 404, body = %s", wBadDoc.Code, wBadDoc.Body.String())
	}

	// 4. Create doctor with valid clinic_id -> 201 Created.
	validDoctor := `{"clinic_id":"` + clinicResp.Data.ID + `","sip_number":"SIP-001","full_name":"dr. Ani","specialization":"Umum"}`
	if wDoc := performJSON(r, http.MethodPost, "/api/v1/doctors", validDoctor, nil); wDoc.Code != http.StatusCreated {
		t.Fatalf("create doctor status = %d, want 201, body = %s", wDoc.Code, wDoc.Body.String())
	}

	// 5. List clinics & doctors -> 200 OK.
	if wListClinics := performJSON(r, http.MethodGet, "/api/v1/clinics?page=1&limit=10", "", nil); wListClinics.Code != http.StatusOK {
		t.Fatalf("list clinics status = %d, want 200", wListClinics.Code)
	}
	if wListDoctors := performJSON(r, http.MethodGet, "/api/v1/doctors?page=1&limit=10", "", nil); wListDoctors.Code != http.StatusOK {
		t.Fatalf("list doctors status = %d, want 200", wListDoctors.Code)
	}
}
