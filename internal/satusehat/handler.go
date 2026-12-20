package satusehat

import (
	"GoLang/internal/contract"
	"GoLang/internal/integration"
	"GoLang/pkg/middleware"
	"GoLang/pkg/response"
	"GoLang/pkg/validator"
	"errors"
	"net/http"

	"github.com/gin-gonic/gin"
)

// canAccess: rekam medis lengkap (termasuk NIK dan diagnosis) hanya untuk ADMIN dan DOKTER.
var canAccess = middleware.RequireRoles(middleware.RoleAdmin, middleware.RoleDokter)

// Handler menyediakan endpoint HTTP untuk FHIR dan SATUSEHAT.
type Handler struct{ svc *Service }

// NewHandler membuat instance Handler.
func NewHandler(svc *Service) *Handler { return &Handler{svc: svc} }

// RegisterRoutes mendaftarkan rute pada group /api/v1.
func (h *Handler) RegisterRoutes(rg *gin.RouterGroup) {
	visits := rg.Group("/visits/:id", canAccess)
	{
		visits.GET("/fhir", h.Preview)
		visits.POST("/satusehat", h.Send)
	}
}

// Preview menangani GET /api/v1/visits/:id/fhir.
func (h *Handler) Preview(c *gin.Context) {
	bundle, err := h.svc.Preview(c.Request.Context(), middleware.GetTenantID(c), c.Param("id"))
	if err != nil {
		handleError(c, err)
		return
	}
	response.OK(c, "Bundle FHIR berhasil disusun", bundle)
}

// Send menangani POST /api/v1/visits/:id/satusehat.
func (h *Handler) Send(c *gin.Context) {
	result, err := h.svc.Send(c.Request.Context(), middleware.GetTenantID(c), c.Param("id"))
	if err != nil {
		handleError(c, err)
		return
	}
	response.Created(c, "kunjungan berhasil dikirim ke SATUSEHAT", result)
}

// handleError: detail dari SATUSEHAT hanya dicatat di log, pengguna mendapat pesan umum.
func handleError(c *gin.Context, err error) {
	switch {
	case errors.Is(err, validator.ErrInvalidUUID):
		response.Error(c, http.StatusBadRequest, "validasi input gagal", err.Error())
	case errors.Is(err, contract.ErrVisitNotFound):
		response.Error(c, http.StatusNotFound, "data tidak ditemukan", contract.ErrVisitNotFound.Error())
	case errors.Is(err, contract.ErrMasterDataNotFound):
		response.Error(c, http.StatusNotFound, "data tidak ditemukan", contract.ErrMasterDataNotFound.Error())
	case errors.Is(err, contract.ErrNotReady), errors.Is(err, ErrAlreadySent), errors.Is(err, ErrInProgress):
		response.Error(c, http.StatusConflict, "konflik data", err.Error())
	case errors.Is(err, integration.ErrPatientNotRegistered):
		response.Error(c, http.StatusUnprocessableEntity, "pengiriman ditolak", integration.ErrPatientNotRegistered.Error())
	case errors.Is(err, integration.ErrRejected), errors.Is(err, integration.ErrInvalidResponse):
		middleware.LogError(c.Request.Context(), "satusehat_error", err)
		response.Error(c, http.StatusBadGateway, "SATUSEHAT menolak atau memberi jawaban tidak valid", nil)
	case errors.Is(err, ErrNotConfigured):
		response.Error(c, http.StatusServiceUnavailable, ErrNotConfigured.Error(), nil)
	case errors.Is(err, integration.ErrUnavailable):
		middleware.LogError(c.Request.Context(), "satusehat_error", err)
		response.Error(c, http.StatusServiceUnavailable, integration.ErrUnavailable.Error(), nil)
	case errors.Is(err, contract.ErrUnavailable):
		middleware.LogError(c.Request.Context(), "http_error", err)
		response.Error(c, http.StatusServiceUnavailable, contract.ErrUnavailable.Error(), nil)
	default:
		middleware.LogError(c.Request.Context(), "http_error", err)
		response.Error(c, http.StatusInternalServerError, "terjadi kesalahan pada server", nil)
	}
}
