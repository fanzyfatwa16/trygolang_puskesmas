package master

import (
	"GoLang/pkg/validator"
	"time"
)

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
	NIK        string `json:"nik,omitempty"`
	NoBPJS     string `json:"no_bpjs,omitempty"`
	FullName   string `json:"full_name" binding:"required,min=3,max=150"`
	BirthDate  string `json:"birth_date" binding:"required"` // Format YYYY-MM-DD
	Gender     string `json:"gender" binding:"required,oneof=L P"`
	Phone      string `json:"phone" binding:"omitempty,max=20"`
	Address    string `json:"address" binding:"omitempty,max=500"`
	BPJSActive *bool  `json:"bpjs_active,omitempty"` // Tidak dikirim berarti tidak diubah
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
	BPJSActive   bool   `json:"bpjs_active"`
	Gender       string `json:"gender"`
	FullName     string `json:"full_name"`
	BirthDate    string `json:"birth_date"`
	Phone        string `json:"phone,omitempty"`
	Address      string `json:"address,omitempty"`
	CreatedAt    string `json:"created_at"`
}

// TenantResponse adalah DTO output data Puskesmas (tenant).
type TenantResponse struct {
	ID       string `json:"id"`
	Code     string `json:"code"`
	Name     string `json:"name"`
	IsActive bool   `json:"is_active"`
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

// ToTenantResponse memetakan entity Tenant ke TenantResponse DTO.
func ToTenantResponse(t *Tenant) TenantResponse {
	if t == nil {
		return TenantResponse{}
	}
	return TenantResponse{
		ID:       t.ID.String(),
		Code:     t.Code,
		Name:     t.Name,
		IsActive: t.IsActive,
	}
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
		BPJSActive:   p.BPJSActive,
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
