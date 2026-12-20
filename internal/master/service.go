package master

import (
	"GoLang/internal/contract"
	"GoLang/pkg/validator"
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

var (
	// ErrEmptyClinicCode menandakan kode poli wajib diisi.
	ErrEmptyClinicCode = errors.New("kode poli wajib diisi")
	// ErrEmptyClinicName menandakan nama poli wajib diisi.
	ErrEmptyClinicName = errors.New("nama poli wajib diisi")
	// ErrEmptySIPNumber menandakan nomor SIP dokter wajib diisi.
	ErrEmptySIPNumber = errors.New("nomor SIP dokter wajib diisi")
	// ErrEmptySpecialization menandakan spesialisasi dokter wajib diisi.
	ErrEmptySpecialization = errors.New("spesialisasi dokter wajib diisi")
)

// Batas panjang input, harus sama dengan ukuran VARCHAR di migrations/001_init_master.sql.
const (
	maxPersonNameLength     = 150
	maxPhoneLength          = 20
	maxAddressLength        = 500
	maxClinicCodeLength     = 20
	maxClinicNameLength     = 100
	maxSIPNumberLength      = 50
	maxSpecializationLength = 100
)

// Service mengelola logika bisnis modul master multi-tenant (Pasien, Poli, Dokter).
type Service struct {
	tenantRepo  TenantRepository
	patientRepo PatientRepository
	clinicRepo  ClinicRepository
	doctorRepo  DoctorRepository
	importRepo  ImportRepository // nil jika import CSV tidak dipasang
	reportRepo  ReportRepository // nil jika laporan kunjungan tidak dipasang
	importing   sync.Map         // tenant yang sedang menjalankan import
}

// NewService membuat instance Service dengan injeksi repository interface.
func NewService(
	tenantRepo TenantRepository,
	patientRepo PatientRepository,
	clinicRepo ClinicRepository,
	doctorRepo DoctorRepository,
) *Service {
	return &Service{
		tenantRepo:  tenantRepo,
		patientRepo: patientRepo,
		clinicRepo:  clinicRepo,
		doctorRepo:  doctorRepo,
	}
}

func (s *Service) resolveTenantID(ctx context.Context, rawTenant string) (uuid.UUID, error) {
	tenant, err := s.tenantRepo.FindByIDOrCode(ctx, rawTenant)
	if err != nil {
		return uuid.Nil, fmt.Errorf("gagal menyelesaikan tenant: %w", err)
	}
	return tenant.ID, nil
}

// GetCurrentTenant mengambil data Puskesmas tempat pengguna login.
func (s *Service) GetCurrentTenant(ctx context.Context, rawTenant string) (*Tenant, error) {
	tenant, err := s.tenantRepo.FindByIDOrCode(ctx, rawTenant)
	if err != nil {
		return nil, fmt.Errorf("gagal mengambil tenant: %w", err)
	}
	return tenant, nil
}

// ValidateBPJS memvalidasi NIK, nomor BPJS, dan gender serta mengembalikan nomor tersamarkan.
func (s *Service) ValidateBPJS(req ValidateBPJSRequest) (*ValidateBPJSResponse, error) {
	nik := strings.TrimSpace(req.NIK)
	noBPJS := strings.TrimSpace(req.NoBPJS)
	gender := strings.TrimSpace(req.Gender)

	if err := validator.ValidateNIK(nik); err != nil {
		return nil, fmt.Errorf("gagal validasi pasien: %w", err)
	}
	if err := validator.ValidateBPJSNumber(noBPJS); err != nil {
		return nil, fmt.Errorf("gagal validasi pasien: %w", err)
	}
	if err := validator.ValidateGender(gender); err != nil {
		return nil, fmt.Errorf("gagal validasi pasien: %w", err)
	}

	return &ValidateBPJSResponse{
		Valid:        true,
		Gender:       gender,
		NoBPJSMasked: validator.MaskBPJS(noBPJS),
	}, nil
}

// RegisterPatient memvalidasi input, memeriksa duplikasi per tenant, lalu menyimpan pasien baru.
func (s *Service) RegisterPatient(ctx context.Context, rawTenant string, req CreatePatientRequest) (*Patient, error) {
	patient, err := newPatient(req)
	if err != nil {
		return nil, err
	}
	tenantID, err := s.resolveTenantID(ctx, rawTenant)
	if err != nil {
		return nil, err
	}
	patient.TenantID = tenantID

	if existing, err := s.patientRepo.FindByNIK(ctx, tenantID, patient.NIK); err == nil && existing != nil {
		return nil, fmt.Errorf("gagal registrasi pasien: %w", ErrDuplicateNIK)
	} else if err != nil && !errors.Is(err, ErrPatientNotFound) {
		return nil, fmt.Errorf("gagal memeriksa NIK pasien: %w", err)
	}

	if existing, err := s.patientRepo.FindByBPJS(ctx, tenantID, patient.NoBPJS); err == nil && existing != nil {
		return nil, fmt.Errorf("gagal registrasi pasien: %w", ErrDuplicateBPJS)
	} else if err != nil && !errors.Is(err, ErrPatientNotFound) {
		return nil, fmt.Errorf("gagal memeriksa nomor BPJS pasien: %w", err)
	}

	if err := s.patientRepo.Create(ctx, patient); err != nil {
		return nil, fmt.Errorf("gagal menyimpan pasien: %w", err)
	}
	return patient, nil
}

// SearchPatientByNIK mencari pasien berdasarkan NIK dalam ruang lingkup tenant aktif.
func (s *Service) SearchPatientByNIK(ctx context.Context, rawTenant, nik string) (*Patient, error) {
	cleaned := strings.TrimSpace(nik)
	if err := validator.ValidateNIK(cleaned); err != nil {
		return nil, fmt.Errorf("gagal validasi pencarian: %w", err)
	}

	tenantID, err := s.resolveTenantID(ctx, rawTenant)
	if err != nil {
		return nil, err
	}

	p, err := s.patientRepo.FindByNIK(ctx, tenantID, cleaned)
	if err != nil {
		return nil, fmt.Errorf("gagal mencari pasien: %w", err)
	}
	return p, nil
}

// SearchPatientByBPJS mencari pasien berdasarkan nomor BPJS dalam ruang lingkup tenant aktif.
func (s *Service) SearchPatientByBPJS(ctx context.Context, rawTenant, noBPJS string) (*Patient, error) {
	cleaned := strings.TrimSpace(noBPJS)
	if err := validator.ValidateBPJSNumber(cleaned); err != nil {
		return nil, fmt.Errorf("gagal validasi pencarian BPJS: %w", err)
	}

	tenantID, err := s.resolveTenantID(ctx, rawTenant)
	if err != nil {
		return nil, err
	}

	p, err := s.patientRepo.FindByBPJS(ctx, tenantID, cleaned)
	if err != nil {
		return nil, fmt.Errorf("gagal mencari pasien berdasarkan BPJS: %w", err)
	}
	return p, nil
}

// GetPatientByID mengambil detail pasien berdasarkan UUID dalam ruang lingkup tenant aktif.
func (s *Service) GetPatientByID(ctx context.Context, rawTenant, idStr string) (*Patient, error) {
	patientID, err := validator.ValidateUUID(idStr)
	if err != nil {
		return nil, fmt.Errorf("gagal validasi ID pasien: %w", err)
	}

	tenantID, err := s.resolveTenantID(ctx, rawTenant)
	if err != nil {
		return nil, err
	}

	p, err := s.patientRepo.FindByID(ctx, tenantID, patientID)
	if err != nil {
		return nil, fmt.Errorf("gagal mengambil pasien: %w", err)
	}
	return p, nil
}

// UpdatePatient memvalidasi dan memperbarui data pasien pada tenant aktif.
// NIK dan nomor BPJS hanya diubah jika dikirim.
func (s *Service) UpdatePatient(ctx context.Context, rawTenant, idStr string, req UpdatePatientRequest) (*Patient, error) {
	nik := strings.TrimSpace(req.NIK)
	noBPJS := strings.TrimSpace(req.NoBPJS)
	fullName := strings.TrimSpace(req.FullName)
	gender := strings.TrimSpace(req.Gender)
	phone := strings.TrimSpace(req.Phone)

	if nik != "" {
		if err := validator.ValidateNIK(nik); err != nil {
			return nil, fmt.Errorf("gagal validasi pasien: %w", err)
		}
	}
	if noBPJS != "" {
		if err := validator.ValidateBPJSNumber(noBPJS); err != nil {
			return nil, fmt.Errorf("gagal validasi pasien: %w", err)
		}
	}
	if err := validator.ValidateFullName(fullName); err != nil {
		return nil, fmt.Errorf("gagal validasi pasien: %w", err)
	}
	if err := validator.ValidateMaxLength("full_name", fullName, maxPersonNameLength); err != nil {
		return nil, fmt.Errorf("gagal validasi pasien: %w", err)
	}
	if err := validator.ValidateMaxLength("phone", phone, maxPhoneLength); err != nil {
		return nil, fmt.Errorf("gagal validasi pasien: %w", err)
	}
	birthDate, err := validator.ValidateBirthDate(req.BirthDate)
	if err != nil {
		return nil, fmt.Errorf("gagal validasi pasien: %w", err)
	}
	if err := validator.ValidateGender(gender); err != nil {
		return nil, fmt.Errorf("gagal validasi pasien: %w", err)
	}

	patient, err := s.GetPatientByID(ctx, rawTenant, idStr)
	if err != nil {
		return nil, err
	}

	if nik != "" {
		patient.NIK = nik
	}
	if noBPJS != "" {
		patient.NoBPJS = noBPJS
	}
	if req.BPJSActive != nil {
		patient.BPJSActive = *req.BPJSActive
	}
	patient.FullName = fullName
	patient.BirthDate = birthDate
	patient.Gender = gender
	patient.Phone = phone
	patient.Address = strings.TrimSpace(req.Address)
	patient.UpdatedAt = time.Now().UTC()

	// Duplikasi NIK/BPJS dijaga oleh constraint unik dan dipetakan repository menjadi 409.
	if err := s.patientRepo.Update(ctx, patient); err != nil {
		return nil, fmt.Errorf("gagal memperbarui pasien: %w", err)
	}
	return patient, nil
}

// ListPatients mengembalikan daftar pasien terpaginasi pada tenant aktif.
func (s *Service) ListPatients(ctx context.Context, rawTenant string, page, limit int, keyword string) ([]Patient, int64, error) {
	tenantID, err := s.resolveTenantID(ctx, rawTenant)
	if err != nil {
		return nil, 0, err
	}
	return s.patientRepo.List(ctx, tenantID, page, limit, keyword)
}

// CreateClinic memvalidasi dan membuat master poli baru per tenant.
func (s *Service) CreateClinic(ctx context.Context, rawTenant string, req CreateClinicRequest) (*Clinic, error) {
	code := strings.ToUpper(strings.TrimSpace(req.Code))
	name := strings.TrimSpace(req.Name)
	description := strings.TrimSpace(req.Description)

	if code == "" {
		return nil, fmt.Errorf("gagal validasi poli: %w", ErrEmptyClinicCode)
	}
	if name == "" {
		return nil, fmt.Errorf("gagal validasi poli: %w", ErrEmptyClinicName)
	}
	if err := validator.ValidateMaxLength("code", code, maxClinicCodeLength); err != nil {
		return nil, fmt.Errorf("gagal validasi poli: %w", err)
	}
	if err := validator.ValidateMaxLength("name", name, maxClinicNameLength); err != nil {
		return nil, fmt.Errorf("gagal validasi poli: %w", err)
	}

	tenantID, err := s.resolveTenantID(ctx, rawTenant)
	if err != nil {
		return nil, err
	}

	if existing, err := s.clinicRepo.FindByCode(ctx, tenantID, code); err == nil && existing != nil {
		return nil, fmt.Errorf("gagal membuat poli: %w", ErrDuplicateClinicCode)
	} else if err != nil && !errors.Is(err, ErrClinicNotFound) {
		return nil, fmt.Errorf("gagal memeriksa kode poli: %w", err)
	}

	now := time.Now().UTC()
	clinic := &Clinic{
		ID:          uuid.New(),
		TenantID:    tenantID,
		Code:        code,
		Name:        name,
		Description: description,
		IsActive:    true,
		CreatedAt:   now,
		UpdatedAt:   now,
	}

	if err := s.clinicRepo.Create(ctx, clinic); err != nil {
		return nil, fmt.Errorf("gagal menyimpan poli: %w", err)
	}
	return clinic, nil
}

// ListClinics mengembalikan daftar poli terpaginasi pada tenant aktif.
func (s *Service) ListClinics(ctx context.Context, rawTenant string, page, limit int) ([]Clinic, int64, error) {
	tenantID, err := s.resolveTenantID(ctx, rawTenant)
	if err != nil {
		return nil, 0, err
	}
	return s.clinicRepo.List(ctx, tenantID, page, limit)
}

// CreateDoctor memvalidasi input, memeriksa keberadaan clinic_id pada tenant, dan menyimpan dokter baru.
func (s *Service) CreateDoctor(ctx context.Context, rawTenant string, req CreateDoctorRequest) (*Doctor, error) {
	clinicID, err := validator.ValidateUUID(req.ClinicID)
	if err != nil {
		return nil, fmt.Errorf("gagal validasi clinic_id: %w", err)
	}

	sip := strings.TrimSpace(req.SIPNumber)
	fullName := strings.TrimSpace(req.FullName)
	specialization := strings.TrimSpace(req.Specialization)

	if sip == "" {
		return nil, fmt.Errorf("gagal validasi dokter: %w", ErrEmptySIPNumber)
	}
	if err := validator.ValidateFullName(fullName); err != nil {
		return nil, fmt.Errorf("gagal validasi dokter: %w", err)
	}
	if specialization == "" {
		return nil, fmt.Errorf("gagal validasi dokter: %w", ErrEmptySpecialization)
	}
	if err := validator.ValidateMaxLength("sip_number", sip, maxSIPNumberLength); err != nil {
		return nil, fmt.Errorf("gagal validasi dokter: %w", err)
	}
	if err := validator.ValidateMaxLength("full_name", fullName, maxPersonNameLength); err != nil {
		return nil, fmt.Errorf("gagal validasi dokter: %w", err)
	}
	if err := validator.ValidateMaxLength("specialization", specialization, maxSpecializationLength); err != nil {
		return nil, fmt.Errorf("gagal validasi dokter: %w", err)
	}

	tenantID, err := s.resolveTenantID(ctx, rawTenant)
	if err != nil {
		return nil, err
	}

	clinic, err := s.clinicRepo.FindByID(ctx, tenantID, clinicID)
	if err != nil {
		return nil, fmt.Errorf("gagal verifikasi poli dokter: %w", err)
	}

	if existing, err := s.doctorRepo.FindBySIP(ctx, tenantID, sip); err == nil && existing != nil {
		return nil, fmt.Errorf("gagal membuat dokter: %w", ErrDuplicateSIP)
	} else if err != nil && !errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, fmt.Errorf("gagal memeriksa nomor SIP: %w", err)
	}

	now := time.Now().UTC()
	doctor := &Doctor{
		ID:             uuid.New(),
		TenantID:       tenantID,
		ClinicID:       clinicID,
		SIPNumber:      sip,
		FullName:       fullName,
		Specialization: specialization,
		IsActive:       true,
		CreatedAt:      now,
		UpdatedAt:      now,
	}

	if err := s.doctorRepo.Create(ctx, doctor); err != nil {
		return nil, fmt.Errorf("gagal menyimpan dokter: %w", err)
	}
	doctor.Clinic = clinic
	return doctor, nil
}

