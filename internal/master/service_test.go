package master

import (
	"context"
	"errors"
	"strings"
	"sync"
	"testing"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

var (
	seedTenant01ID = uuid.MustParse("11111111-1111-1111-1111-111111111111")
	seedTenant02ID = uuid.MustParse("22222222-2222-2222-2222-222222222222")
)

type mockTenantRepo struct {
	tenants []*Tenant
}

func newSeededMockTenantRepo() *mockTenantRepo {
	return &mockTenantRepo{
		tenants: []*Tenant{
			{ID: seedTenant01ID, Code: "puskesmas-01", Name: "Puskesmas Menteng", IsActive: true},
			{ID: seedTenant02ID, Code: "puskesmas-02", Name: "Puskesmas Gambir", IsActive: true},
		},
	}
}

func (m *mockTenantRepo) FindByIDOrCode(_ context.Context, identifier string) (*Tenant, error) {
	trimmed := strings.TrimSpace(identifier)
	for _, t := range m.tenants {
		if t.IsActive && (t.ID.String() == trimmed || t.Code == trimmed) {
			return t, nil
		}
	}
	return nil, ErrTenantNotFound
}

type mockPatientRepo struct {
	mu    sync.RWMutex
	items []Patient
}

func (m *mockPatientRepo) Create(_ context.Context, p *Patient) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, existing := range m.items {
		if existing.TenantID == p.TenantID && existing.NIK == p.NIK {
			return ErrDuplicateNIK
		}
		if existing.TenantID == p.TenantID && existing.NoBPJS == p.NoBPJS {
			return ErrDuplicateBPJS
		}
	}
	m.items = append(m.items, *p)
	return nil
}

func (m *mockPatientRepo) FindByID(_ context.Context, tenantID, id uuid.UUID) (*Patient, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	for i := range m.items {
		if m.items[i].TenantID == tenantID && m.items[i].ID == id {
			p := m.items[i]
			return &p, nil
		}
	}
	return nil, ErrPatientNotFound
}

func (m *mockPatientRepo) FindByNIK(_ context.Context, tenantID uuid.UUID, nik string) (*Patient, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	for i := range m.items {
		if m.items[i].TenantID == tenantID && m.items[i].NIK == nik {
			p := m.items[i]
			return &p, nil
		}
	}
	return nil, ErrPatientNotFound
}

func (m *mockPatientRepo) FindByBPJS(_ context.Context, tenantID uuid.UUID, noBPJS string) (*Patient, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	for i := range m.items {
		if m.items[i].TenantID == tenantID && m.items[i].NoBPJS == noBPJS {
			p := m.items[i]
			return &p, nil
		}
	}
	return nil, ErrPatientNotFound
}

func (m *mockPatientRepo) List(_ context.Context, tenantID uuid.UUID, page, limit int, keyword string) ([]Patient, int64, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	var filtered []Patient
	kw := strings.ToLower(strings.TrimSpace(keyword))
	for _, p := range m.items {
		if p.TenantID != tenantID {
			continue
		}
		if kw != "" && !strings.Contains(strings.ToLower(p.FullName), kw) {
			continue
		}
		filtered = append(filtered, p)
	}
	total := int64(len(filtered))
	start := (page - 1) * limit
	if start >= len(filtered) {
		return []Patient{}, total, nil
	}
	end := start + limit
	if end > len(filtered) {
		end = len(filtered)
	}
	return filtered[start:end], total, nil
}

func (m *mockPatientRepo) Update(_ context.Context, p *Patient) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, other := range m.items {
		if other.TenantID != p.TenantID || other.ID == p.ID {
			continue
		}
		if other.NIK == p.NIK {
			return ErrDuplicateNIK
		}
		if other.NoBPJS == p.NoBPJS {
			return ErrDuplicateBPJS
		}
	}
	for i := range m.items {
		if m.items[i].TenantID == p.TenantID && m.items[i].ID == p.ID {
			m.items[i] = *p
			return nil
		}
	}
	return ErrPatientNotFound
}

type mockClinicRepo struct {
	mu    sync.RWMutex
	items []Clinic
}

func (m *mockClinicRepo) Create(_ context.Context, c *Clinic) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, existing := range m.items {
		if existing.TenantID == c.TenantID && existing.Code == c.Code {
			return ErrDuplicateClinicCode
		}
	}
	m.items = append(m.items, *c)
	return nil
}

