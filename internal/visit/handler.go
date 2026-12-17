package visit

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

// RecordVitalSign menangani POST /api/v1/visits/:id/vital-signs.
func (h *Handler) RecordVitalSign(c *gin.Context) {
	var req CreateVitalSignRequest
	if !request.BindJSON(c, &req) {
		return
	}

	detail, err := h.svc.RecordVitalSign(c.Request.Context(), middleware.GetTenantID(c), c.Param("id"), req)
	if err != nil {
		handleServiceError(c, err)
		return
	}

	response.Created(c, "TTV berhasil dicatat", ToVisitDetailResponse(detail))
}

// GetVisit menangani GET /api/v1/visits/:id dengan UUID (OWASP API1:2023 BOLA).
func (h *Handler) GetVisit(c *gin.Context) {
	detail, err := h.svc.GetVisit(c.Request.Context(), middleware.GetTenantID(c), c.Param("id"))
	if err != nil {
		handleServiceError(c, err)
		return
	}

	response.OK(c, "data kunjungan ditemukan", ToVisitDetailResponse(detail))
}

// ListVisits menangani GET /api/v1/visits?page=1&limit=10.
func (h *Handler) ListVisits(c *gin.Context) {
	page, limit, err := validator.ParsePagination(c.Query("page"), c.Query("limit"))
	if err != nil {
		response.Error(c, http.StatusBadRequest, "parameter pagination tidak valid", err.Error())
		return
	}
	list, total, err := h.svc.ListVisits(c.Request.Context(), middleware.GetTenantID(c), page, limit)
	if err != nil {
		handleServiceError(c, err)
		return
	}

	items := make([]VisitResponse, 0, len(list))
	for i := range list {
		items = append(items, ToVisitResponse(&list[i].Visit, &list[i].Queue))
	}
	response.Paginated(c, "daftar kunjungan berhasil diambil", items, response.PaginationMeta{
		Page:       page,
		Limit:      limit,
		Total:      int(total),
		TotalPages: (int(total) + limit - 1) / limit,
	})
}

func handleServiceError(c *gin.Context, err error) {
	switch {
	case errors.Is(err, validator.ErrInvalidUUID),
		errors.Is(err, ErrDoctorNotInClinic),
		errors.Is(err, ErrBPJSInactive),
		errors.Is(err, ErrVitalSignOutOfRange),
		errors.Is(err, ErrEmptyChiefComplaint):
		response.Error(c, http.StatusBadRequest, "validasi input gagal", err.Error())
	case errors.Is(err, ErrPatientNotFound),
		errors.Is(err, ErrVisitNotFound):
		response.Error(c, http.StatusNotFound, "data tidak ditemukan", err.Error())
	case errors.Is(err, ErrDuplicateVisit),
		errors.Is(err, ErrVitalSignNotAllowed),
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
