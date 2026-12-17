package main

import (
	"GoLang/internal/app"
	"GoLang/internal/audit"
	"GoLang/internal/auth"
	"GoLang/internal/medical"
	"GoLang/internal/visit"
	"GoLang/pkg/database"
	"GoLang/pkg/logger"
	"GoLang/pkg/token"
	"os"

	"github.com/gin-gonic/gin"
	"go.uber.org/zap"
)

func main() {
	logger.Setup("puskesmas-api")
	db, err := database.ConnectPostgresFromEnv()
	if err != nil {
		zap.L().Fatal("koneksi PostgreSQL gagal, pastikan PostgreSQL berjalan dan .env sesuai", zap.Error(err))
	}

	gin.SetMode(gin.ReleaseMode) // mode debug Gin mencetak teks biasa, bukan JSON

	port := os.Getenv("PORT")
	if port == "" {
		port = "8080"
	}

	tokens, err := token.NewManager(os.Getenv("JWT_SECRET"), app.AccessTokenTTL)
	if err != nil {
		zap.L().Fatal("konfigurasi autentikasi tidak valid", zap.Error(err))
	}
	authSvc, err := auth.NewService(auth.NewGormUserRepository(db), tokens)
	if err != nil {
		zap.L().Fatal("gagal menyiapkan autentikasi", zap.Error(err))
	}

	masterSvc := app.NewMasterService(db)
	// masterSvc memenuhi kontrak visit.MasterReader, sehingga visit tidak perlu meng-import master.
	visitSvc := visit.NewService(visit.NewGormRepository(db), masterSvc)
	medicalSvc := medical.NewService(medical.NewGormRepository(db), visitSvc)

	router := NewRouter(masterSvc, visitSvc, medicalSvc, authSvc, audit.NewRepository(db), tokens, app.PingDB(db))

	zap.L().Info("http_listening", zap.String("port", port))
	if err := router.Run(":" + port); err != nil {
		zap.L().Fatal("gagal menjalankan HTTP", zap.Error(err))
	}
}
