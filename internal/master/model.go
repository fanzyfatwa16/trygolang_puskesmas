package master

import (
	"GoLang/pkg/validator"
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
	ID        uuid.UUID      `gorm:"column:id;type:uuid;default:gen_random_uuid();primaryKey"`
	TenantID  uuid.UUID      `gorm:"column:tenant_id;type:uuid;index;not null;uniqueIndex:uq_patients_tenant_nik,priority:1;uniqueIndex:uq_patients_tenant_bpjs,priority:1"`
	NIK       string         `gorm:"column:nik;type:char(16);not null;uniqueIndex:uq_patients_tenant_nik,priority:2"`
	NoBPJS    string         `gorm:"column:no_bpjs;type:varchar(13);not null;uniqueIndex:uq_patients_tenant_bpjs,priority:2"`
	Gender    string         `gorm:"column:gender;type:varchar(1);not null"`
	FullName  string         `gorm:"column:full_name;type:varchar(150);index;not null"`
	BirthDate time.Time      `gorm:"column:birth_date;type:date;not null"`
	Phone     string         `gorm:"column:phone;type:varchar(20)"`
	Address   string         `gorm:"column:address;type:text"`
	CreatedAt time.Time      `gorm:"column:created_at"`
	UpdatedAt time.Time      `gorm:"column:updated_at"`
	DeletedAt gorm.DeletedAt `gorm:"column:deleted_at;index"`
}

// CreatePatientRequest membatasi field input pasien dari client (mitigasi API3:2023 BOPLA).
type CreatePatientRequest struct {
	NIK       string `json:"nik" binding:"required"`
	FullName  string `json:"full_name" binding:"required,min=3,max=150"`
	BirthDate string `json:"birth_date" binding:"required"` // Format YYYY-MM-DD
	Gender    string `json:"gender" binding:"required,oneof=L P"`
	NoBPJS    string `json:"no_bpjs" binding:"required"`
	Phone     string `json:"phone" binding:"omitempty,max=20"`
	Address   string `json:"address" binding:"omitempty,max=500"`
}

// UpdatePatientRequest adalah DTO perubahan data pasien. NIK dan NoBPJS opsional: response
// hanya berisi versi tersamarkan, sehingga client cukup mengirimnya jika memang berubah.
type UpdatePatientRequest struct {
	NIK       string `json:"nik,omitempty"`
	NoBPJS    string `json:"no_bpjs,omitempty"`
	FullName  string `json:"full_name" binding:"required,min=3,max=150"`
	BirthDate string `json:"birth_date" binding:"required"` // Format YYYY-MM-DD
	Gender    string `json:"gender" binding:"required,oneof=L P"`
	Phone     string `json:"phone" binding:"omitempty,max=20"`
	Address   string `json:"address" binding:"omitempty,max=500"`
}

// SearchPatientRequest adalah DTO pencarian pasien berdasarkan NIK melalui JSON body.
type SearchPatientRequest struct {
	NIK string `json:"nik" binding:"required"`
}

// SearchBPJSRequest adalah DTO pencarian pasien berdasarkan No BPJS melalui JSON body.
type SearchBPJSRequest struct {
	NoBPJS string `json:"no_bpjs" binding:"required"`
}

// ValidateBPJSRequest adalah DTO validasi gabungan NIK, No BPJS, dan Gender.
type ValidateBPJSRequest struct {
	NIK    string `json:"nik" binding:"required"`
	NoBPJS string `json:"no_bpjs" binding:"required"`
	Gender string `json:"gender" binding:"required,oneof=L P"`
}

// ValidateBPJSResponse adalah DTO output validasi BPJS dengan nomor tersamarkan.
type ValidateBPJSResponse struct {
	Valid        bool   `json:"valid"`
	Gender       string `json:"gender"`
	NoBPJSMasked string `json:"no_bpjs_masked"`
}

