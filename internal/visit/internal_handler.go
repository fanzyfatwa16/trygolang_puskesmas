package visit

import (
	"GoLang/internal/contract"
	"GoLang/pkg/middleware"
	"GoLang/pkg/request"
	"GoLang/pkg/response"

	"github.com/gin-gonic/gin"
)

// RegisterInternalRoutes mendaftarkan rute khusus antar-service pada group /internal/v1.
func (h *Handler) RegisterInternalRoutes(rg *gin.RouterGroup) {
	rg.GET("/visits/:id/state", h.GetVisitState)
	rg.PATCH("/visits/:id/status", h.UpdateVisitStatus)
}

// GetVisitState menangani GET /internal/v1/visits/:id/state.
func (h *Handler) GetVisitState(c *gin.Context) {
	tenantID, visitID, err := parseVisitScope(middleware.GetTenantID(c), c.Param("id"))
	if err != nil {
		handleServiceError(c, err)
		return
	}
	state, err := h.svc.GetVisitState(c.Request.Context(), tenantID, visitID)
	if err != nil {
		handleServiceError(c, err)
		return
	}
	response.OK(c, "status kunjungan ditemukan", state)
}

// UpdateVisitStatus menangani PATCH /internal/v1/visits/:id/status.
func (h *Handler) UpdateVisitStatus(c *gin.Context) {
	tenantID, visitID, err := parseVisitScope(middleware.GetTenantID(c), c.Param("id"))
	if err != nil {
		handleServiceError(c, err)
		return
	}
	var req contract.UpdateVisitStatusRequest
	if !request.BindJSON(c, &req) {
		return
	}
	if err := h.svc.UpdateVisitStatus(c.Request.Context(), tenantID, visitID, req.Status); err != nil {
		handleServiceError(c, err)
		return
	}
	response.OK(c, "status kunjungan diperbarui", req)
}
