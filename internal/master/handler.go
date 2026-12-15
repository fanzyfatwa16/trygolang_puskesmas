package master

import (
	"GoLang/pkg/middleware"
	"GoLang/pkg/response"
	"GoLang/pkg/validator"
	"errors"
	"log"
	"net/http"

	"github.com/gin-gonic/gin"
)

// Handler menyediakan endpoint HTTP Gin untuk modul master (Patients, Clinics, Doctors).
type Handler struct {
	svc *Service
}

// NewHandler membuat instance Handler menggunakan Service yang diberikan.
func NewHandler(svc *Service) *Handler {
	return &Handler{svc: svc}
}

// RegisterRoutes mendaftarkan seluruh rute master pada group /api/v1.
func (h *Handler) RegisterRoutes(rg *gin.RouterGroup) {
	patients := rg.Group("/patients")
	{
		patients.POST("/validate-bpjs", h.ValidateBPJS)
		patients.POST("/search", h.SearchPatientByNIK)
		patients.POST("/search-bpjs", h.SearchPatientByBPJS)
		patients.POST("", h.RegisterPatient)
		patients.GET("", h.ListPatients)
		patients.GET("/:id", h.GetPatientByID)
	}

	// Alias rute sesuai soal latihan Hari ke-2 (POST /api/v1/master/patients/search-bpjs).
	masterPatients := rg.Group("/master/patients")
	{
		masterPatients.POST("/search-bpjs", h.SearchPatientByBPJS)
	}

	clinics := rg.Group("/clinics")
	{
		clinics.POST("", h.CreateClinic)
		clinics.GET("", h.ListClinics)
	}

	doctors := rg.Group("/doctors")
	{
		doctors.POST("", h.CreateDoctor)
		doctors.GET("", h.ListDoctors)
	}
}

// ValidateBPJS menangani POST /api/v1/patients/validate-bpjs.
func (h *Handler) ValidateBPJS(c *gin.Context) {
	var req ValidateBPJSRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Error(c, http.StatusBadRequest, "format JSON tidak valid", nil)
		return
	}

	res, err := h.svc.ValidateBPJS(req)
	if err != nil {
		handleServiceError(c, err)
		return
	}

	response.OK(c, "validasi BPJS berhasil", res)
}

// RegisterPatient menangani POST /api/v1/patients.
func (h *Handler) RegisterPatient(c *gin.Context) {
	var req CreatePatientRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Error(c, http.StatusBadRequest, "format JSON tidak valid", nil)
		return
	}

	p, err := h.svc.RegisterPatient(c.Request.Context(), middleware.GetTenantID(c), req)
	if err != nil {
		handleServiceError(c, err)
		return
	}

	response.Created(c, "registrasi pasien berhasil", ToPatientResponse(p))
}

// ListPatients menangani GET /api/v1/patients dengan pagination & filter keyword nama.
func (h *Handler) ListPatients(c *gin.Context) {
	page, limit, err := validator.ParsePagination(c.Query("page"), c.Query("limit"))
	if err != nil {
		response.Error(c, http.StatusBadRequest, "parameter pagination tidak valid", err.Error())
		return
	}

	items, total, err := h.svc.ListPatients(
		c.Request.Context(),
		middleware.GetTenantID(c),
		page,
		limit,
		c.Query("keyword"),
	)
	if err != nil {
		handleServiceError(c, err)
		return
	}

	dtoList := make([]PatientResponse, 0, len(items))
	for i := range items {
		dtoList = append(dtoList, ToPatientResponse(&items[i]))
	}

	response.Paginated(c, "daftar pasien berhasil diambil", dtoList, buildMeta(page, limit, int(total)))
}

// SearchPatientByNIK menangani POST /api/v1/patients/search (NIK di JSON body, No PII in URL).
func (h *Handler) SearchPatientByNIK(c *gin.Context) {
	var req SearchPatientRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Error(c, http.StatusBadRequest, "format JSON tidak valid", nil)
		return
	}

	p, err := h.svc.SearchPatientByNIK(c.Request.Context(), middleware.GetTenantID(c), req.NIK)
	if err != nil {
		handleServiceError(c, err)
		return
	}

	response.OK(c, "data pasien ditemukan", ToPatientResponse(p))
}

// SearchPatientByBPJS menangani POST /api/v1/patients/search-bpjs dan /api/v1/master/patients/search-bpjs.
func (h *Handler) SearchPatientByBPJS(c *gin.Context) {
	var req SearchBPJSRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Error(c, http.StatusBadRequest, "format JSON tidak valid", nil)
		return
	}

	p, err := h.svc.SearchPatientByBPJS(c.Request.Context(), middleware.GetTenantID(c), req.NoBPJS)
	if err != nil {
		handleServiceError(c, err)
		return
	}

	response.OK(c, "data pasien ditemukan", ToPatientResponse(p))
}

