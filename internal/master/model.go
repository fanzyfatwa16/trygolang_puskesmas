package master

import (
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

// Tenant merepresentasikan master Puskesmas pada arsitektur multi-tenant.
type Tenant struct {
	ID        uuid.UUID `gorm:"type:uuid;default:gen_random_uuid();primaryKey"`
	Code      string    `gorm:"type:varchar(50);uniqueIndex;not null"`
	Name      string    `gorm:"type:varchar(150);not null"`
	IsActive  bool      `gorm:"not null;default:true"`
	CreatedAt time.Time
	UpdatedAt time.Time
}

// User merepresentasikan pengguna sistem per tenant Puskesmas.
type User struct {
	ID           uuid.UUID `gorm:"type:uuid;default:gen_random_uuid();primaryKey"`
	TenantID     uuid.UUID `gorm:"type:uuid;index;not null"`
	Tenant       *Tenant   `gorm:"foreignKey:TenantID"`
	Username     string    `gorm:"type:varchar(80);uniqueIndex;not null"`
	Email        string    `gorm:"type:varchar(150);uniqueIndex;not null"`
	PasswordHash string    `gorm:"type:text;not null"`
	Role         string    `gorm:"type:varchar(30);not null"`
	IsActive     bool      `gorm:"not null;default:true"`
	PhotoKey     *string   `gorm:"type:varchar(255)"` // lokasi foto di MinIO, nil jika belum ada
	CreatedAt    time.Time
	UpdatedAt    time.Time
}

// Clinic merepresentasikan tabel master poli di Puskesmas per tenant.
type Clinic struct {
	ID          uuid.UUID `gorm:"type:uuid;default:gen_random_uuid();primaryKey"`
	TenantID    uuid.UUID `gorm:"type:uuid;index;not null;uniqueIndex:uq_clinics_tenant_code,priority:1"`
	Code        string    `gorm:"type:varchar(20);not null;uniqueIndex:uq_clinics_tenant_code,priority:2"`
	Name        string    `gorm:"type:varchar(100);not null"`
	Description string    `gorm:"type:text"`
	IsActive    bool      `gorm:"not null;default:true"`
	Doctors     []Doctor  `gorm:"foreignKey:ClinicID"` // Relasi 1:N ke tabel doctors
	CreatedAt   time.Time
	UpdatedAt   time.Time
}

// Doctor merepresentasikan tabel master dokter yang terhubung ke satu poli per tenant.
type Doctor struct {
	ID             uuid.UUID `gorm:"column:id;type:uuid;default:gen_random_uuid();primaryKey"`
	TenantID       uuid.UUID `gorm:"column:tenant_id;type:uuid;index;not null;uniqueIndex:uq_doctors_tenant_sip,priority:1"`
	ClinicID       uuid.UUID `gorm:"column:clinic_id;type:uuid;index;not null"`
	Clinic         *Clinic   `gorm:"foreignKey:ClinicID"`
	SIPNumber      string    `gorm:"column:sip_number;type:varchar(50);not null;uniqueIndex:uq_doctors_tenant_sip,priority:2"`
	FullName       string    `gorm:"column:full_name;type:varchar(150);not null"`
	Specialization string    `gorm:"column:specialization;type:varchar(100);not null"`
	IsActive       bool      `gorm:"column:is_active;not null;default:true"`
	CreatedAt      time.Time `gorm:"column:created_at"`
	UpdatedAt      time.Time `gorm:"column:updated_at"`
}

// Patient merepresentasikan tabel master pasien multi-tenant dengan soft delete.
type Patient struct {
	ID         uuid.UUID      `gorm:"column:id;type:uuid;default:gen_random_uuid();primaryKey"`
	TenantID   uuid.UUID      `gorm:"column:tenant_id;type:uuid;index;not null;uniqueIndex:uq_patients_tenant_nik,priority:1;uniqueIndex:uq_patients_tenant_bpjs,priority:1"`
	NIK        string         `gorm:"column:nik;type:char(16);not null;uniqueIndex:uq_patients_tenant_nik,priority:2"`
	NoBPJS     string         `gorm:"column:no_bpjs;type:varchar(13);not null;uniqueIndex:uq_patients_tenant_bpjs,priority:2"`
	BPJSActive bool           `gorm:"column:bpjs_active;not null;default:true"`
	Gender     string         `gorm:"column:gender;type:varchar(1);not null"`
	FullName   string         `gorm:"column:full_name;type:varchar(150);index;not null"`
	BirthDate  time.Time      `gorm:"column:birth_date;type:date;not null"`
	Phone      string         `gorm:"column:phone;type:varchar(20)"`
	Address    string         `gorm:"column:address;type:text"`
	CreatedAt  time.Time      `gorm:"column:created_at"`
	UpdatedAt  time.Time      `gorm:"column:updated_at"`
	DeletedAt  gorm.DeletedAt `gorm:"column:deleted_at;index"`
}
