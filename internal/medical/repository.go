package medical

import (
	"GoLang/internal/audit"
	"GoLang/internal/contract"
	"context"
	"errors"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgconn"
	"gorm.io/gorm"
)

var (
	// ErrVitalSignRequired menandakan perawat belum mencatat TTV.
	ErrVitalSignRequired = errors.New("pemeriksaan TTV belum dilakukan")
	// ErrDiagnosisRequired menandakan dokter belum mengisi diagnosis.
	ErrDiagnosisRequired = errors.New("diagnosis belum diisi")
	// ErrDiagnosisExists menandakan kunjungan sudah memiliki diagnosis.
	ErrDiagnosisExists = errors.New("diagnosis untuk kunjungan ini sudah diisi")
	// ErrPrescriptionExists menandakan kunjungan sudah memiliki resep.
	ErrPrescriptionExists = errors.New("resep untuk kunjungan ini sudah diterbitkan")
	// ErrPrescriptionNotFound menandakan kunjungan belum punya resep pada tenant aktif.
	ErrPrescriptionNotFound = errors.New("resep tidak ditemukan")
	// ErrForbiddenDoctor menandakan dokter bukan pemeriksa kunjungan tersebut.
	ErrForbiddenDoctor = errors.New("dokter bukan pemeriksa kunjungan ini")
)

// VisitStateReader adalah kontrak modul visit yang dibutuhkan medical. Implementasinya bisa berupa
// service di program yang sama atau client HTTP ke visit-svc.
type VisitStateReader interface {
	GetVisitState(ctx context.Context, tenantID, visitID uuid.UUID) (contract.VisitState, error)
	UpdateVisitStatus(ctx context.Context, tenantID, visitID uuid.UUID, newStatus string) error
}

// Repository mendefinisikan kontrak penyimpanan diagnosis dan resep. Fungsi advance dijalankan
// sebelum transaksi di-commit: jika status kunjungan gagal diubah, data medis ikut dibatalkan.
type Repository interface {
	CreateDiagnosis(ctx context.Context, d *Diagnosis, advance func() error) error
	CreatePrescription(ctx context.Context, p *Prescription, advance func() error) error
	FindPrescription(ctx context.Context, tenantID, visitID uuid.UUID) (*Prescription, error)
}

// GormRepository adalah implementasi GORM PostgreSQL untuk Repository.
type GormRepository struct {
	db *gorm.DB
}

// NewGormRepository membuat instance GormRepository.
func NewGormRepository(db *gorm.DB) *GormRepository {
	return &GormRepository{db: db}
}

// CreateDiagnosis menyimpan diagnosis lalu memajukan status kunjungan.
func (r *GormRepository) CreateDiagnosis(ctx context.Context, d *Diagnosis, advance func() error) error {
	return r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := tx.Create(d).Error; err != nil {
			return mapUnique(err, "uq_diagnoses_visit", ErrDiagnosisExists)
		}
		// Dicatat sebelum advance: jika audit gagal, status kunjungan di visit-svc belum berubah.
		if err := audit.Record(ctx, tx, audit.Entry{
			TenantID: d.TenantID, Action: audit.ActionCreateDiagnosis, EntityType: "diagnosis", EntityID: d.ID,
			Detail: map[string]any{"visit_id": d.VisitID, "doctor_id": d.DoctorID},
		}); err != nil {
			return err
		}
		return advance()
	})
}

// CreatePrescription menyimpan resep beserta seluruh obatnya lalu memajukan status kunjungan.
func (r *GormRepository) CreatePrescription(ctx context.Context, p *Prescription, advance func() error) error {
	return r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var diagnoses int64
		if err := tx.Model(&Diagnosis{}).
			Where("tenant_id = ? AND visit_id = ?", p.TenantID, p.VisitID).
			Count(&diagnoses).Error; err != nil {
			return err
		}
		if diagnoses == 0 {
			return ErrDiagnosisRequired
		}
		if err := tx.Create(p).Error; err != nil {
			return mapUnique(err, "uq_prescriptions_visit", ErrPrescriptionExists)
		}
		if err := audit.Record(ctx, tx, audit.Entry{
			TenantID: p.TenantID, Action: audit.ActionCreatePrescription, EntityType: "prescription", EntityID: p.ID,
			Detail: map[string]any{"visit_id": p.VisitID, "doctor_id": p.DoctorID, "item_count": len(p.Items)},
		}); err != nil {
			return err
		}
		return advance()
	})
}

// FindPrescription mengambil resep satu kunjungan beserta obatnya dalam ruang lingkup tenantID.
func (r *GormRepository) FindPrescription(ctx context.Context, tenantID, visitID uuid.UUID) (*Prescription, error) {
	var p Prescription
	err := r.db.WithContext(ctx).
		Preload("Items", "tenant_id = ?", tenantID).
		Where("tenant_id = ? AND visit_id = ?", tenantID, visitID).
		First(&p).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, ErrPrescriptionNotFound
	}
	if err != nil {
		return nil, err
	}
	return &p, nil
}

func mapUnique(err error, constraint string, mapped error) error {
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.ConstraintName == constraint {
		return mapped
	}
	return err
}

// ErrDiagnosisNotFound menandakan kunjungan belum punya diagnosis pada tenant aktif.
var ErrDiagnosisNotFound = errors.New("diagnosis tidak ditemukan")

// FindDiagnosis mengambil diagnosis satu kunjungan dalam ruang lingkup tenantID.
func (r *GormRepository) FindDiagnosis(ctx context.Context, tenantID, visitID uuid.UUID) (*Diagnosis, error) {
	var d Diagnosis
	err := r.db.WithContext(ctx).Where("tenant_id = ? AND visit_id = ?", tenantID, visitID).First(&d).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, ErrDiagnosisNotFound
	}
	if err != nil {
		return nil, err
	}
	return &d, nil
}
