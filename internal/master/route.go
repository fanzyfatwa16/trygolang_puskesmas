package master

import "github.com/gin-gonic/gin"

// RegisterRoutes mendaftarkan seluruh rute master pada group /api/v1.
func (h *Handler) RegisterRoutes(rg *gin.RouterGroup) {
	h.registerTenantRoutes(rg)
	h.registerPatientRoutes(rg)
	h.registerClinicRoutes(rg)
	h.registerDoctorRoutes(rg)
}

// registerTenantRoutes mendaftarkan rute tenant (Puskesmas).
func (h *Handler) registerTenantRoutes(rg *gin.RouterGroup) {
	tenants := rg.Group("/tenants")
	{
		tenants.GET("/me", h.GetCurrentTenant)
	}
}

// registerPatientRoutes mendaftarkan rute pasien.
func (h *Handler) registerPatientRoutes(rg *gin.RouterGroup) {
	patients := rg.Group("/patients")
	{
		patients.POST("/validate-bpjs", h.ValidateBPJS)
		patients.POST("/search", h.SearchPatientByNIK)
		patients.POST("/search-bpjs", h.SearchPatientByBPJS)
		patients.POST("", h.RegisterPatient)
		patients.GET("", h.ListPatients)
		patients.GET("/:id", h.GetPatientByID)
		patients.PUT("/:id", h.UpdatePatient)
	}

	// Alias rute sesuai soal latihan Hari ke-2 (POST /api/v1/master/patients/search-bpjs).
	masterPatients := rg.Group("/master/patients")
	{
		masterPatients.POST("/search-bpjs", h.SearchPatientByBPJS)
	}
}

// registerClinicRoutes mendaftarkan rute poli.
func (h *Handler) registerClinicRoutes(rg *gin.RouterGroup) {
	clinics := rg.Group("/clinics")
	{
		clinics.POST("", h.CreateClinic)
		clinics.GET("", h.ListClinics)
	}
}

// registerDoctorRoutes mendaftarkan rute dokter.
func (h *Handler) registerDoctorRoutes(rg *gin.RouterGroup) {
	doctors := rg.Group("/doctors")
	{
		doctors.POST("", h.CreateDoctor)
		doctors.GET("", h.ListDoctors)
	}
}
