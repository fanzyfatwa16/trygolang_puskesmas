package main

import (
	"GoLang/internal/auth"
	"GoLang/internal/master"
	"GoLang/internal/visit"
	"GoLang/pkg/middleware"
	"GoLang/pkg/response"
	"GoLang/pkg/token"
	"context"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
)

// NewRouter membangun Gin engine dengan middleware standar dan rute /api/v1.
func NewRouter(
	masterSvc *master.Service,
	visitSvc *visit.Service,
	authSvc *auth.Service,
	tokens *token.Manager,
	dbPing func(ctx context.Context) error,
) *gin.Engine {
	r := gin.New()
	r.Use(gin.Recovery())
	r.Use(middleware.CorrelationID())
	r.Use(middleware.RequestLogger())

	v1 := r.Group("/api/v1")

	// Rute publik, bisa diakses tanpa token.
	v1.GET("/health", healthCheck(dbPing))
	auth.NewHandler(authSvc).RegisterRoutes(v1)

	// Semua rute di bawah ini wajib memakai token.
	protected := v1.Group("", middleware.RequireAuth(tokens))
	master.NewHandler(masterSvc).RegisterRoutes(protected)
	visit.NewHandler(visitSvc).RegisterRoutes(protected)

	return r
}

// healthCheck menangani GET /api/v1/health, termasuk mengecek koneksi database.
func healthCheck(dbPing func(ctx context.Context) error) gin.HandlerFunc {
	return func(c *gin.Context) {
		if dbPing != nil {
			ctx, cancel := context.WithTimeout(c.Request.Context(), 2*time.Second)
			defer cancel()
			if err := dbPing(ctx); err != nil {
				response.Error(c, http.StatusServiceUnavailable, "database unavailable", nil)
				return
			}
		}

		response.OK(c, "service healthy", gin.H{
			"service":  "puskesmas-api",
			"status":   "UP",
			"database": "UP",
		})
	}
}