func (m *mockClinicRepo) FindByID(_ context.Context, tenantID, id uuid.UUID) (*Clinic, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	for i := range m.items {
		if m.items[i].TenantID == tenantID && m.items[i].ID == id {
			c := m.items[i]
			return &c, nil
		}
	}
	return nil, ErrClinicNotFound
}

func (m *mockClinicRepo) FindByCode(_ context.Context, tenantID uuid.UUID, code string) (*Clinic, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	for i := range m.items {
		if m.items[i].TenantID == tenantID && m.items[i].Code == code {
			c := m.items[i]
			return &c, nil
		}
	}
	return nil, ErrClinicNotFound
}

func (m *mockClinicRepo) List(_ context.Context, tenantID uuid.UUID, page, limit int) ([]Clinic, int64, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	var filtered []Clinic
	for _, c := range m.items {
		if c.TenantID == tenantID {
			filtered = append(filtered, c)
		}
	}
	total := int64(len(filtered))
	start := (page - 1) * limit
	if start >= len(filtered) {
		return []Clinic{}, total, nil
	}
	end := start + limit
	if end > len(filtered) {
		end = len(filtered)
	}
	return filtered[start:end], total, nil
}

type mockDoctorRepo struct {
	mu    sync.RWMutex
	items []Doctor
}

func (m *mockDoctorRepo) Create(_ context.Context, d *Doctor) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, existing := range m.items {
		if existing.TenantID == d.TenantID && existing.SIPNumber == d.SIPNumber {
			return ErrDuplicateSIP
		}
	}
	m.items = append(m.items, *d)
	return nil
}

func (m *mockDoctorRepo) FindBySIP(_ context.Context, tenantID uuid.UUID, sip string) (*Doctor, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	for i := range m.items {
		if m.items[i].TenantID == tenantID && m.items[i].SIPNumber == sip {
			d := m.items[i]
			return &d, nil
		}
	}
	return nil, gorm.ErrRecordNotFound
}

func (m *mockDoctorRepo) FindByID(_ context.Context, tenantID, id uuid.UUID) (*Doctor, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	for i := range m.items {
		if m.items[i].TenantID == tenantID && m.items[i].ID == id {
			d := m.items[i]
			return &d, nil
		}
	}
	return nil, ErrDoctorNotFound
}

func (m *mockDoctorRepo) ExistsActiveInClinic(_ context.Context, tenantID, doctorID, clinicID uuid.UUID) (bool, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	for _, d := range m.items {
		if d.TenantID == tenantID && d.ID == doctorID && d.ClinicID == clinicID && d.IsActive {
			return true, nil
		}
	}
	return false, nil
}

func (m *mockDoctorRepo) List(_ context.Context, tenantID uuid.UUID, page, limit int) ([]Doctor, int64, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	var filtered []Doctor
	for _, d := range m.items {
		if d.TenantID == tenantID {
			filtered = append(filtered, d)
		}
	}
	total := int64(len(filtered))
	start := (page - 1) * limit
	if start >= len(filtered) {
		return []Doctor{}, total, nil
	}
	end := start + limit
	if end > len(filtered) {
		end = len(filtered)
	}
	return filtered[start:end], total, nil
}

func newTestService() *Service {
	return NewService(
		newSeededMockTenantRepo(),
		&mockPatientRepo{},
		&mockClinicRepo{},
		&mockDoctorRepo{},
	)
}

