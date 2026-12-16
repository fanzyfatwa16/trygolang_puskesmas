package visit

import (
	"time"

	"github.com/google/uuid"
)

// Status kunjungan. Urutannya tidak boleh dilompati:
// REGISTERED -> TTV_DONE -> EXAMINED -> COMPLETED.
const (
	StatusRegistered = "REGISTERED" // sudah daftar di loket
	StatusTTVDone    = "TTV_DONE"   // tanda-tanda vital sudah dicatat perawat
	StatusExamined   = "EXAMINED"   // sudah didiagnosis dokter
	StatusCompleted  = "COMPLETED"  // resep sudah terbit, kunjungan selesai
)

// QueueStatusWaiting adalah status awal antrean setelah pasien mendaftar.
const QueueStatusWaiting = "WAITING"

// Visit merepresentasikan satu kunjungan pasien ke satu poli pada satu tanggal.
// Pasien, poli, dan dokter disimpan sebagai ID saja karena datanya milik modul master.
type Visit struct {
	ID        uuid.UUID `gorm:"type:uuid;default:gen_random_uuid();primaryKey"`
	TenantID  uuid.UUID `gorm:"type:uuid;not null"`
	PatientID uuid.UUID `gorm:"type:uuid;not null;uniqueIndex:uq_visits_patient_clinic_date,priority:1"`
	ClinicID  uuid.UUID `gorm:"type:uuid;not null;uniqueIndex:uq_visits_patient_clinic_date,priority:2"`
	DoctorID  uuid.UUID `gorm:"type:uuid;index;not null"`
	VisitDate time.Time `gorm:"type:date;not null;uniqueIndex:uq_visits_patient_clinic_date,priority:3"`
	Status    string    `gorm:"type:varchar(20);not null;default:REGISTERED"`
	CreatedAt time.Time
	UpdatedAt time.Time
}

// Queue merepresentasikan nomor antrean, unik per poli per tanggal.
type Queue struct {
	ID          uuid.UUID `gorm:"type:uuid;default:gen_random_uuid();primaryKey"`
	TenantID    uuid.UUID `gorm:"type:uuid;index;not null"`
	VisitID     uuid.UUID `gorm:"type:uuid;not null;uniqueIndex:uq_queues_visit"`
	ClinicID    uuid.UUID `gorm:"type:uuid;not null;uniqueIndex:uq_queues_clinic_date_number,priority:1"`
	QueueDate   time.Time `gorm:"type:date;not null;uniqueIndex:uq_queues_clinic_date_number,priority:2"`
	QueueNumber int       `gorm:"not null;uniqueIndex:uq_queues_clinic_date_number,priority:3"`
	QueueCode   string    `gorm:"type:varchar(20);not null"` // Contoh: A-001
	Status      string    `gorm:"type:varchar(20);not null;default:WAITING"`
	CreatedAt   time.Time
	UpdatedAt   time.Time
}

// VitalSign merepresentasikan tanda-tanda vital (TTV) yang dicatat perawat.
type VitalSign struct {
	ID             uuid.UUID `gorm:"type:uuid;default:gen_random_uuid();primaryKey"`
	TenantID       uuid.UUID `gorm:"type:uuid;index;not null"`
	VisitID        uuid.UUID `gorm:"type:uuid;not null;uniqueIndex:uq_vital_signs_visit"`
	ChiefComplaint string    `gorm:"type:text;not null"` // Keluhan utama
	SystolicBP     int       `gorm:"column:systolic_bp;not null"`
	DiastolicBP    int       `gorm:"column:diastolic_bp;not null"`
	TemperatureC   float64   `gorm:"column:temperature_c;type:numeric(4,1);not null"`
	WeightKg       float64   `gorm:"column:weight_kg;type:numeric(5,2);not null"`
	HeightCm       float64   `gorm:"column:height_cm;type:numeric(5,2);not null"`
	CreatedAt      time.Time
	UpdatedAt      time.Time
}

// VisitDetail menggabungkan kunjungan, antrean, dan TTV. Bukan tabel; VitalSign nil jika belum diisi.
type VisitDetail struct {
	Visit     Visit
	Queue     Queue
	VitalSign *VitalSign
}