// PatientResponse adalah DTO output pasien yang aman untuk dikembalikan ke client.
type PatientResponse struct {
	ID           string `json:"id"`
	TenantID     string `json:"tenant_id"`
	NIKMasked    string `json:"nik_masked"`
	NoBPJSMasked string `json:"no_bpjs_masked"`
	Gender       string `json:"gender"`
	FullName     string `json:"full_name"`
	BirthDate    string `json:"birth_date"`
	Phone        string `json:"phone,omitempty"`
	Address      string `json:"address,omitempty"`
	CreatedAt    string `json:"created_at"`
}

// CreateClinicRequest membatasi field input master poli dari client.
type CreateClinicRequest struct {
	Code        string `json:"code" binding:"required,max=20"`
	Name        string `json:"name" binding:"required,max=100"`
	Description string `json:"description"`
}

// ClinicResponse adalah DTO output master poli.
type ClinicResponse struct {
	ID          string `json:"id"`
	TenantID    string `json:"tenant_id"`
	Code        string `json:"code"`
	Name        string `json:"name"`
	Description string `json:"description,omitempty"`
	IsActive    bool   `json:"is_active"`
	CreatedAt   string `json:"created_at"`
}

// CreateDoctorRequest membatasi field input master dokter dari client.
type CreateDoctorRequest struct {
	ClinicID       string `json:"clinic_id" binding:"required"`
	SIPNumber      string `json:"sip_number" binding:"required,max=50"`
	FullName       string `json:"full_name" binding:"required,max=150"`
	Specialization string `json:"specialization" binding:"required,max=100"`
}

// DoctorResponse adalah DTO output master dokter beserta ringkasan poli.
type DoctorResponse struct {
	ID             string `json:"id"`
	TenantID       string `json:"tenant_id"`
	ClinicID       string `json:"clinic_id"`
	ClinicCode     string `json:"clinic_code,omitempty"`
	ClinicName     string `json:"clinic_name,omitempty"`
	SIPNumber      string `json:"sip_number"`
	FullName       string `json:"full_name"`
	Specialization string `json:"specialization"`
	IsActive       bool   `json:"is_active"`
	CreatedAt      string `json:"created_at"`
}

// ToPatientResponse memetakan entity Patient ke PatientResponse DTO.
func ToPatientResponse(p *Patient) PatientResponse {
	if p == nil {
		return PatientResponse{}
	}
	return PatientResponse{
		ID:           p.ID.String(),
		TenantID:     p.TenantID.String(),
		NIKMasked:    validator.MaskNIK(p.NIK),
		NoBPJSMasked: validator.MaskBPJS(p.NoBPJS),
		Gender:       p.Gender,
		FullName:     p.FullName,
		BirthDate:    p.BirthDate.Format("2006-01-02"),
		Phone:        p.Phone,
		Address:      p.Address,
		CreatedAt:    p.CreatedAt.Format(time.RFC3339),
	}
}

// ToClinicResponse memetakan entity Clinic ke ClinicResponse DTO.
func ToClinicResponse(c *Clinic) ClinicResponse {
	if c == nil {
		return ClinicResponse{}
	}
	return ClinicResponse{
		ID:          c.ID.String(),
		TenantID:    c.TenantID.String(),
		Code:        c.Code,
		Name:        c.Name,
		Description: c.Description,
		IsActive:    c.IsActive,
		CreatedAt:   c.CreatedAt.Format(time.RFC3339),
	}
}

// ToDoctorResponse memetakan entity Doctor ke DoctorResponse DTO.
func ToDoctorResponse(d *Doctor) DoctorResponse {
	if d == nil {
		return DoctorResponse{}
	}
	resp := DoctorResponse{
		ID:             d.ID.String(),
		TenantID:       d.TenantID.String(),
		ClinicID:       d.ClinicID.String(),
		SIPNumber:      d.SIPNumber,
		FullName:       d.FullName,
		Specialization: d.Specialization,
		IsActive:       d.IsActive,
		CreatedAt:      d.CreatedAt.Format(time.RFC3339),
	}
	if d.Clinic != nil {
		resp.ClinicCode = d.Clinic.Code
		resp.ClinicName = d.Clinic.Name
	}
	return resp
}
