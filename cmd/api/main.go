package main

import (
	"GoLang/internal/auth"
	"GoLang/internal/master"
	"GoLang/internal/visit"
	"GoLang/pkg/database"
	"GoLang/pkg/token"
	"context"
	"log"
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
	// masterSvc memenuhi kontrak visit.MasterReader, sehingga visit tidak perlu meng-import master.
	visitSvc := visit.NewService(visit.NewGormRepository(db), masterSvc)
	dbPing := func(ctx context.Context) error {
		sqlDB, err := db.DB()
		if err != nil {
			return err
		}
		return sqlDB.PingContext(ctx)
	}

	router := NewRouter(masterSvc, visitSvc, authSvc, tokens, dbPing)

	log.Printf("puskesmas-api listening on :%s", port)
	if err := router.Run(":" + port); err != nil {
		log.Fatalf("gagal menjalankan server: %v", err)
	}
}
