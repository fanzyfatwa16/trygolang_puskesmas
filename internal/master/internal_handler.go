package master

import (
	"GoLang/pkg/middleware"
	"GoLang/pkg/response"
	"GoLang/pkg/validator"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
)

// RegisterInternalRoutes mendaftarkan rute khusus antar-service pada group /internal/v1.
func (h *Handler) RegisterInternalRoutes(rg *gin.RouterGroup) {
	rg.GET("/master/validate", h.ValidateRegistration)
}

// ValidateRegistration menangani GET /internal/v1/master/validate. Query hanya berisi UUID, bukan NIK/BPJS.
func (h *Handler) ValidateRegistration(c *gin.Context) {
	raw := []string{middleware.GetTenantID(c), c.Query("patient_id"), c.Query("doctor_id"), c.Query("clinic_id")}
	ids := make([]uuid.UUID, len(raw))
	for i, value := range raw {
		id, err := validator.ValidateUUID(value)
		if err != nil {
			handleServiceError(c, err)
			return
		}
		ids[i] = id
	}

	check, err := h.svc.CheckRegistration(c.Request.Context(), ids[0], ids[1], ids[2], ids[3])
	if err != nil {
		handleServiceError(c, err)
		return
	}
	response.OK(c, "validasi master berhasil", check)
}
