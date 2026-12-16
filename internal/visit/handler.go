package visit

import (
	"GoLang/pkg/middleware"
	"GoLang/pkg/request"
	"GoLang/pkg/response"
	"GoLang/pkg/validator"
	"errors"
	"log"
	"net/http"

	"github.com/gin-gonic/gin"
)

// Handler menyediakan endpoint HTTP Gin untuk modul visit.
type Handler struct {
	svc *Service
}

// NewHandler membuat instance Handler menggunakan Service yang diberikan.
func NewHandler(svc *Service) *Handler {
	return &Handler{svc: svc}
}

// RegisterVisit menangani POST /api/v1/visits.
func (h *Handler) RegisterVisit(c *gin.Context) {
	var req CreateVisitRequest
	if !request.BindJSON(c, &req) {
		return
	}

	v, q, err := h.svc.RegisterVisit(c.Request.Context(), middleware.GetTenantID(c), req)
	if err != nil {
		handleServiceError(c, err)
		return
	}

	response.Created(c, "pendaftaran kunjungan berhasil", ToVisitResponse(v, q))
}

func handleServiceError(c *gin.Context, err error) {
	switch {
	case errors.Is(err, validator.ErrInvalidUUID),
		errors.Is(err, ErrDoctorNotInClinic):
		response.Error(c, http.StatusBadRequest, "validasi input gagal", err.Error())
	case errors.Is(err, ErrPatientNotFound):
		response.Error(c, http.StatusNotFound, "data tidak ditemukan", err.Error())
	case errors.Is(err, ErrDuplicateVisit):
		response.Error(c, http.StatusConflict, "konflik data", err.Error())
	default:
		// Detail error hanya dicatat di log server (OWASP API8:2023).
		log.Printf("[ERROR] %s %s: %v", c.Request.Method, c.Request.URL.Path, err)
		response.Error(c, http.StatusInternalServerError, "terjadi kesalahan pada server", nil)
	}
}
