// Package app merangkai modul menjadi program yang bisa dijalankan: master-svc, visit-svc, medical-svc, dan notification-svc.
package app

import (
	"GoLang/internal/audit"
	"GoLang/internal/auth"
	"GoLang/internal/client"
	"GoLang/internal/contract"
	"GoLang/internal/integration"
	"GoLang/internal/master"
	"GoLang/internal/medical"
	"GoLang/internal/notification"
	"GoLang/internal/pb/masterv1"
	"GoLang/internal/pb/notificationv1"
	"GoLang/internal/pb/visitv1"
	"GoLang/internal/satusehat"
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
	"github.com/joho/godotenv"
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
	DB               *gorm.DB
	Tokens           *token.Manager
	InternalKey      string
	MasterAddr       string            // alamat gRPC master-svc
	VisitAddr        string            // alamat gRPC visit-svc
	Storage          storage.Storage   // penyimpanan foto (MinIO), nil jika belum dikonfigurasi
	NotificationAddr string            // alamat gRPC notification-svc
	Hub              *notification.Hub // hanya dipakai notification-svc
	Satusehat        satusehat.Sender  // client SATUSEHAT untuk medical-svc, nil jika belum dikonfigurasi
}

// Service menjelaskan satu program: rute HTTP untuk pengguna dan gRPC untuk service lain.
type Service struct {
	Name        string
	PortEnv     string
	DefaultPort string
	HTTP        func(Config) (*gin.Engine, error)
	GRPC        func(Config) *grpc.Server // nil jika tidak dipanggil service lain
	GRPCAddr    func(Config) string
	NoDatabase  bool // true jika service tidak memakai PostgreSQL
}

// Service yang tersedia.
var (
	MasterService = Service{Name: "master-svc", PortEnv: "MASTER_SVC_PORT", DefaultPort: "8081",
		HTTP: MasterRouter, GRPC: MasterGRPC, GRPCAddr: func(c Config) string { return c.MasterAddr }}
	VisitService = Service{Name: "visit-svc", PortEnv: "VISIT_SVC_PORT", DefaultPort: "8082",
		HTTP: VisitRouter, GRPC: VisitGRPC, GRPCAddr: func(c Config) string { return c.VisitAddr }}
	MedicalService      = Service{Name: "medical-svc", PortEnv: "MEDICAL_SVC_PORT", DefaultPort: "8083", HTTP: MedicalRouter}
	NotificationService = Service{Name: "notification-svc", PortEnv: "NOTIFICATION_SVC_PORT", DefaultPort: "8084",
		HTTP: NotificationRouter, GRPC: NotificationGRPC, GRPCAddr: func(c Config) string { return c.NotificationAddr }, NoDatabase: true}
)