// ListDoctors mengembalikan daftar dokter terpaginasi pada tenant aktif.
func (s *Service) ListDoctors(ctx context.Context, rawTenant string, page, limit int) ([]Doctor, int64, error) {
	tenantID, err := s.resolveTenantID(ctx, rawTenant)
	if err != nil {
		return nil, 0, err
	}
	return s.doctorRepo.List(ctx, tenantID, page, limit)
}

// CheckRegistration menjawab semua yang perlu diketahui visit sebelum mendaftarkan kunjungan.
func (s *Service) CheckRegistration(ctx context.Context, tenantID, patientID, doctorID, clinicID uuid.UUID) (contract.RegistrationCheck, error) {
	var check contract.RegistrationCheck
	if _, err := s.resolveTenantID(ctx, tenantID.String()); err != nil {
		return check, ignoreNotFound(err)
	}
	patient, err := s.patientRepo.FindByID(ctx, tenantID, patientID)
	if err != nil {
		return check, ignoreNotFound(err)
	}
	check.PatientExists = true
	check.BPJSActive = patient.BPJSActive
	check.NoBPJSMasked = validator.MaskBPJS(patient.NoBPJS)
	check.DoctorInClinic, err = s.doctorRepo.ExistsActiveInClinic(ctx, tenantID, doctorID, clinicID)
	return check, err
}

