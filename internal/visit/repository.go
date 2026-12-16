package visit

import (
	"GoLang/internal/contract"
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
	// ErrVisitNotFound menandakan kunjungan tidak ada pada tenant aktif.
	ErrVisitNotFound = contract.ErrVisitNotFound
	// ErrBPJSInactive menandakan kepesertaan BPJS pasien tidak aktif.
	ErrBPJSInactive = errors.New("status BPJS pasien tidak aktif")
	// ErrVitalSignNotAllowed menandakan TTV sudah pernah diisi (status bukan REGISTERED).
	ErrVitalSignNotAllowed = errors.New("TTV hanya bisa diisi satu kali, saat status kunjungan REGISTERED")
)

// MasterReader adalah kontrak data master yang dibutuhkan modul visit. Interface ini ditulis di
// sisi pemakai agar visit tidak meng-import master (mencegah circular import).
type MasterReader interface {
	CheckRegistration(ctx context.Context, tenantID, patientID, doctorID, clinicID uuid.UUID) (contract.RegistrationCheck, error)
}

// Repository mendefinisikan kontrak penyimpanan kunjungan dan antrean.
type Repository interface {
	RegisterVisitWithQueue(ctx context.Context, v *Visit) (*Queue, error)
	RecordVitalSign(ctx context.Context, ttv *VitalSign) (*VisitDetail, error)
	FindDetail(ctx context.Context, tenantID, visitID uuid.UUID) (*VisitDetail, error)
	UpdateStatus(ctx context.Context, tenantID, visitID uuid.UUID, from, to string) error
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

// RecordVitalSign menyimpan TTV dan mengubah status kunjungan menjadi TTV_DONE dalam satu transaksi.
func (r *GormRepository) RecordVitalSign(ctx context.Context, ttv *VitalSign) (*VisitDetail, error) {
	var detail *VisitDetail

	err := r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		// Kunci kunjungan agar dua perawat tidak mengubah status yang sama bersamaan (lost update).
		var v Visit
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).
			Where("tenant_id = ? AND id = ?", ttv.TenantID, ttv.VisitID).
			First(&v).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return ErrVisitNotFound
			}
			return err
		}
		if v.Status != StatusRegistered {
			return ErrVitalSignNotAllowed
		}

		if err := tx.Create(ttv).Error; err != nil {
			return err
		}
		if err := tx.Model(&v).Updates(Visit{Status: StatusTTVDone, UpdatedAt: ttv.CreatedAt}).Error; err != nil {
			return err
		}

		var err error
		detail, err = findDetail(tx, ttv.TenantID, ttv.VisitID)
		return err
	})
	if err != nil {
		return nil, err
	}
	return detail, nil
}

// FindDetail mengambil kunjungan beserta antrean dan TTV dalam ruang lingkup tenantID.
func (r *GormRepository) FindDetail(ctx context.Context, tenantID, visitID uuid.UUID) (*VisitDetail, error) {
	return findDetail(r.db.WithContext(ctx), tenantID, visitID)
}

func findDetail(db *gorm.DB, tenantID, visitID uuid.UUID) (*VisitDetail, error) {
	var d VisitDetail
	if err := db.Where("tenant_id = ? AND id = ?", tenantID, visitID).First(&d.Visit).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, ErrVisitNotFound
		}
		return nil, err
	}
	if err := db.Where("tenant_id = ? AND visit_id = ?", tenantID, visitID).First(&d.Queue).Error; err != nil {
		return nil, err
	}

	var ttv VitalSign
	result := db.Where("tenant_id = ? AND visit_id = ?", tenantID, visitID).Limit(1).Find(&ttv)
	if result.Error != nil {
		return nil, result.Error
	}
	if result.RowsAffected > 0 {
		d.VitalSign = &ttv
	}
	return &d, nil
}

// UpdateStatus mengubah status hanya jika status saat ini masih from. Memanggil ulang dengan
// status yang sama dianggap berhasil, sehingga aman diulang setelah koneksi antar-service terputus.
// Memakai UPDATE langsung, bukan FOR UPDATE, agar tidak saling menunggu dengan foreign key diagnosis.
func (r *GormRepository) UpdateStatus(ctx context.Context, tenantID, visitID uuid.UUID, from, to string) error {
	result := r.db.WithContext(ctx).Model(&Visit{}).
		Where("tenant_id = ? AND id = ? AND status = ?", tenantID, visitID, from).
		Updates(Visit{Status: to, UpdatedAt: time.Now().UTC()})
	if result.Error != nil || result.RowsAffected > 0 {
		return result.Error
	}

	var current Visit
	if err := r.db.WithContext(ctx).Where("tenant_id = ? AND id = ?", tenantID, visitID).First(&current).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return ErrVisitNotFound
		}
		return err
	}
	if current.Status != to {
		return contract.ErrInvalidTransition
	}
	return nil
}
