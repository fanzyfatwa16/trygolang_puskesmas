package visit

import "time"

// CreateVisitRequest membatasi field pendaftaran kunjungan dari client (mitigasi API3:2023 BOPLA).
// Status, tanggal, dan nomor antrean sengaja tidak ada karena ditentukan oleh server.
type CreateVisitRequest struct {
	PatientID string `json:"patient_id" binding:"required"`
	ClinicID  string `json:"clinic_id" binding:"required"`
	DoctorID  string `json:"doctor_id" binding:"required"`
}

// VisitResponse adalah DTO output kunjungan beserta nomor antreannya.
type VisitResponse struct {
	ID          string `json:"id"`
	TenantID    string `json:"tenant_id"`
	PatientID   string `json:"patient_id"`
	ClinicID    string `json:"clinic_id"`
	DoctorID    string `json:"doctor_id"`
	VisitDate   string `json:"visit_date"`
	Status      string `json:"status"`
	QueueNumber int    `json:"queue_number"`
	QueueCode   string `json:"queue_code"`
	QueueStatus string `json:"queue_status"`
	CreatedAt   string `json:"created_at"`
}

// ToVisitResponse menggabungkan entity Visit dan Queue menjadi VisitResponse DTO.
func ToVisitResponse(v *Visit, q *Queue) VisitResponse {
	return VisitResponse{
		ID:          v.ID.String(),
		TenantID:    v.TenantID.String(),
		PatientID:   v.PatientID.String(),
		ClinicID:    v.ClinicID.String(),
		DoctorID:    v.DoctorID.String(),
		VisitDate:   v.VisitDate.Format("2006-01-02"),
		Status:      v.Status,
		QueueNumber: q.QueueNumber,
		QueueCode:   q.QueueCode,
		QueueStatus: q.Status,
		CreatedAt:   v.CreatedAt.Format(time.RFC3339),
	}
}

// CreateVitalSignRequest membatasi field TTV dari perawat (mitigasi API3:2023 BOPLA).
// Field status sengaja tidak ada agar client tidak bisa melompati alur kunjungan.
type CreateVitalSignRequest struct {
	ChiefComplaint string  `json:"chief_complaint" binding:"required,max=1000"`
	SystolicBP     int     `json:"systolic_bp" binding:"required"`
	DiastolicBP    int     `json:"diastolic_bp" binding:"required"`
	TemperatureC   float64 `json:"temperature_c" binding:"required"`
	WeightKg       float64 `json:"weight_kg" binding:"required"`
	HeightCm       float64 `json:"height_cm" binding:"required"`
}

// VitalSignResponse adalah DTO output tanda-tanda vital.
type VitalSignResponse struct {
	ID             string  `json:"id"`
	ChiefComplaint string  `json:"chief_complaint"`
	SystolicBP     int     `json:"systolic_bp"`
	DiastolicBP    int     `json:"diastolic_bp"`
	TemperatureC   float64 `json:"temperature_c"`
	WeightKg       float64 `json:"weight_kg"`
	HeightCm       float64 `json:"height_cm"`
	CreatedAt      string  `json:"created_at"`
}

// VisitDetailResponse adalah DTO detail kunjungan. vital_signs bernilai null jika TTV belum diisi.
type VisitDetailResponse struct {
	VisitResponse
	VitalSigns *VitalSignResponse `json:"vital_signs"`
}

// ToVisitDetailResponse memetakan VisitDetail ke VisitDetailResponse DTO.
func ToVisitDetailResponse(d *VisitDetail) VisitDetailResponse {
	resp := VisitDetailResponse{VisitResponse: ToVisitResponse(&d.Visit, &d.Queue)}
	if ttv := d.VitalSign; ttv != nil {
		resp.VitalSigns = &VitalSignResponse{
			ID:             ttv.ID.String(),
			ChiefComplaint: ttv.ChiefComplaint,
			SystolicBP:     ttv.SystolicBP,
			DiastolicBP:    ttv.DiastolicBP,
			TemperatureC:   ttv.TemperatureC,
			WeightKg:       ttv.WeightKg,
			HeightCm:       ttv.HeightCm,
			CreatedAt:      ttv.CreatedAt.Format(time.RFC3339),
		}
	}
	return resp
}
