// Package app merangkai modul menjadi program yang bisa dijalankan: master-svc, visit-svc, dan medical-svc.
package app

import (
	"GoLang/internal/audit"
	"GoLang/internal/auth"
	"GoLang/internal/client"
	"GoLang/internal/master"
	"GoLang/internal/medical"
	"GoLang/internal/pb/masterv1"
	"GoLang/internal/pb/visitv1"
	"GoLang/internal/user"
	"GoLang/internal/visit"
	"GoLang/pkg/database"
	"GoLang/pkg/grpcx"
	"GoLang/pkg/logger"
	"GoLang/pkg/middleware"
	"GoLang/pkg/response"
	"GoLang/pkg/storage"
	"GoLang/pkg/token"
	"context"
	"net"
	"net/http"
	"os"
	"time"

	"github.com/gin-gonic/gin"
	"go.uber.org/zap"
	"google.golang.org/grpc"
	"gorm.io/gorm"
)

const (
	// AccessTokenTTL adalah masa berlaku token. Dibuat singkat agar token yang bocor cepat tidak berlaku.
	AccessTokenTTL = 2 * time.Hour
	// minInternalKeyLength adalah panjang minimal kunci rahasia antar-service.
	minInternalKeyLength = 32
)

// Config berisi kebutuhan bersama semua service.
type Config struct {
	DB          *gorm.DB
	Tokens      *token.Manager
	InternalKey string
	MasterAddr  string          // alamat gRPC master-svc
	VisitAddr   string          // alamat gRPC visit-svc
	Storage     storage.Storage // penyimpanan foto (MinIO), nil jika belum dikonfigurasi
}

// Service menjelaskan satu program: rute HTTP untuk pengguna dan gRPC untuk service lain.
type Service struct {
	Name        string
	PortEnv     string
	DefaultPort string
	HTTP        func(Config) (*gin.Engine, error)
	GRPC        func(Config) *grpc.Server // nil jika tidak dipanggil service lain
	GRPCAddr    func(Config) string
}

// Service yang tersedia.
var (
	MasterService  = Service{"master-svc", "MASTER_SVC_PORT", "8081", MasterRouter, MasterGRPC, func(c Config) string { return c.MasterAddr }}
	VisitService   = Service{"visit-svc", "VISIT_SVC_PORT", "8082", VisitRouter, VisitGRPC, func(c Config) string { return c.VisitAddr }}
	MedicalService = Service{Name: "medical-svc", PortEnv: "MEDICAL_SVC_PORT", DefaultPort: "8083", HTTP: MedicalRouter}
)

// Run memuat konfigurasi dari environment lalu menjalankan satu service.
func Run(s Service) {
	logger.Setup(s.Name)
	db, err := database.ConnectPostgresFromEnv()
	if err != nil {
		zap.L().Fatal("koneksi PostgreSQL gagal", zap.Error(err))
	}
	gin.SetMode(gin.ReleaseMode) // mode debug Gin mencetak teks biasa, bukan JSON
	tokens, err := token.NewManager(os.Getenv("JWT_SECRET"), AccessTokenTTL)
	if err != nil {
		zap.L().Fatal("konfigurasi autentikasi tidak valid", zap.Error(err))
	}
	key := os.Getenv("INTERNAL_SERVICE_KEY")
	if len(key) < minInternalKeyLength {
		zap.L().Fatal("INTERNAL_SERVICE_KEY di .env kosong atau terlalu pendek", zap.Int("panjang_minimal", minInternalKeyLength))
	}

	cfg := Config{
		DB:          db,
		Tokens:      tokens,
		InternalKey: key,
		MasterAddr:  envOr("MASTER_GRPC_ADDR", "localhost:9081"),
		VisitAddr:   envOr("VISIT_GRPC_ADDR", "localhost:9082"),
	}
	if s.Name == MasterService.Name {
		if cfg.Storage, err = storage.FromEnv(); err != nil {
			zap.L().Fatal("konfigurasi MinIO tidak valid", zap.Error(err))
		}
		if cfg.Storage == nil {
			zap.L().Warn("MINIO_ENDPOINT kosong, fitur foto pengguna nonaktif")
		}
	}
	router, err := s.HTTP(cfg)
	if err != nil {
		zap.L().Fatal("gagal menyiapkan service", zap.Error(err))
	}

	if s.GRPC != nil {
		addr := s.GRPCAddr(cfg)
		listener, err := net.Listen("tcp", addr)
		if err != nil {
			zap.L().Fatal("gagal membuka port gRPC", zap.String("address", addr), zap.Error(err))
		}
		zap.L().Info("grpc_listening", zap.String("address", addr))
		go func() {
			if err := s.GRPC(cfg).Serve(listener); err != nil {
				zap.L().Fatal("gagal menjalankan gRPC", zap.Error(err))
			}
		}()
	}

	port := envOr(s.PortEnv, s.DefaultPort)
	zap.L().Info("http_listening", zap.String("port", port))
	if err := router.Run(":" + port); err != nil {
		zap.L().Fatal("gagal menjalankan HTTP", zap.Error(err))
	}
}

