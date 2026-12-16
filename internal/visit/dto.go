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