// ignoreNotFound mengubah "data tidak ada" menjadi nil; kegagalan lain seperti database mati tetap diteruskan.
func ignoreNotFound(err error) error {
	if errors.Is(err, ErrTenantNotFound) || errors.Is(err, ErrPatientNotFound) {
		return nil
	}
	return err
}

// GetEncounterParties mengambil Puskesmas, pasien, dokter, dan poli satu kunjungan untuk pemetaan FHIR.
// Pasien yang sudah dihapus (soft delete) dianggap tidak ditemukan.
func (s *Service) GetEncounterParties(ctx context.Context, tenantID, patientID, doctorID, clinicID uuid.UUID) (contract.EncounterParties, error) {
	var parties contract.EncounterParties
	tenant, err := s.tenantRepo.FindByIDOrCode(ctx, tenantID.String())
	if err != nil {
		return parties, err
	}
	patient, err := s.patientRepo.FindByID(ctx, tenantID, patientID)
	if err != nil {
		return parties, err
	}
	doctor, err := s.doctorRepo.FindByID(ctx, tenantID, doctorID)
	if err != nil {
		return parties, err
	}
	clinic, err := s.clinicRepo.FindByID(ctx, tenantID, clinicID)
	if err != nil {
		return parties, err
	}
	parties.Organization = contract.Organization{ID: tenant.ID, Code: tenant.Code, Name: tenant.Name}
	parties.Patient = contract.PatientIdentity{
		ID: patient.ID, NIK: patient.NIK, NoBPJS: patient.NoBPJS,
		FullName: patient.FullName, Gender: patient.Gender, BirthDate: patient.BirthDate,
	}
	parties.Practitioner = contract.Practitioner{ID: doctor.ID, FullName: doctor.FullName, SIPNumber: doctor.SIPNumber}
	parties.Location = contract.Location{ID: clinic.ID, Code: clinic.Code, Name: clinic.Name}
	return parties, nil
}