// MasterRouter merangkai master-svc: login, akun dan foto, pasien, poli, dokter, dan audit log.
func MasterRouter(cfg Config) (*gin.Engine, error) {
	authSvc, err := auth.NewService(auth.NewGormUserRepository(cfg.DB), cfg.Tokens)
	if err != nil {
		return nil, err
	}
	r, v1 := NewEngine("master-svc", PingDB(cfg.DB))
	auth.NewHandler(authSvc).RegisterRoutes(v1)

	protected := v1.Group("", middleware.RequireAuth(cfg.Tokens))
	master.NewHandler(NewMasterService(cfg.DB)).RegisterRoutes(protected)
	user.NewHandler(user.NewService(user.NewRepository(cfg.DB), cfg.Storage)).RegisterRoutes(protected)
	audit.NewHandler(audit.NewRepository(cfg.DB)).RegisterRoutes(protected)
	return r, nil
}

// VisitRouter merangkai visit-svc: kunjungan, antrean, dan TTV. Data master ditanyakan ke master-svc.
func VisitRouter(cfg Config) (*gin.Engine, error) {
	conn, err := grpcx.Dial(cfg.MasterAddr, cfg.InternalKey)
	if err != nil {
		return nil, err
	}
	r, v1 := NewEngine("visit-svc", PingDB(cfg.DB))

	h := visit.NewHandler(visit.NewService(visit.NewGormRepository(cfg.DB), client.NewMasterClient(conn)))
	h.RegisterRoutes(v1.Group("", middleware.RequireAuth(cfg.Tokens)))
	return r, nil
}

// MedicalRouter merangkai medical-svc: diagnosis dan resep. Status kunjungan ditanyakan ke visit-svc.
func MedicalRouter(cfg Config) (*gin.Engine, error) {
	conn, err := grpcx.Dial(cfg.VisitAddr, cfg.InternalKey)
	if err != nil {
		return nil, err
	}
	r, v1 := NewEngine("medical-svc", PingDB(cfg.DB))

	h := medical.NewHandler(medical.NewService(medical.NewGormRepository(cfg.DB), client.NewVisitClient(conn)))
	h.RegisterRoutes(v1.Group("", middleware.RequireAuth(cfg.Tokens)))
	return r, nil
}

// MasterGRPC merangkai server gRPC master-svc.
func MasterGRPC(cfg Config) *grpc.Server {
	s := grpcx.NewServer(cfg.InternalKey, master.GRPCPolicy, os.Getenv("APP_ENV") != "production")
	masterv1.RegisterMasterServiceServer(s, master.NewGRPCServer(NewMasterService(cfg.DB)))
	return s
}

// VisitGRPC merangkai server gRPC visit-svc. Method-nya tidak membutuhkan data master.
func VisitGRPC(cfg Config) *grpc.Server {
	s := grpcx.NewServer(cfg.InternalKey, visit.GRPCPolicy, os.Getenv("APP_ENV") != "production")
	visitv1.RegisterVisitServiceServer(s, visit.NewGRPCServer(visit.NewService(visit.NewGormRepository(cfg.DB), nil)))
	return s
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
// Di luar production juga memasang Swagger UI (/swagger) dan CORS khusus localhost.
func NewEngine(service string, dbPing func(ctx context.Context) error) (*gin.Engine, *gin.RouterGroup) {
	r := gin.New()
	// Recovery dipasang paling dalam agar panic tetap tercatat sebagai 500 beserta correlation ID-nya.
	r.Use(middleware.CorrelationID(), middleware.RequestLogger(), middleware.Recovery())
	if os.Getenv("APP_ENV") != "production" {
		r.Use(middleware.DevCORS())
		registerDocs(r)
	}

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
