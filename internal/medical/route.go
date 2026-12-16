package medical

import "github.com/gin-gonic/gin"

// RegisterRoutes mendaftarkan rute pemeriksaan dokter pada group /api/v1.
func (h *Handler) RegisterRoutes(rg *gin.RouterGroup) {
	visits := rg.Group("/visits/:id")
	{
		visits.POST("/diagnoses", h.CreateDiagnosis)
		visits.POST("/prescriptions", h.CreatePrescription)
	}
}
