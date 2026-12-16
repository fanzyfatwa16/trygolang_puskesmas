package medical

import (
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
		return advance()
	})
}

func mapUnique(err error, constraint string, mapped error) error {
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.ConstraintName == constraint {
		return mapped
	}
	return err
}
