package medical

import "time"

// CreateDiagnosisRequest membatasi field diagnosis dari dokter (mitigasi API3:2023 BOPLA).
// Field status sengaja tidak ada agar client tidak bisa melompati alur kunjungan.
type CreateDiagnosisRequest struct {
	DoctorID       string `json:"doctor_id" binding:"required"`
	Anamnesis      string `json:"anamnesis" binding:"required,max=2000"`
	ICD10Code      string `json:"icd10_code" binding:"required,max=10"`
	DiagnosisNotes string `json:"diagnosis_notes" binding:"required,max=2000"`
	TreatmentPlan  string `json:"treatment_plan" binding:"omitempty,max=2000"`
}

// DiagnosisResponse adalah DTO output diagnosis beserta status kunjungan terbaru.
type DiagnosisResponse struct {
	ID             string `json:"id"`
	VisitID        string `json:"visit_id"`
	VisitStatus    string `json:"visit_status"`
	DoctorID       string `json:"doctor_id"`
	Anamnesis      string `json:"anamnesis"`
	ICD10Code      string `json:"icd10_code"`
	DiagnosisNotes string `json:"diagnosis_notes"`
	TreatmentPlan  string `json:"treatment_plan,omitempty"`
	CreatedAt      string `json:"created_at"`
}

// CreatePrescriptionRequest adalah DTO penerbitan resep obat.
type CreatePrescriptionRequest struct {
	DoctorID string                    `json:"doctor_id" binding:"required"`
	Items    []PrescriptionItemRequest `json:"items" binding:"max=50,dive"`
}

// PrescriptionItemRequest adalah satu obat di dalam resep.
type PrescriptionItemRequest struct {
	MedicineName string `json:"medicine_name" binding:"required,max=150"`
	Dosage       string `json:"dosage" binding:"required,max=100"`
	Frequency    string `json:"frequency" binding:"required,max=100"`
	Quantity     int    `json:"quantity"`
}

// PrescriptionResponse adalah DTO output resep. VisitStatus hanya diisi saat resep baru diterbitkan.
type PrescriptionResponse struct {
	ID          string                     `json:"id"`
	VisitID     string                     `json:"visit_id"`
	VisitStatus string                     `json:"visit_status,omitempty"`
	DoctorID    string                     `json:"doctor_id"`
	Status      string                     `json:"status"`
	Items       []PrescriptionItemResponse `json:"items"`
	CreatedAt   string                     `json:"created_at"`
}

// PrescriptionItemResponse adalah DTO output satu obat.
type PrescriptionItemResponse struct {
	MedicineName string `json:"medicine_name"`
	Dosage       string `json:"dosage"`
	Frequency    string `json:"frequency"`
	Quantity     int    `json:"quantity"`
}

// ToDiagnosisResponse memetakan entity Diagnosis ke DiagnosisResponse DTO.
func ToDiagnosisResponse(d *Diagnosis, visitStatus string) DiagnosisResponse {
	return DiagnosisResponse{
		ID:             d.ID.String(),
		VisitID:        d.VisitID.String(),
		VisitStatus:    visitStatus,
		DoctorID:       d.DoctorID.String(),
		Anamnesis:      d.Anamnesis,
		ICD10Code:      d.ICD10Code,
		DiagnosisNotes: d.DiagnosisNotes,
		TreatmentPlan:  d.TreatmentPlan,
		CreatedAt:      d.CreatedAt.Format(time.RFC3339),
	}
}

// ToPrescriptionResponse memetakan entity Prescription ke PrescriptionResponse DTO.
func ToPrescriptionResponse(p *Prescription, visitStatus string) PrescriptionResponse {
	items := make([]PrescriptionItemResponse, 0, len(p.Items))
	for _, item := range p.Items {
		items = append(items, PrescriptionItemResponse{
			MedicineName: item.MedicineName,
			Dosage:       item.Dosage,
			Frequency:    item.Frequency,
			Quantity:     item.Quantity,
		})
	}
	return PrescriptionResponse{
		ID:          p.ID.String(),
		VisitID:     p.VisitID.String(),
		VisitStatus: visitStatus,
		DoctorID:    p.DoctorID.String(),
		Status:      p.Status,
		Items:       items,
		CreatedAt:   p.CreatedAt.Format(time.RFC3339),
	}
}
