package medical

import (
	"GoLang/internal/contract"
	"GoLang/pkg/validator"
	"context"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"time"

	"github.com/google/uuid"
)

const (
	// maxQuantity membatasi jumlah satu obat agar salah ketik tertangkap.
	maxQuantity = 10000
	// operationTimeout mencegah transaksi menggantung saat menunggu visit-svc.
	operationTimeout = 10 * time.Second
)

var (
	// ErrEmptyField menandakan isian wajib hanya berisi spasi.
	ErrEmptyField = errors.New("isian wajib tidak boleh kosong")
	// ErrInvalidICD10 menandakan format kode penyakit salah.
	ErrInvalidICD10 = errors.New("format icd10_code tidak valid, contoh: J00 atau A09.9")
	// ErrInvalidItems menandakan resep tanpa obat atau jumlah obat tidak wajar.
	ErrInvalidItems = fmt.Errorf("resep wajib memiliki minimal 1 obat dengan quantity 1 sampai %d", maxQuantity)
)

var icd10Regex = regexp.MustCompile(`^[A-Z][0-9][0-9A-Z](\.[0-9A-Z]{1,4})?$`)

// Service mengelola aturan bisnis pemeriksaan dokter.
type Service struct {
	repo     Repository
	visits   VisitStateReader
	notifier contract.Notifier // nil berarti tidak mengirim notifikasi
}

