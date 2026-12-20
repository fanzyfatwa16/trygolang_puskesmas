package satusehat

import (
	"GoLang/internal/audit"
	"context"
	"errors"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

// Status pengiriman.
const (
	StatusPending = "PENDING"
	StatusSent    = "SENT"
)

// staleAfter: kiriman yang PENDING lebih lama dari ini dianggap macet (misalnya service mati
// di tengah pengiriman) dan boleh dicoba lagi.
const staleAfter = 5 * time.Minute

// Submission merepresentasikan satu baris satusehat_submissions.
type Submission struct {
	ID            uuid.UUID `gorm:"type:uuid;primaryKey"`
	TenantID      uuid.UUID `gorm:"type:uuid;not null"`
	VisitID       uuid.UUID `gorm:"type:uuid;not null"`
	Status        string    `gorm:"type:varchar(20);not null"`
	PatientIHS    *string   `gorm:"column:patient_ihs;type:varchar(20)"`
	EncounterID   *string   `gorm:"type:varchar(64)"`
	ResourceCount *int
	CreatedAt     time.Time
	UpdatedAt     time.Time
}

// TableName menetapkan nama tabel secara eksplisit.
func (Submission) TableName() string { return "satusehat_submissions" }

// Repository menyimpan status pengiriman ke SATUSEHAT.
type Repository interface {
	// Reserve menandai kunjungan sedang dikirim. Gagal dengan ErrAlreadySent atau ErrInProgress
	// jika kunjungan yang sama sudah atau sedang dikirim.
	Reserve(ctx context.Context, tenantID, visitID uuid.UUID) (*Submission, error)
	// Release menghapus tanda PENDING setelah pengiriman gagal, agar bisa dicoba lagi.
	Release(ctx context.Context, id uuid.UUID) error
	// MarkSent menyimpan hasil pengiriman sekaligus mencatat audit dalam satu transaksi.
	MarkSent(ctx context.Context, s *Submission) error
}

// GormRepository adalah implementasi GORM PostgreSQL untuk Repository.
type GormRepository struct{ db *gorm.DB }

// NewGormRepository membuat instance GormRepository.
func NewGormRepository(db *gorm.DB) *GormRepository { return &GormRepository{db: db} }

// Reserve memakai satu perintah INSERT ... ON CONFLICT, sehingga dua klik bersamaan tidak bisa
// sama-sama lolos: hanya satu yang mendapat baris PENDING.
func (r *GormRepository) Reserve(ctx context.Context, tenantID, visitID uuid.UUID) (*Submission, error) {
	var s Submission
	res := r.db.WithContext(ctx).Raw(`
		INSERT INTO satusehat_submissions (id, tenant_id, visit_id, status)
		VALUES (?, ?, ?, 'PENDING')
		ON CONFLICT (tenant_id, visit_id) DO UPDATE SET updated_at = NOW()
		WHERE satusehat_submissions.status = 'PENDING'
		  AND satusehat_submissions.updated_at < NOW() - make_interval(secs => ?)
		RETURNING *`, uuid.New(), tenantID, visitID, staleAfter.Seconds()).Scan(&s)
	if res.Error != nil {
		return nil, res.Error
	}
	if res.RowsAffected == 1 {
		return &s, nil
	}

	var existing Submission
	err := r.db.WithContext(ctx).Where("tenant_id = ? AND visit_id = ?", tenantID, visitID).First(&existing).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		// Baris lama baru saja dihapus oleh pengiriman yang gagal: minta pengguna mencoba lagi.
		return nil, ErrInProgress
	}
	if err != nil {
		return nil, err
	}
	if existing.Status == StatusSent {
		return &existing, ErrAlreadySent
	}
	return nil, ErrInProgress
}

// Release menghapus baris PENDING milik pengiriman yang gagal.
func (r *GormRepository) Release(ctx context.Context, id uuid.UUID) error {
	return r.db.WithContext(ctx).Where("id = ? AND status = ?", id, StatusPending).Delete(&Submission{}).Error
}

// MarkSent menyimpan ID Encounter dari SATUSEHAT dan mencatat audit SEND_SATUSEHAT.
func (r *GormRepository) MarkSent(ctx context.Context, s *Submission) error {
	return r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		res := tx.Model(&Submission{}).Where("id = ? AND status = ?", s.ID, StatusPending).Updates(map[string]any{
			"status": StatusSent, "patient_ihs": s.PatientIHS, "encounter_id": s.EncounterID,
			"resource_count": s.ResourceCount, "updated_at": s.UpdatedAt,
		})
		if res.Error != nil {
			return res.Error
		}
		if res.RowsAffected != 1 {
			return errors.New("baris pengiriman SATUSEHAT tidak ditemukan")
		}
		return audit.Record(ctx, tx, audit.Entry{
			TenantID: s.TenantID, Action: audit.ActionSendSatusehat, EntityType: "visit", EntityID: s.VisitID,
			Detail: map[string]any{"encounter_id": s.EncounterID, "resource_count": s.ResourceCount},
		})
	})
}
