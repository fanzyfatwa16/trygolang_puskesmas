package main

import (
	"GoLang/internal/auth"
	"GoLang/internal/master"
	"GoLang/pkg/database"
	"GoLang/pkg/middleware"
	"GoLang/pkg/response"
	"GoLang/pkg/token"
	"context"
	"log"
	"net/http"
	"os"
	"time"

	"github.com/gin-gonic/gin"
)

// accessTokenTTL adalah masa berlaku token, kira-kira satu shift kerja.
const accessTokenTTL = 8 * time.Hour

func main() {
	db, err := database.ConnectPostgresFromEnv()
	if err != nil {
		log.Fatalf("koneksi PostgreSQL gagal: %v\nPastikan PostgreSQL berjalan (mis. 'docker compose up -d') dan konfigurasi .env sesuai.", err)
	}

	if os.Getenv("APP_ENV") == "production" {
		gin.SetMode(gin.ReleaseMode)
	}

	port := os.Getenv("PORT")
	if port == "" {
		port = "8080"
	}

	tokens, err := token.NewManager(os.Getenv("JWT_SECRET"), accessTokenTTL)
	if err != nil {
		log.Fatalf("konfigurasi autentikasi tidak valid: %v", err)
	}
	authSvc, err := auth.NewService(auth.NewGormUserRepository(db), tokens)
	if err != nil {
		log.Fatalf("gagal menyiapkan autentikasi: %v", err)
	}

	tenantRepo := master.NewGormTenantRepository(db)
	patientRepo := master.NewGormPatientRepository(db)
	clinicRepo := master.NewGormClinicRepository(db)
	doctorRepo := master.NewGormDoctorRepository(db)

	masterSvc := master.NewService(tenantRepo, patientRepo, clinicRepo, doctorRepo)
	dbPing := func(ctx context.Context) error {
		sqlDB, err := db.DB()
		if err != nil {
			return err
		}
		return sqlDB.PingContext(ctx)
	}

	router := NewRouter(masterSvc, authSvc, tokens, dbPing)

	log.Printf("puskesmas-api listening on :%s", port)
	if err := router.Run(":" + port); err != nil {
		log.Fatalf("gagal menjalankan server: %v", err)
	}
}

// NewRouter membangun Gin engine dengan middleware standar dan rute /api/v1.
func NewRouter(
	masterSvc *master.Service,
	authSvc *auth.Service,
	tokens *token.Manager,
	dbPing func(ctx context.Context) error,
) *gin.Engine {
	r := gin.New()
	r.Use(gin.Recovery())
	r.Use(middleware.CorrelationID())
	r.Use(middleware.RequestLogger())

	v1 := r.Group("/api/v1")
	{
		v1.GET("/health", func(c *gin.Context) {
			dbStatus := "UP"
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
				"database": dbStatus,
			})
		})

		v1.POST("/auth/login", auth.NewHandler(authSvc).Login)

		// Semua rute di bawah ini wajib memakai token.
		protected := v1.Group("", middleware.RequireAuth(tokens))
		master.NewHandler(masterSvc).RegisterRoutes(protected)
	}

	return r
}