// newPatient memvalidasi dan merapikan data pasien baru. Dipakai bersama oleh POST /patients dan
// import CSV, sehingga aturan keduanya selalu sama. TenantID diisi oleh pemanggil.
func newPatient(req CreatePatientRequest) (*Patient, error) {
	nik := strings.TrimSpace(req.NIK)
	fullName := strings.TrimSpace(req.FullName)
	noBPJS := strings.TrimSpace(req.NoBPJS)
	gender := strings.ToUpper(strings.TrimSpace(req.Gender))
	phone := strings.TrimSpace(req.Phone)
	address := strings.TrimSpace(req.Address)

	if err := validator.ValidateNIK(nik); err != nil {
		return nil, fmt.Errorf("gagal validasi pasien: %w", err)
	}
	if err := validator.ValidateFullName(fullName); err != nil {
		return nil, fmt.Errorf("gagal validasi pasien: %w", err)
	}
	if err := validator.ValidateMaxLength("full_name", fullName, maxPersonNameLength); err != nil {
		return nil, fmt.Errorf("gagal validasi pasien: %w", err)
	}
	if err := validator.ValidateMaxLength("phone", phone, maxPhoneLength); err != nil {
		return nil, fmt.Errorf("gagal validasi pasien: %w", err)
	}
	if err := validator.ValidateMaxLength("address", address, maxAddressLength); err != nil {
		return nil, fmt.Errorf("gagal validasi pasien: %w", err)
	}
	birthDate, err := validator.ValidateBirthDate(req.BirthDate)
	if err != nil {
		return nil, fmt.Errorf("gagal validasi pasien: %w", err)
	}
	if err := validator.ValidateBPJSNumber(noBPJS); err != nil {
		return nil, fmt.Errorf("gagal validasi pasien: %w", err)
	}
	if err := validator.ValidateGender(gender); err != nil {
		return nil, fmt.Errorf("gagal validasi pasien: %w", err)
	}

	now := time.Now().UTC()
	return &Patient{
		ID: uuid.New(), NIK: nik, NoBPJS: noBPJS, BPJSActive: true, Gender: gender, FullName: fullName,
		BirthDate: birthDate, Phone: phone, Address: address, CreatedAt: now, UpdatedAt: now,
	}, nil
}
