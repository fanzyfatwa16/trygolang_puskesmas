package visit

import (
	"GoLang/pkg/middleware"

	"github.com/gin-gonic/gin"
)

// Hak akses rute kunjungan per role.
var (
	canRegister = middleware.RequireRoles(middleware.RoleAdmin, middleware.RolePetugas)
	canRead     = middleware.RequireRoles(middleware.RoleAdmin, middleware.RolePetugas, middleware.RolePerawat, middleware.RoleDokter)
	nurseOnly   = middleware.RequireRoles(middleware.RolePerawat)
)

// RegisterRoutes mendaftarkan rute kunjungan pada group /api/v1.
func (h *Handler) RegisterRoutes(rg *gin.RouterGroup) {
	visits := rg.Group("/visits")
	{
		visits.POST("", canRegister, h.RegisterVisit)
		visits.GET("", canRead, h.ListVisits)
		visits.GET("/:id", canRead, h.GetVisit)
		visits.POST("/:id/vital-signs", nurseOnly, h.RecordVitalSign)
	}
}
