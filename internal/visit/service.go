package visit

import (
	"GoLang/internal/contract"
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
	repo     Repository
	master   MasterReader
	now      func() time.Time
	notifier contract.Notifier // nil berarti tidak mengirim notifikasi
}

// NewService membuat instance Service dengan injeksi repository dan kontrak data master.
func NewService(repo Repository, master MasterReader) *Service {
	return &Service{repo: repo, master: master, now: time.Now}
}

// SetNotifier memasang pengirim notifikasi. Tanpa ini, service tetap berjalan tanpa notifikasi.
func (s *Service) SetNotifier(n contract.Notifier) *Service {
	s.notifier = n
	return s
}

func (s *Service) notify(ctx context.Context, e contract.Event) {
	if s.notifier != nil {
		s.notifier.Notify(ctx, e)
	}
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

	check, err := s.master.CheckRegistration(ctx, tenantID, patientID, doctorID, clinicID)
	if err != nil {
		return nil, nil, fmt.Errorf("gagal memeriksa data master: %w", err)
	}
	switch {
	case !check.PatientExists:
		return nil, nil, ErrPatientNotFound
	case !check.DoctorInClinic:
		return nil, nil, ErrDoctorNotInClinic
	case !check.BPJSActive:
		return nil, nil, ErrBPJSInactive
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
	s.notify(ctx, contract.Event{
		TenantID: tenantID, Type: contract.EventVisitRegistered, VisitID: v.ID, QueueCode: q.QueueCode,
		Message: "Pasien baru terdaftar dengan nomor antrean " + q.QueueCode,
	})
	return v, q, nil
}

// RecordVitalSign mencatat TTV untuk kunjungan berstatus REGISTERED.
func (s *Service) RecordVitalSign(ctx context.Context, rawTenant, rawVisitID string, req CreateVitalSignRequest) (*VisitDetail, error) {
	tenantID, visitID, err := parseVisitScope(rawTenant, rawVisitID)
	if err != nil {
		return nil, err
	}
	ttv, err := newVitalSign(req)
	if err != nil {
		return nil, err
	}

	now := s.now().UTC()
	ttv.ID = uuid.New()
	ttv.TenantID = tenantID
	ttv.VisitID = visitID
	ttv.CreatedAt = now
	ttv.UpdatedAt = now

	detail, err := s.repo.RecordVitalSign(ctx, ttv)
	if err != nil {
		return nil, fmt.Errorf("gagal mencatat TTV: %w", err)
	}
	s.notify(ctx, contract.Event{
		TenantID: tenantID, Type: contract.EventTTVDone, VisitID: visitID, QueueCode: detail.Queue.QueueCode,
		Message: "TTV antrean " + detail.Queue.QueueCode + " selesai, pasien siap diperiksa dokter",
	})
	return detail, nil
}

// GetVisit mengambil detail kunjungan pada tenant aktif.
func (s *Service) GetVisit(ctx context.Context, rawTenant, rawVisitID string) (*VisitDetail, error) {
	tenantID, visitID, err := parseVisitScope(rawTenant, rawVisitID)
	if err != nil {
		return nil, err
	}
	detail, err := s.repo.FindDetail(ctx, tenantID, visitID)
	if err != nil {
		return nil, fmt.Errorf("gagal mengambil kunjungan: %w", err)
	}
	return detail, nil
}

// ListVisits mengambil daftar kunjungan pada tenant aktif.
func (s *Service) ListVisits(ctx context.Context, rawTenant string, page, limit int) ([]VisitDetail, int64, error) {
	tenantID, err := validator.ValidateUUID(rawTenant)
	if err != nil {
		return nil, 0, fmt.Errorf("gagal validasi tenant: %w", err)
	}
	list, total, err := s.repo.List(ctx, tenantID, page, limit)
	if err != nil {
		return nil, 0, fmt.Errorf("gagal mengambil daftar kunjungan: %w", err)
	}
	return list, total, nil
}

func parseVisitScope(rawTenant, rawVisitID string) (tenantID, visitID uuid.UUID, err error) {
	if tenantID, err = validator.ValidateUUID(rawTenant); err != nil {
		return uuid.Nil, uuid.Nil, fmt.Errorf("gagal validasi tenant: %w", err)
	}
	if visitID, err = validator.ValidateUUID(rawVisitID); err != nil {
		return uuid.Nil, uuid.Nil, fmt.Errorf("gagal validasi ID kunjungan: %w", err)
	}
	return tenantID, visitID, nil
}

// GetVisitState menjawab status kunjungan dan dokter yang ditugaskan untuk modul medical.
func (s *Service) GetVisitState(ctx context.Context, tenantID, visitID uuid.UUID) (contract.VisitState, error) {
	detail, err := s.repo.FindDetail(ctx, tenantID, visitID)
	if err != nil {
		return contract.VisitState{}, fmt.Errorf("gagal mengambil status kunjungan: %w", err)
	}
	return contract.VisitState{Status: detail.Visit.Status, DoctorID: detail.Visit.DoctorID}, nil
}

// previousStatus berisi satu-satunya status asal yang sah untuk perubahan dari modul medical.
// TTV_DONE tidak ada di sini karena hanya boleh diubah lewat pencatatan TTV.
var previousStatus = map[string]string{
	StatusExamined:  StatusTTVDone,
	StatusCompleted: StatusExamined,
}

// UpdateVisitStatus mengubah status kunjungan sesuai urutan alur.
func (s *Service) UpdateVisitStatus(ctx context.Context, tenantID, visitID uuid.UUID, newStatus string) error {
	from, ok := previousStatus[newStatus]
	if !ok {
		return contract.ErrInvalidTransition
	}
	return s.repo.UpdateStatus(ctx, tenantID, visitID, from, newStatus)
}

// GetVisitRecord menjawab kunjungan beserta TTV-nya untuk pemetaan FHIR di modul medical.
func (s *Service) GetVisitRecord(ctx context.Context, tenantID, visitID uuid.UUID) (contract.VisitRecord, error) {
	detail, err := s.repo.FindDetail(ctx, tenantID, visitID)
	if err != nil {
		return contract.VisitRecord{}, fmt.Errorf("gagal mengambil kunjungan: %w", err)
	}
	v := detail.Visit
	record := contract.VisitRecord{
		ID: v.ID, PatientID: v.PatientID, DoctorID: v.DoctorID, ClinicID: v.ClinicID, Status: v.Status,
		QueueCode: detail.Queue.QueueCode, RegisteredAt: v.CreatedAt, UpdatedAt: v.UpdatedAt,
	}
	if ttv := detail.VitalSign; ttv != nil {
		record.VitalSign = &contract.VitalSignRecord{
			ChiefComplaint: ttv.ChiefComplaint, SystolicBP: ttv.SystolicBP, DiastolicBP: ttv.DiastolicBP,
			TemperatureC: ttv.TemperatureC, WeightKg: ttv.WeightKg, HeightCm: ttv.HeightCm, RecordedAt: ttv.CreatedAt,
		}
	}
	return record, nil
}
