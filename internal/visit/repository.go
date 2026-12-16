package visit

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgconn"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

var (
	// ErrDuplicateVisit menandakan pasien sudah terdaftar di poli yang sama pada hari yang sama.
	ErrDuplicateVisit = errors.New("pasien sudah terdaftar di poli ini hari ini")
	// ErrPatientNotFound menandakan pasien tidak ada pada tenant aktif.
	ErrPatientNotFound = errors.New("pasien tidak ditemukan")
	// ErrDoctorNotInClinic menandakan dokter tidak aktif atau bukan dokter poli yang dipilih.
	ErrDoctorNotInClinic = errors.New("dokter tidak terdaftar pada poli yang dipilih")
)

// MasterReader adalah kontrak data master yang dibutuhkan modul visit. Interface ini ditulis di
// sisi pemakai agar visit tidak meng-import master (mencegah circular import).
type MasterReader interface {
	PatientExists(ctx context.Context, tenantID, patientID uuid.UUID) (bool, error)
	DoctorBelongsToClinic(ctx context.Context, tenantID, doctorID, clinicID uuid.UUID) (bool, error)
}

// Repository mendefinisikan kontrak penyimpanan kunjungan dan antrean.
type Repository interface {
	RegisterVisitWithQueue(ctx context.Context, v *Visit) (*Queue, error)
}

// GormRepository adalah implementasi GORM PostgreSQL untuk Repository.
type GormRepository struct {
	db *gorm.DB
}

// NewGormRepository membuat instance GormRepository.
func NewGormRepository(db *gorm.DB) *GormRepository {
	return &GormRepository{db: db}
}

// RegisterVisitWithQueue menyimpan kunjungan dan nomor antrean dalam satu transaksi:
// berhasil semua, atau batal semua.
func (r *GormRepository) RegisterVisitWithQueue(ctx context.Context, v *Visit) (*Queue, error) {
	var created *Queue

	err := r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		// 1. Pendaftaran untuk poli dan tanggal yang sama diproses bergantian. FOR UPDATE saja
		// tidak cukup: antrean pertama hari itu belum punya baris untuk dikunci, dan transaksi
		// yang menunggu tetap memperoleh baris lama. Kunci ini lepas otomatis saat transaksi selesai.
		lockKey := fmt.Sprintf("queue:%s:%s", v.ClinicID, v.VisitDate.Format("2006-01-02"))
		if err := tx.Exec("SELECT pg_advisory_xact_lock(hashtextextended(?, 0))", lockKey).Error; err != nil {
			return err
		}

		// 2. Ambil nomor antrean terakhir sekaligus mengunci barisnya.
		var last Queue
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).
			Where("tenant_id = ? AND clinic_id = ? AND queue_date = ?", v.TenantID, v.ClinicID, v.VisitDate).
			Order("queue_number DESC").
			Limit(1).
			Find(&last).Error; err != nil {
			return err
		}
		next := last.QueueNumber + 1

		// 3. Simpan kunjungan, lalu nomor antreannya.
		if err := tx.Create(v).Error; err != nil {
			return err
		}
		now := time.Now().UTC()
		q := &Queue{
			ID:          uuid.New(),
			TenantID:    v.TenantID,
			VisitID:     v.ID,
			ClinicID:    v.ClinicID,
			QueueDate:   v.VisitDate,
			QueueNumber: next,
			QueueCode:   fmt.Sprintf("A-%03d", next),
			Status:      QueueStatusWaiting,
			CreatedAt:   now,
			UpdatedAt:   now,
		}
		if err := tx.Create(q).Error; err != nil {
			return err
		}
		created = q
		return nil
	})
	if err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.ConstraintName == "uq_visits_patient_clinic_date" {
			return nil, ErrDuplicateVisit
		}
		return nil, err
	}
	return created, nil
}
