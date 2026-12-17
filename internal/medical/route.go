package medical

import (
	"GoLang/pkg/middleware"

	"github.com/gin-gonic/gin"
)

// Hak akses rute pemeriksaan per role.
var (
	doctorOnly          = middleware.RequireRoles(middleware.RoleDokter)
	canReadPrescription = middleware.RequireRoles(middleware.RoleDokter, middleware.RoleApoteker)
)

// RegisterRoutes mendaftarkan rute pemeriksaan dokter pada group /api/v1.
func (h *Handler) RegisterRoutes(rg *gin.RouterGroup) {
	visits := rg.Group("/visits/:id")
	{
		visits.POST("/diagnoses", doctorOnly, h.CreateDiagnosis)
		visits.POST("/prescriptions", doctorOnly, h.CreatePrescription)
		visits.GET("/prescriptions", canReadPrescription, h.GetPrescription)
	}
}
