package visit

import (
	"GoLang/internal/contract"
	"GoLang/pkg/middleware"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
)

var (
	testTenant   = uuid.New()
	testPatient  = uuid.New()
	testClinic   = uuid.New()
	testDoctor   = uuid.New()
	dbErrorID    = uuid.New()
	masterDownID = uuid.New()
	inactiveBPJS = uuid.New()
)

// fakeMaster hanya mengenal satu pasien, satu dokter, dan satu poli pada testTenant.
type fakeMaster struct{}

func (fakeMaster) CheckRegistration(_ context.Context, tenantID, patientID, doctorID, clinicID uuid.UUID) (contract.RegistrationCheck, error) {
	switch patientID {
	case dbErrorID:
		return contract.RegistrationCheck{}, errors.New("rahasia: koneksi database putus")
	case masterDownID:
		return contract.RegistrationCheck{}, fmt.Errorf("%w: rahasia alamat service", contract.ErrUnavailable)
	}
	return contract.RegistrationCheck{
		PatientExists:  tenantID == testTenant && (patientID == testPatient || patientID == inactiveBPJS),
		BPJSActive:     patientID != inactiveBPJS,
		DoctorInClinic: tenantID == testTenant && doctorID == testDoctor && clinicID == testClinic,
	}, nil
}

type fakeRepo struct {
	Repository
	saved []*Visit
}

func (f *fakeRepo) RegisterVisitWithQueue(_ context.Context, v *Visit) (*Queue, error) {
	if len(f.saved) > 0 {
		return nil, ErrDuplicateVisit
	}
	f.saved = append(f.saved, v)
	return &Queue{VisitID: v.ID, QueueNumber: 1, QueueCode: "A-001", Status: QueueStatusWaiting}, nil
}

func send(svc *Service, tenantID uuid.UUID, body string) *httptest.ResponseRecorder {
	return sendTo(svc, tenantID, http.MethodPost, "/api/v1/visits", body)
}

func sendTo(svc *Service, tenantID uuid.UUID, method, path, body string) *httptest.ResponseRecorder {
	gin.SetMode(gin.TestMode)
	r := gin.New()
	// Pengganti RequireAuth khusus test: role disesuaikan dengan rute yang diuji.
	role := middleware.RolePetugas
	if strings.HasSuffix(path, "/vital-signs") {
		role = middleware.RolePerawat
	}
	r.Use(func(c *gin.Context) {
		c.Set(middleware.ContextTenantID, tenantID.String())
		c.Set(middleware.ContextRole, role)
	})
	NewHandler(svc).RegisterRoutes(r.Group("/api/v1"))
	w := httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(method, path, strings.NewReader(body)))
	return w
}

func visitBody(patientID, clinicID, doctorID uuid.UUID) string {
	b, _ := json.Marshal(CreateVisitRequest{PatientID: patientID.String(), ClinicID: clinicID.String(), DoctorID: doctorID.String()})
	return string(b)
}

func TestRegisterVisitNegativeCases(t *testing.T) {
	valid := visitBody(testPatient, testClinic, testDoctor)
	tests := []struct {
		name, body string
		tenant     uuid.UUID
		want       int
	}{
		{"pasien tidak ada", visitBody(uuid.New(), testClinic, testDoctor), testTenant, http.StatusNotFound},
		{"pasien tenant lain", valid, uuid.New(), http.StatusNotFound},
		{"dokter lintas poli", visitBody(testPatient, uuid.New(), testDoctor), testTenant, http.StatusBadRequest},
		{"patient_id bukan UUID", `{"patient_id":"1","clinic_id":"2","doctor_id":"3"}`, testTenant, http.StatusBadRequest},
		{"field kosong", `{}`, testTenant, http.StatusBadRequest},
		{"database error", visitBody(dbErrorID, testClinic, testDoctor), testTenant, http.StatusInternalServerError},
		{"BPJS tidak aktif", visitBody(inactiveBPJS, testClinic, testDoctor), testTenant, http.StatusBadRequest},
		{"master-svc mati", visitBody(masterDownID, testClinic, testDoctor), testTenant, http.StatusServiceUnavailable},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			repo := &fakeRepo{}
			w := send(NewService(repo, fakeMaster{}), tc.tenant, tc.body)
			if w.Code != tc.want {
				t.Fatalf("status = %d, want %d, body = %s", w.Code, tc.want, w.Body.String())
			}
			if len(repo.saved) != 0 {
				t.Fatal("kunjungan tidak boleh tersimpan")
			}
			if strings.Contains(w.Body.String(), "rahasia") {
				t.Fatal("detail error internal bocor ke client")
			}
		})
	}
}

func TestRegisterVisitIgnoresServerFieldsAndRejectsDuplicate(t *testing.T) {
	repo := &fakeRepo{}
	svc := NewService(repo, fakeMaster{})
	// 15 Desember 18:00 UTC sudah tanggal 16 Desember di WIB.
	svc.now = func() time.Time { return time.Date(2026, 12, 15, 18, 0, 0, 0, time.UTC) }

	body := strings.TrimSuffix(visitBody(testPatient, testClinic, testDoctor), "}") +
		`,"status":"COMPLETED","queue_number":99,"visit_date":"2020-01-01"}`
	w := send(svc, testTenant, body)
	var got struct {
		Data VisitResponse `json:"data"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &got); err != nil {
		t.Fatal(err)
	}
	if w.Code != http.StatusCreated || got.Data.Status != StatusRegistered || got.Data.QueueNumber != 1 || got.Data.VisitDate != "2026-12-16" {
		t.Fatalf("status = %d, data = %+v", w.Code, got.Data)
	}

	if w := send(svc, testTenant, body); w.Code != http.StatusConflict {
		t.Fatalf("pendaftaran ganda status = %d, want 409", w.Code)
	}
}
