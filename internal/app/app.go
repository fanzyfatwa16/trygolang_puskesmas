// Package app merangkai modul menjadi program yang bisa dijalankan: master-svc, visit-svc, dan medical-svc.
package app

import (
	"GoLang/internal/auth"
	"GoLang/internal/client"
	"GoLang/internal/master"
	"GoLang/internal/medical"
	"GoLang/internal/visit"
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
	"gorm.io/gorm"
)

const (
	// AccessTokenTTL adalah masa berlaku token, kira-kira satu shift kerja.
	AccessTokenTTL = 8 * time.Hour
	// minInternalKeyLength adalah panjang minimal kunci rahasia antar-service.
	minInternalKeyLength = 32
)

// Config berisi kebutuhan bersama semua service.
type Config struct {
	DB          *gorm.DB
	Tokens      *token.Manager
	InternalKey string
	MasterURL   string
	VisitURL    string
}

// Run memuat konfigurasi dari environment lalu menjalankan satu service.
func Run(service, portEnv, defaultPort string, build func(Config) (*gin.Engine, error)) {
	db, err := database.ConnectPostgresFromEnv()
	if err != nil {
		log.Fatalf("koneksi PostgreSQL gagal: %v", err)
	}
	if os.Getenv("APP_ENV") == "production" {
		gin.SetMode(gin.ReleaseMode)
	}
	tokens, err := token.NewManager(os.Getenv("JWT_SECRET"), AccessTokenTTL)
	if err != nil {
		log.Fatalf("konfigurasi autentikasi tidak valid: %v", err)
	}
	key := os.Getenv("INTERNAL_SERVICE_KEY")
	if len(key) < minInternalKeyLength {
		log.Fatalf("INTERNAL_SERVICE_KEY di .env wajib diisi minimal %d karakter acak", minInternalKeyLength)
	}

	router, err := build(Config{
		DB:          db,
		Tokens:      tokens,
		InternalKey: key,
		MasterURL:   envOr("MASTER_SERVICE_URL", "http://localhost:8081"),
		VisitURL:    envOr("VISIT_SERVICE_URL", "http://localhost:8082"),
	})
	if err != nil {
		log.Fatalf("gagal menyiapkan %s: %v", service, err)
	}

	port := envOr(portEnv, defaultPort)
	log.Printf("%s listening on :%s", service, port)
	if err := router.Run(":" + port); err != nil {
		log.Fatalf("gagal menjalankan %s: %v", service, err)
	}
}

// MasterRouter merangkai master-svc: login, pasien, poli, dan dokter.
func MasterRouter(cfg Config) (*gin.Engine, error) {
	authSvc, err := auth.NewService(auth.NewGormUserRepository(cfg.DB), cfg.Tokens)
	if err != nil {
		return nil, err
	}
	r, v1 := NewEngine("master-svc", PingDB(cfg.DB))
	auth.NewHandler(authSvc).RegisterRoutes(v1)

	h := master.NewHandler(NewMasterService(cfg.DB))
	h.RegisterRoutes(v1.Group("", middleware.RequireAuth(cfg.Tokens)))
	h.RegisterInternalRoutes(r.Group("/internal/v1", middleware.RequireInternalKey(cfg.InternalKey)))
	return r, nil
}

// VisitRouter merangkai visit-svc: kunjungan, antrean, dan TTV. Data master ditanyakan ke master-svc.
func VisitRouter(cfg Config) (*gin.Engine, error) {
	r, v1 := NewEngine("visit-svc", PingDB(cfg.DB))
	masterClient := client.NewMasterClient(cfg.MasterURL, cfg.InternalKey)

	h := visit.NewHandler(visit.NewService(visit.NewGormRepository(cfg.DB), masterClient))
	h.RegisterRoutes(v1.Group("", middleware.RequireAuth(cfg.Tokens)))
	h.RegisterInternalRoutes(r.Group("/internal/v1", middleware.RequireInternalKey(cfg.InternalKey)))
	return r, nil
}

// MedicalRouter merangkai medical-svc: diagnosis dan resep. Status kunjungan ditanyakan ke visit-svc.
func MedicalRouter(cfg Config) (*gin.Engine, error) {
	r, v1 := NewEngine("medical-svc", PingDB(cfg.DB))
	visitClient := client.NewVisitClient(cfg.VisitURL, cfg.InternalKey)

	h := medical.NewHandler(medical.NewService(medical.NewGormRepository(cfg.DB), visitClient))
	h.RegisterRoutes(v1.Group("", middleware.RequireAuth(cfg.Tokens)))
	return r, nil
}

// NewMasterService merangkai service master beserta seluruh repository-nya.
func NewMasterService(db *gorm.DB) *master.Service {
	return master.NewService(
		master.NewGormTenantRepository(db),
		master.NewGormPatientRepository(db),
		master.NewGormClinicRepository(db),
		master.NewGormDoctorRepository(db),
	)
}

// NewEngine membuat Gin engine dengan middleware standar, group /api/v1, dan rute health.
func NewEngine(service string, dbPing func(ctx context.Context) error) (*gin.Engine, *gin.RouterGroup) {
	r := gin.New()
	r.Use(gin.Recovery())
	r.Use(middleware.CorrelationID())
	r.Use(middleware.RequestLogger())

	v1 := r.Group("/api/v1")
	v1.GET("/health", healthCheck(service, dbPing))
	return r, v1
}

// PingDB membuat fungsi pengecekan koneksi database untuk rute health.
func PingDB(db *gorm.DB) func(ctx context.Context) error {
	return func(ctx context.Context) error {
		sqlDB, err := db.DB()
		if err != nil {
			return err
		}
		return sqlDB.PingContext(ctx)
	}
}

// healthCheck menangani GET /api/v1/health, termasuk mengecek koneksi database.
func healthCheck(service string, dbPing func(ctx context.Context) error) gin.HandlerFunc {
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
			"service":  service,
			"status":   "UP",
			"database": "UP",
		})
	}
}

func envOr(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}
