package visit

import (
	"GoLang/pkg/validator"
	"context"
	"fmt"
	"time"

	"github.com/google/uuid"
)

// wib dipakai untuk menentukan "hari ini" tanpa bergantung pada zona waktu server.
var wib = time.FixedZone("WIB", 7*60*60)

// Service mengelola aturan bisnis kunjungan pasien.
type Service struct {
	repo   Repository
	master MasterReader
	now    func() time.Time
}

// NewService membuat instance Service dengan injeksi repository dan kontrak data master.
func NewService(repo Repository, master MasterReader) *Service {
	return &Service{repo: repo, master: master, now: time.Now}
}

// RegisterVisit mendaftarkan kunjungan hari ini dan menerbitkan nomor antrean.
func (s *Service) RegisterVisit(ctx context.Context, rawTenant string, req CreateVisitRequest) (*Visit, *Queue, error) {
	tenantID, err := validator.ValidateUUID(rawTenant)
	if err != nil {
		return nil, nil, fmt.Errorf("gagal validasi tenant: %w", err)
	}
	patientID, err := validator.ValidateUUID(req.PatientID)
	if err != nil {
		return nil, nil, fmt.Errorf("gagal validasi patient_id: %w", err)
	}
	clinicID, err := validator.ValidateUUID(req.ClinicID)
	if err != nil {
		return nil, nil, fmt.Errorf("gagal validasi clinic_id: %w", err)
	}
	doctorID, err := validator.ValidateUUID(req.DoctorID)
	if err != nil {
		return nil, nil, fmt.Errorf("gagal validasi doctor_id: %w", err)
	}

	exists, err := s.master.PatientExists(ctx, tenantID, patientID)
	if err != nil {
		return nil, nil, fmt.Errorf("gagal memeriksa pasien: %w", err)
	}
	if !exists {
		return nil, nil, ErrPatientNotFound
	}

	belongs, err := s.master.DoctorBelongsToClinic(ctx, tenantID, doctorID, clinicID)
	if err != nil {
		return nil, nil, fmt.Errorf("gagal memeriksa dokter: %w", err)
	}
	if !belongs {
		return nil, nil, ErrDoctorNotInClinic
	}

	now := s.now()
	year, month, day := now.In(wib).Date()
	v := &Visit{
		ID:        uuid.New(),
		TenantID:  tenantID,
		PatientID: patientID,
		ClinicID:  clinicID,
		DoctorID:  doctorID,
		VisitDate: time.Date(year, month, day, 0, 0, 0, 0, time.UTC),
		Status:    StatusRegistered,
		CreatedAt: now.UTC(),
		UpdatedAt: now.UTC(),
	}
	q, err := s.repo.RegisterVisitWithQueue(ctx, v)
	if err != nil {
		return nil, nil, fmt.Errorf("gagal mendaftarkan kunjungan: %w", err)
	}
	return v, q, nil
}
