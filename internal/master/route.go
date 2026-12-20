package master

import (
	"GoLang/pkg/middleware"

	"github.com/gin-gonic/gin"
)

// Hak akses rute master per role.
var (
	// canRead: semua petugas layanan boleh membaca pasien, poli, dan dokter.
	canRead = middleware.RequireRoles(middleware.RoleAdmin, middleware.RolePetugas, middleware.RolePerawat, middleware.RoleDokter)
	// canManagePatient: pencarian dengan NIK/BPJS dan perubahan data pasien hanya untuk pendaftaran.
	canManagePatient = middleware.RequireRoles(middleware.RoleAdmin, middleware.RolePetugas)
	// adminOnly: pengelolaan poli dan dokter.
	adminOnly = middleware.RequireRoles(middleware.RoleAdmin)
)

// RegisterRoutes mendaftarkan seluruh rute master pada group /api/v1.
func (h *Handler) RegisterRoutes(rg *gin.RouterGroup) {
	h.registerTenantRoutes(rg)
	h.registerPatientRoutes(rg)
	h.registerClinicRoutes(rg)
	h.registerDoctorRoutes(rg)
}

// registerTenantRoutes mendaftarkan rute tenant (Puskesmas). Terbuka untuk semua role yang sudah login.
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
		patients.POST("/validate-bpjs", canManagePatient, h.ValidateBPJS)
		patients.POST("/search", canManagePatient, h.SearchPatientByNIK)
		patients.POST("/search-bpjs", canManagePatient, h.SearchPatientByBPJS)
		patients.POST("", canManagePatient, h.RegisterPatient)
		// Import massal hanya untuk ADMIN: satu file bisa berisi 100.000 data pribadi.
		patients.POST("/import", adminOnly, h.ImportPatients)
		patients.GET("", canRead, h.ListPatients)
		patients.GET("/:id", canRead, h.GetPatientByID)
		patients.PUT("/:id", canManagePatient, h.UpdatePatient)
	}

	// Alias rute sesuai soal latihan Hari ke-2 (POST /api/v1/master/patients/search-bpjs).
	masterPatients := rg.Group("/master/patients")
	{
		masterPatients.POST("/search-bpjs", canManagePatient, h.SearchPatientByBPJS)
	}
}

// registerClinicRoutes mendaftarkan rute poli.
func (h *Handler) registerClinicRoutes(rg *gin.RouterGroup) {
	clinics := rg.Group("/clinics")
	{
		clinics.POST("", adminOnly, h.CreateClinic)
		clinics.GET("", canRead, h.ListClinics)
	}
}

// registerDoctorRoutes mendaftarkan rute dokter.
func (h *Handler) registerDoctorRoutes(rg *gin.RouterGroup) {
	doctors := rg.Group("/doctors")
	{
		doctors.POST("", adminOnly, h.CreateDoctor)
		doctors.GET("", canRead, h.ListDoctors)
	}
}