// GetPatientByID menangani GET /api/v1/patients/:id dengan UUID (OWASP API1:2023 BOLA).
func (h *Handler) GetPatientByID(c *gin.Context) {
	p, err := h.svc.GetPatientByID(c.Request.Context(), middleware.GetTenantID(c), c.Param("id"))
	if err != nil {
		handleServiceError(c, err)
		return
	}

	response.OK(c, "data pasien ditemukan", ToPatientResponse(p))
}

// CreateClinic menangani POST /api/v1/clinics.
func (h *Handler) CreateClinic(c *gin.Context) {
	var req CreateClinicRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Error(c, http.StatusBadRequest, "format JSON tidak valid", nil)
		return
	}

	clinic, err := h.svc.CreateClinic(c.Request.Context(), middleware.GetTenantID(c), req)
	if err != nil {
		handleServiceError(c, err)
		return
	}

	response.Created(c, "poli berhasil dibuat", ToClinicResponse(clinic))
}

// ListClinics menangani GET /api/v1/clinics.
func (h *Handler) ListClinics(c *gin.Context) {
	page, limit, err := validator.ParsePagination(c.Query("page"), c.Query("limit"))
	if err != nil {
		response.Error(c, http.StatusBadRequest, "parameter pagination tidak valid", err.Error())
		return
	}

	items, total, err := h.svc.ListClinics(c.Request.Context(), middleware.GetTenantID(c), page, limit)
	if err != nil {
		handleServiceError(c, err)
		return
	}

	dtoList := make([]ClinicResponse, 0, len(items))
	for i := range items {
		dtoList = append(dtoList, ToClinicResponse(&items[i]))
	}

	response.Paginated(c, "daftar poli berhasil diambil", dtoList, buildMeta(page, limit, int(total)))
}

// CreateDoctor menangani POST /api/v1/doctors.
func (h *Handler) CreateDoctor(c *gin.Context) {
	var req CreateDoctorRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Error(c, http.StatusBadRequest, "format JSON tidak valid", nil)
		return
	}

	doctor, err := h.svc.CreateDoctor(c.Request.Context(), middleware.GetTenantID(c), req)
	if err != nil {
		handleServiceError(c, err)
		return
	}

	response.Created(c, "dokter berhasil dibuat", ToDoctorResponse(doctor))
}

// ListDoctors menangani GET /api/v1/doctors.
func (h *Handler) ListDoctors(c *gin.Context) {
	page, limit, err := validator.ParsePagination(c.Query("page"), c.Query("limit"))
	if err != nil {
		response.Error(c, http.StatusBadRequest, "parameter pagination tidak valid", err.Error())
		return
	}

	items, total, err := h.svc.ListDoctors(c.Request.Context(), middleware.GetTenantID(c), page, limit)
	if err != nil {
		handleServiceError(c, err)
		return
	}

	dtoList := make([]DoctorResponse, 0, len(items))
	for i := range items {
		dtoList = append(dtoList, ToDoctorResponse(&items[i]))
	}

	response.Paginated(c, "daftar dokter berhasil diambil", dtoList, buildMeta(page, limit, int(total)))
}

func buildMeta(page, limit, total int) response.PaginationMeta {
	totalPages := 0
	if total > 0 {
		totalPages = (total + limit - 1) / limit
	}
	return response.PaginationMeta{
		Page:       page,
		Limit:      limit,
		Total:      total,
		TotalPages: totalPages,
	}
}

func handleServiceError(c *gin.Context, err error) {
	switch {
	case errors.Is(err, validator.ErrInvalidNIK),
		errors.Is(err, validator.ErrInvalidBPJS),
		errors.Is(err, validator.ErrInvalidGender),
		errors.Is(err, validator.ErrEmptyFullName),
		errors.Is(err, validator.ErrInvalidBirthDate),
		errors.Is(err, validator.ErrInvalidUUID),
		errors.Is(err, validator.ErrTooLong),
		errors.Is(err, ErrEmptyClinicCode),
		errors.Is(err, ErrEmptyClinicName),
		errors.Is(err, ErrEmptySIPNumber),
		errors.Is(err, ErrEmptySpecialization):
		response.Error(c, http.StatusBadRequest, "validasi input gagal", err.Error())
	case errors.Is(err, ErrDuplicateNIK),
		errors.Is(err, ErrDuplicateBPJS),
		errors.Is(err, ErrDuplicateClinicCode),
		errors.Is(err, ErrDuplicateSIP):
		response.Error(c, http.StatusConflict, "konflik data", err.Error())
	case errors.Is(err, ErrPatientNotFound),
		errors.Is(err, ErrClinicNotFound),
		errors.Is(err, ErrTenantNotFound):
		response.Error(c, http.StatusNotFound, "data tidak ditemukan", err.Error())
	default:
		// Catat detail error di log server, namun jangan bocorkan pesan SQL/DB ke client (OWASP API8:2023).
		log.Printf("[ERROR] %s %s: %v", c.Request.Method, c.Request.URL.Path, err)
		response.Error(c, http.StatusInternalServerError, "terjadi kesalahan pada server", nil)
	}
}