// NewService membuat instance Service dengan injeksi repository dan kontrak kunjungan.
func NewService(repo Repository, visits VisitStateReader) *Service {
	return &Service{repo: repo, visits: visits}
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

// CreateDiagnosis mencatat diagnosis dan mengubah status kunjungan menjadi EXAMINED.
func (s *Service) CreateDiagnosis(ctx context.Context, rawTenant, rawVisitID string, req CreateDiagnosisRequest) (*Diagnosis, error) {
	scope, err := parseScope(rawTenant, rawVisitID, req.DoctorID)
	if err != nil {
		return nil, err
	}
	anamnesis, notes := strings.TrimSpace(req.Anamnesis), strings.TrimSpace(req.DiagnosisNotes)
	if anamnesis == "" || notes == "" {
		return nil, fmt.Errorf("%w: anamnesis dan diagnosis_notes", ErrEmptyField)
	}
	icd10 := strings.ToUpper(strings.TrimSpace(req.ICD10Code))
	if !icd10Regex.MatchString(icd10) {
		return nil, ErrInvalidICD10
	}

	ctx, cancel := context.WithTimeout(ctx, operationTimeout)
	defer cancel()
	status, err := s.checkDoctor(ctx, scope)
	if err != nil {
		return nil, err
	}
	// EXAMINED tetap diteruskan: constraint unik menolak diagnosis kedua, sekaligus memberi jalan
	// mengulang jika status sempat berubah tetapi penyimpanan diagnosisnya gagal.
	switch status {
	case contract.StatusTTVDone, contract.StatusExamined:
	case contract.StatusRegistered:
		return nil, ErrVitalSignRequired
	default:
		return nil, ErrDiagnosisExists
	}

	now := time.Now().UTC()
	d := &Diagnosis{
		ID:             uuid.New(),
		TenantID:       scope.tenantID,
		VisitID:        scope.visitID,
		DoctorID:       scope.doctorID,
		Anamnesis:      anamnesis,
		ICD10Code:      icd10,
		DiagnosisNotes: notes,
		TreatmentPlan:  strings.TrimSpace(req.TreatmentPlan),
		CreatedAt:      now,
		UpdatedAt:      now,
	}
	if err := s.repo.CreateDiagnosis(ctx, d, func() error {
		return s.visits.UpdateVisitStatus(ctx, scope.tenantID, scope.visitID, contract.StatusExamined)
	}); err != nil {
		return nil, fmt.Errorf("gagal menyimpan diagnosis: %w", err)
	}
	s.notify(ctx, contract.Event{
		TenantID: scope.tenantID, Type: contract.EventVisitExamined, VisitID: scope.visitID,
		Message: "Pemeriksaan dokter selesai, menunggu resep",
	})
	return d, nil
}

// CreatePrescription menerbitkan resep dan mengubah status kunjungan menjadi COMPLETED.
func (s *Service) CreatePrescription(ctx context.Context, rawTenant, rawVisitID string, req CreatePrescriptionRequest) (*Prescription, error) {
	scope, err := parseScope(rawTenant, rawVisitID, req.DoctorID)
	if err != nil {
		return nil, err
	}
	if len(req.Items) == 0 {
		return nil, ErrInvalidItems
	}

	now := time.Now().UTC()
	p := &Prescription{
		ID:        uuid.New(),
		TenantID:  scope.tenantID,
		VisitID:   scope.visitID,
		DoctorID:  scope.doctorID,
		Status:    PrescriptionIssued,
		CreatedAt: now,
		UpdatedAt: now,
	}
	for _, item := range req.Items {
		name, dosage, frequency := strings.TrimSpace(item.MedicineName), strings.TrimSpace(item.Dosage), strings.TrimSpace(item.Frequency)
		if name == "" || dosage == "" || frequency == "" {
			return nil, fmt.Errorf("%w: medicine_name, dosage, dan frequency", ErrEmptyField)
		}
		if item.Quantity < 1 || item.Quantity > maxQuantity {
			return nil, ErrInvalidItems
		}
		p.Items = append(p.Items, PrescriptionItem{
			ID:             uuid.New(),
			TenantID:       scope.tenantID,
			PrescriptionID: p.ID,
			MedicineName:   name,
			Dosage:         dosage,
			Frequency:      frequency,
			Quantity:       item.Quantity,
			CreatedAt:      now,
			UpdatedAt:      now,
		})
	}

	ctx, cancel := context.WithTimeout(ctx, operationTimeout)
	defer cancel()
	status, err := s.checkDoctor(ctx, scope)
	if err != nil {
		return nil, err
	}
	// COMPLETED tetap diteruskan dengan alasan yang sama seperti pada CreateDiagnosis.
	switch status {
	case contract.StatusExamined, contract.StatusCompleted:
	case contract.StatusRegistered:
		return nil, ErrVitalSignRequired
	default:
		return nil, ErrDiagnosisRequired
	}

	if err := s.repo.CreatePrescription(ctx, p, func() error {
		return s.visits.UpdateVisitStatus(ctx, scope.tenantID, scope.visitID, contract.StatusCompleted)
	}); err != nil {
		return nil, fmt.Errorf("gagal menyimpan resep: %w", err)
	}
	s.notify(ctx, contract.Event{
		TenantID: scope.tenantID, Type: contract.EventMedicalRecordFinalized, VisitID: scope.visitID,
		Message: "Resep terbit, pasien dapat menuju apotek",
	})
	return p, nil
}

// GetPrescription mengambil resep satu kunjungan pada tenant aktif.
func (s *Service) GetPrescription(ctx context.Context, rawTenant, rawVisitID string) (*Prescription, error) {
	tenantID, err := validator.ValidateUUID(rawTenant)
	if err != nil {
		return nil, fmt.Errorf("gagal validasi tenant: %w", err)
	}
	visitID, err := validator.ValidateUUID(rawVisitID)
	if err != nil {
		return nil, fmt.Errorf("gagal validasi ID kunjungan: %w", err)
	}
	p, err := s.repo.FindPrescription(ctx, tenantID, visitID)
	if err != nil {
		return nil, fmt.Errorf("gagal mengambil resep: %w", err)
	}
	return p, nil
}

// checkDoctor memastikan dokter adalah pemeriksa kunjungan, lalu mengembalikan status kunjungan.
func (s *Service) checkDoctor(ctx context.Context, sc scope) (string, error) {
	state, err := s.visits.GetVisitState(ctx, sc.tenantID, sc.visitID)
	if err != nil {
		return "", fmt.Errorf("gagal memeriksa kunjungan: %w", err)
	}
	if state.DoctorID != sc.doctorID {
		return "", ErrForbiddenDoctor
	}
	return state.Status, nil
}

type scope struct{ tenantID, visitID, doctorID uuid.UUID }

func parseScope(rawTenant, rawVisitID, rawDoctorID string) (sc scope, err error) {
	if sc.tenantID, err = validator.ValidateUUID(rawTenant); err != nil {
		return sc, fmt.Errorf("gagal validasi tenant: %w", err)
	}
	if sc.visitID, err = validator.ValidateUUID(rawVisitID); err != nil {
		return sc, fmt.Errorf("gagal validasi ID kunjungan: %w", err)
	}
	if sc.doctorID, err = validator.ValidateUUID(rawDoctorID); err != nil {
		return sc, fmt.Errorf("gagal validasi doctor_id: %w", err)
	}
	return sc, nil
}