func TestServicePatientRegistrationAndSearchBPJS(t *testing.T) {
	ctx := context.Background()
	svc := newTestService()

	req := CreatePatientRequest{
		NIK:       "3201010101900001",
		FullName:  "Budi Santoso",
		BirthDate: "1990-01-01",
		Gender:    "L",
		NoBPJS:    "0001234567890",
		Phone:     "08123456789",
		Address:   "Jl. Kesehatan No. 10",
	}

	created, err := svc.RegisterPatient(ctx, "puskesmas-01", req)
	if err != nil {
		t.Fatalf("RegisterPatient unexpected error: %v", err)
	}
	if created.ID == uuid.Nil || created.TenantID != seedTenant01ID {
		t.Fatalf("unexpected created patient identity: id=%s tenant=%s", created.ID, created.TenantID)
	}

	// Duplikat NIK pada tenant yang sama harus ditolak.
	if _, err := svc.RegisterPatient(ctx, "puskesmas-01", req); !errors.Is(err, ErrDuplicateNIK) {
		t.Fatalf("expected ErrDuplicateNIK, got %v", err)
	}

	// Duplikat NoBPJS dengan NIK berbeda pada tenant sama harus ditolak.
	reqDiffNIK := req
	reqDiffNIK.NIK = "3201010101900002"
	if _, err := svc.RegisterPatient(ctx, "puskesmas-01", reqDiffNIK); !errors.Is(err, ErrDuplicateBPJS) {
		t.Fatalf("expected ErrDuplicateBPJS, got %v", err)
	}

	// Tenant berbeda (puskesmas-02) diizinkan mendaftarkan NIK & BPJS yang sama (isolasi multi-tenant).
	if _, err := svc.RegisterPatient(ctx, "puskesmas-02", req); err != nil {
		t.Fatalf("expected isolated registration on puskesmas-02, got %v", err)
	}

	// Pencarian BPJS pada tenant yang tepat berhasil dan DTO response menyamarkan nomor BPJS.
	found, err := svc.SearchPatientByBPJS(ctx, "puskesmas-01", "0001234567890")
	if err != nil {
		t.Fatalf("SearchPatientByBPJS unexpected error: %v", err)
	}
	dto := ToPatientResponse(found)
	if dto.NoBPJSMasked != "0001*****7890" {
		t.Fatalf("NoBPJSMasked = %q, want %q", dto.NoBPJSMasked, "0001*****7890")
	}

	// Tenant tidak dikenal harus ditolak.
	if _, err := svc.SearchPatientByBPJS(ctx, "puskesmas-99", "0001234567890"); !errors.Is(err, ErrTenantNotFound) {
		t.Fatalf("expected ErrTenantNotFound, got %v", err)
	}
}

func TestServiceClinicAndDoctorRelation(t *testing.T) {
	ctx := context.Background()
	svc := newTestService()

	clinic, err := svc.CreateClinic(ctx, "puskesmas-01", CreateClinicRequest{
		Code:        "poli-umum",
		Name:        "Poli Umum",
		Description: "Pelayanan kesehatan umum",
	})
	if err != nil {
		t.Fatalf("CreateClinic unexpected error: %v", err)
	}
	if clinic.Code != "POLI-UMUM" {
		t.Fatalf("clinic.Code = %q, want POLI-UMUM", clinic.Code)
	}

	// Duplikat kode poli pada tenant yang sama ditolak.
	if _, err := svc.CreateClinic(ctx, "puskesmas-01", CreateClinicRequest{
		Code: "POLI-UMUM",
		Name: "Poli Umum Duplikat",
	}); !errors.Is(err, ErrDuplicateClinicCode) {
		t.Fatalf("expected ErrDuplicateClinicCode, got %v", err)
	}

	// Dokter dengan clinic_id fiktif ditolak dengan ErrClinicNotFound.
	if _, err := svc.CreateDoctor(ctx, "puskesmas-01", CreateDoctorRequest{
		ClinicID:       uuid.NewString(),
		SIPNumber:      "SIP-001",
		FullName:       "dr. Ani",
		Specialization: "Dokter Umum",
	}); !errors.Is(err, ErrClinicNotFound) {
		t.Fatalf("expected ErrClinicNotFound for unknown clinic, got %v", err)
	}

	// Dokter dengan clinic_id valid berhasil dibuat.
	doc, err := svc.CreateDoctor(ctx, "puskesmas-01", CreateDoctorRequest{
		ClinicID:       clinic.ID.String(),
		SIPNumber:      "SIP-001",
		FullName:       "dr. Ani",
		Specialization: "Dokter Umum",
	})
	if err != nil {
		t.Fatalf("CreateDoctor unexpected error: %v", err)
	}
	if doc.ClinicID != clinic.ID {
		t.Fatalf("doctor.ClinicID = %s, want %s", doc.ClinicID, clinic.ID)
	}

	// Duplikat SIP ditolak.
	if _, err := svc.CreateDoctor(ctx, "puskesmas-01", CreateDoctorRequest{
		ClinicID:       clinic.ID.String(),
		SIPNumber:      "SIP-001",
		FullName:       "dr. Budi",
		Specialization: "Dokter Umum",
	}); !errors.Is(err, ErrDuplicateSIP) {
		t.Fatalf("expected ErrDuplicateSIP, got %v", err)
	}
}
