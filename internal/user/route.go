package user

import (
	"GoLang/pkg/middleware"

	"github.com/gin-gonic/gin"
)

var (
	adminOnly = middleware.RequireRoles(middleware.RoleAdmin)
	// anyRole: semua role resmi. Token dengan role lain ditolak 403.
	anyRole = middleware.RequireRoles(middleware.RoleAdmin, middleware.RolePetugas, middleware.RolePerawat, middleware.RoleDokter, middleware.RoleApoteker)
)

// RegisterRoutes mendaftarkan rute akun pada group /api/v1 yang sudah dilindungi RequireAuth.
func (h *Handler) RegisterRoutes(rg *gin.RouterGroup) {
	users := rg.Group("/users")
	{
		users.POST("", adminOnly, h.Create)
		users.GET("", adminOnly, h.List)
		users.GET("/me", anyRole, h.Me)
		// Semua role boleh memanggil, tetapi selain ADMIN hanya untuk fotonya sendiri (dicek di handler).
		users.PUT("/:id/photo", anyRole, h.UploadPhoto)
		// Foto bisa dilihat semua petugas di Puskesmas yang sama.
		users.GET("/:id/photo", anyRole, h.GetPhoto)
	}
}
