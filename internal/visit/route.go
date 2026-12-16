package visit

import "github.com/gin-gonic/gin"

// RegisterRoutes mendaftarkan rute kunjungan pada group /api/v1.
func (h *Handler) RegisterRoutes(rg *gin.RouterGroup) {
	visits := rg.Group("/visits")
	{
		visits.POST("", h.RegisterVisit)
		visits.GET("/:id", h.GetVisit)
		visits.POST("/:id/vital-signs", h.RecordVitalSign)
	}
}
