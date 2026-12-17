package medical

import (
	"GoLang/internal/contract"
	"GoLang/pkg/middleware"
	"GoLang/pkg/request"
	"GoLang/pkg/response"
	"GoLang/pkg/validator"
	"errors"
	"log"
	"net/http"

	"github.com/gin-gonic/gin"
)

// Handler menyediakan endpoint HTTP Gin untuk modul medical.
type Handler struct {
	svc *Service
}

// NewHandler membuat instance Handler menggunakan Service yang diberikan.
func NewHandler(svc *Service) *Handler {
	return &Handler{svc: svc}
}

// CreateDiagnosis menangani POST /api/v1/visits/:id/diagnoses.
func (h *Handler) CreateDiagnosis(c *gin.Context) {
	var req CreateDiagnosisRequest
	if !request.BindJSON(c, &req) {
		return
	}
	d, err := h.svc.CreateDiagnosis(c.Request.Context(), middleware.GetTenantID(c), c.Param("id"), req)
	if err != nil {
		handleServiceError(c, err)
		return
	}
	response.Created(c, "diagnosis berhasil dicatat", ToDiagnosisResponse(d, contract.StatusExamined))
}

// CreatePrescription menangani POST /api/v1/visits/:id/prescriptions.
func (h *Handler) CreatePrescription(c *gin.Context) {
	var req CreatePrescriptionRequest
	if !request.BindJSON(c, &req) {
		return
	}
	p, err := h.svc.CreatePrescription(c.Request.Context(), middleware.GetTenantID(c), c.Param("id"), req)
	if err != nil {
		handleServiceError(c, err)
		return
	}
	response.Created(c, "resep berhasil diterbitkan", ToPrescriptionResponse(p, contract.StatusCompleted))
}

// GetPrescription menangani GET /api/v1/visits/:id/prescriptions.
func (h *Handler) GetPrescription(c *gin.Context) {
	p, err := h.svc.GetPrescription(c.Request.Context(), middleware.GetTenantID(c), c.Param("id"))
	if err != nil {
		handleServiceError(c, err)
		return
	}
	response.OK(c, "data resep ditemukan", ToPrescriptionResponse(p, ""))
}

func handleServiceError(c *gin.Context, err error) {
	switch {
	case errors.Is(err, validator.ErrInvalidUUID),
		errors.Is(err, ErrEmptyField),
		errors.Is(err, ErrInvalidICD10),
		errors.Is(err, ErrInvalidItems):
		response.Error(c, http.StatusBadRequest, "validasi input gagal", err.Error())
	case errors.Is(err, ErrForbiddenDoctor):
		response.Error(c, http.StatusForbidden, "akses ditolak", err.Error())
	case errors.Is(err, contract.ErrVisitNotFound):
		response.Error(c, http.StatusNotFound, "data tidak ditemukan", contract.ErrVisitNotFound.Error())
	case errors.Is(err, ErrPrescriptionNotFound):
		response.Error(c, http.StatusNotFound, "data tidak ditemukan", ErrPrescriptionNotFound.Error())
	case errors.Is(err, ErrVitalSignRequired),
		errors.Is(err, ErrDiagnosisRequired),
		errors.Is(err, ErrDiagnosisExists),
		errors.Is(err, ErrPrescriptionExists),
		errors.Is(err, contract.ErrInvalidTransition):
		response.Error(c, http.StatusConflict, "konflik data", err.Error())
	case errors.Is(err, contract.ErrUnavailable):
		log.Printf("[ERROR] %s %s: %v", c.Request.Method, c.Request.URL.Path, err)
		response.Error(c, http.StatusServiceUnavailable, contract.ErrUnavailable.Error(), nil)
	default:
		// Detail error hanya dicatat di log server (OWASP API8:2023).
		log.Printf("[ERROR] %s %s: %v", c.Request.Method, c.Request.URL.Path, err)
		response.Error(c, http.StatusInternalServerError, "terjadi kesalahan pada server", nil)
	}
}