// Run memuat konfigurasi dari environment lalu menjalankan satu service.
func Run(s Service) {
	// Muat .env di awal untuk semua service, termasuk yang tidak memakai database (notification-svc).
	// Diabaikan jika file .env tidak ada, misalnya di Docker yang memakai environment langsung.
	_ = godotenv.Load()
	logger.Setup(s.Name)
	var db *gorm.DB
	var err error
	if !s.NoDatabase {
		if db, err = database.ConnectPostgresFromEnv(); err != nil {
			zap.L().Fatal("koneksi PostgreSQL gagal", zap.Error(err))
		}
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
		DB:               db,
		Tokens:           tokens,
		InternalKey:      key,
		MasterAddr:       envOr("MASTER_GRPC_ADDR", "localhost:9081"),
		VisitAddr:        envOr("VISIT_GRPC_ADDR", "localhost:9082"),
		NotificationAddr: envOr("NOTIFICATION_GRPC_ADDR", "localhost:9084"),
	}
	if s.Name == NotificationService.Name {
		cfg.Hub = notification.NewHub() // dipakai bersama oleh HTTP (SSE) dan gRPC di proses yang sama
	}
	if s.Name == MedicalService.Name {
		if satusehatCfg, ok := integration.ConfigFromEnv(); ok {
			// Alamat di luar allowlist membuat service berhenti, bukan diam-diam memanggil alamat itu.
			client, err := integration.NewSatusehatClient(satusehatCfg)
			if err != nil {
				zap.L().Fatal("konfigurasi SATUSEHAT tidak valid", zap.Error(err))
			}
			cfg.Satusehat = client
		} else {
			zap.L().Warn("SATUSEHAT_BASE_URL kosong, pengiriman ke SATUSEHAT nonaktif (pratinjau FHIR tetap jalan)")
		}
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

	notifier, err := newNotifier(cfg)
	if err != nil {
		return nil, err
	}
	svc := visit.NewService(visit.NewGormRepository(cfg.DB), client.NewMasterClient(conn)).SetNotifier(notifier)
	h := visit.NewHandler(svc)
	h.RegisterRoutes(v1.Group("", middleware.RequireAuth(cfg.Tokens)))
	return r, nil
}

// MedicalRouter merangkai medical-svc: diagnosis, resep, serta FHIR/SATUSEHAT. Data kunjungan
// ditanyakan ke visit-svc dan data pasien/dokter ke master-svc.
func MedicalRouter(cfg Config) (*gin.Engine, error) {
	conn, err := grpcx.Dial(cfg.VisitAddr, cfg.InternalKey)
	if err != nil {
		return nil, err
	}
	masterConn, err := grpcx.Dial(cfg.MasterAddr, cfg.InternalKey)
	if err != nil {
		return nil, err
	}
	r, v1 := NewEngine("medical-svc", PingDB(cfg.DB))

	notifier, err := newNotifier(cfg)
	if err != nil {
		return nil, err
	}
	repo := medical.NewGormRepository(cfg.DB)
	visits := client.NewVisitClient(conn)
	protected := v1.Group("", middleware.RequireAuth(cfg.Tokens))
	medical.NewHandler(medical.NewService(repo, visits).SetNotifier(notifier)).RegisterRoutes(protected)
	satusehat.NewHandler(satusehat.NewService(client.NewMasterClient(masterConn), visits, repo,
		satusehat.NewGormRepository(cfg.DB), cfg.Satusehat)).RegisterRoutes(protected)
	return r, nil
}

// NotificationRouter merangkai notification-svc: stream notifikasi (SSE) untuk petugas yang login.
func NotificationRouter(cfg Config) (*gin.Engine, error) {
	r, v1 := NewEngine("notification-svc", nil)
	notification.NewHandler(cfg.Hub).RegisterRoutes(v1.Group("", middleware.RequireAuth(cfg.Tokens)))
	return r, nil
}

// NotificationGRPC merangkai server gRPC notification-svc, tempat visit-svc dan medical-svc mengirim event.
func NotificationGRPC(cfg Config) *grpc.Server {
	s := grpcx.NewServer(cfg.InternalKey, notification.GRPCPolicy, os.Getenv("APP_ENV") != "production")
	notificationv1.RegisterNotificationServiceServer(s, notification.NewGRPCServer(cfg.Hub))
	return s
}

// newNotifier menyiapkan pengirim event ke notification-svc. Tanpa alamat, notifikasi dimatikan.
func newNotifier(cfg Config) (contract.Notifier, error) {
	if cfg.NotificationAddr == "" {
		return nil, nil
	}
	conn, err := grpcx.Dial(cfg.NotificationAddr, cfg.InternalKey)
	if err != nil {
		return nil, err
	}
	return client.NewNotificationClient(conn), nil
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
	patients := master.NewGormPatientRepository(db)
	return master.NewService(
		master.NewGormTenantRepository(db),
		patients,
		master.NewGormClinicRepository(db),
		master.NewGormDoctorRepository(db),
	).SetImporter(patients).SetReportRepository(master.NewGormReportRepository(db))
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
		database := "NOT_USED" // notification-svc tidak memakai database
		if dbPing != nil {
			database = "UP"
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
			"database": database,
		})
	}
}

func envOr(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}
