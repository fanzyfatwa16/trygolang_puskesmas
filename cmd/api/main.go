package main

import (
	"GoLang/internal/app"
	"GoLang/internal/audit"
	"GoLang/internal/auth"
	"GoLang/internal/medical"
	"GoLang/internal/visit"
	"GoLang/pkg/database"
	"GoLang/pkg/token"
	"log"
	"os"

	"github.com/gin-gonic/gin"
)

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

	tokens, err := token.NewManager(os.Getenv("JWT_SECRET"), app.AccessTokenTTL)
	if err != nil {
		log.Fatalf("konfigurasi autentikasi tidak valid: %v", err)
	}
	authSvc, err := auth.NewService(auth.NewGormUserRepository(db), tokens)
	if err != nil {
		log.Fatalf("gagal menyiapkan autentikasi: %v", err)
	}

	masterSvc := app.NewMasterService(db)
	// masterSvc memenuhi kontrak visit.MasterReader, sehingga visit tidak perlu meng-import master.
	visitSvc := visit.NewService(visit.NewGormRepository(db), masterSvc)
	medicalSvc := medical.NewService(medical.NewGormRepository(db), visitSvc)

	router := NewRouter(masterSvc, visitSvc, medicalSvc, authSvc, audit.NewRepository(db), tokens, app.PingDB(db))

	log.Printf("puskesmas-api listening on :%s", port)
	if err := router.Run(":" + port); err != nil {
		log.Fatalf("gagal menjalankan server: %v", err)
	}
}
