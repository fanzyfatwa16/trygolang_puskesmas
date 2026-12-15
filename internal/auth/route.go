package auth

import "github.com/gin-gonic/gin"

// RegisterRoutes mendaftarkan rute autentikasi pada group /api/v1. Rute ini publik (tanpa token).
func (h *Handler) RegisterRoutes(rg *gin.RouterGroup) {
	authGroup := rg.Group("/auth")
	{
		authGroup.POST("/login", h.Login)
	}
}
