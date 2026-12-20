package medical

import (
	"time"

	"github.com/google/uuid"
)

// Status resep obat.
const (
	PrescriptionIssued    = "ISSUED"    // diterbitkan dokter
	PrescriptionDispensed = "DISPENSED" // obat sudah diserahkan
)

// Diagnosis merepresentasikan hasil pemeriksaan dokter pada satu kunjungan.
type Diagnosis struct {
	ID             uuid.UUID `gorm:"type:uuid;default:gen_random_uuid();primaryKey"`
	TenantID       uuid.UUID `gorm:"type:uuid;index;not null"`
	VisitID        uuid.UUID `gorm:"type:uuid;not null;uniqueIndex:uq_diagnoses_visit"`
	DoctorID       uuid.UUID `gorm:"type:uuid;index;not null"`
	Anamnesis      string    `gorm:"type:text;not null"`                          // Hasil tanya jawab keluhan dan riwayat
	ICD10Code      string    `gorm:"column:icd10_code;type:varchar(10);not null"` // Kode penyakit, contoh: J00
	DiagnosisNotes string    `gorm:"type:text;not null"`
	TreatmentPlan  string    `gorm:"type:text"` // Rencana tindakan
	CreatedAt      time.Time
	UpdatedAt      time.Time
}

// TableName menetapkan nama tabel secara eksplisit agar tidak bergantung pada aturan jamak GORM.
func (Diagnosis) TableName() string { return "diagnoses" }

// Prescription merepresentasikan satu resep beserta daftar obatnya.
type Prescription struct {
	ID        uuid.UUID          `gorm:"type:uuid;default:gen_random_uuid();primaryKey"`
	TenantID  uuid.UUID          `gorm:"type:uuid;index;not null"`
	VisitID   uuid.UUID          `gorm:"type:uuid;not null;uniqueIndex:uq_prescriptions_visit"`
	DoctorID  uuid.UUID          `gorm:"type:uuid;index;not null"`
	Status    string             `gorm:"type:varchar(20);not null;default:ISSUED"`
	Items     []PrescriptionItem `gorm:"foreignKey:PrescriptionID"` // Relasi 1:N ke prescription_items
	CreatedAt time.Time
	UpdatedAt time.Time
}

// PrescriptionItem merepresentasikan satu obat di dalam resep.
type PrescriptionItem struct {
	ID             uuid.UUID `gorm:"type:uuid;default:gen_random_uuid();primaryKey"`
	TenantID       uuid.UUID `gorm:"type:uuid;index;not null"`
	PrescriptionID uuid.UUID `gorm:"type:uuid;index;not null"`
	MedicineName   string    `gorm:"type:varchar(150);not null"`
	Dosage         string    `gorm:"type:varchar(100);not null"` // Contoh: 500 mg
	Frequency      string    `gorm:"type:varchar(100);not null"` // Contoh: 3x sehari
	Quantity       int       `gorm:"not null"`
	CreatedAt      time.Time
	UpdatedAt      time.Time
}
