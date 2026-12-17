package main

import (
	"GoLang/internal/app"
	"GoLang/internal/audit"
	"GoLang/internal/auth"
	"GoLang/internal/master"
	"GoLang/internal/medical"
	"GoLang/internal/visit"
	"GoLang/pkg/middleware"
	"GoLang/pkg/token"
	"context"

	"github.com/gin-gonic/gin"
)

// NewRouter merangkai semua modul dalam satu program. Antar-modul dipanggil langsung, tanpa HTTP.
func NewRouter(
	masterSvc *master.Service,
	visitSvc *visit.Service,
	medicalSvc *medical.Service,
	authSvc *auth.Service,
	auditRepo *audit.Repository,
	tokens *token.Manager,
	dbPing func(ctx context.Context) error,
) *gin.Engine {
	r, v1 := app.NewEngine("puskesmas-api", dbPing)

	// Rute publik, bisa diakses tanpa token.
	auth.NewHandler(authSvc).RegisterRoutes(v1)

	// Semua rute di bawah ini wajib memakai token.
	protected := v1.Group("", middleware.RequireAuth(tokens))
	master.NewHandler(masterSvc).RegisterRoutes(protected)
	visit.NewHandler(visitSvc).RegisterRoutes(protected)
	medical.NewHandler(medicalSvc).RegisterRoutes(protected)
	audit.NewHandler(auditRepo).RegisterRoutes(protected)

	return r
}
