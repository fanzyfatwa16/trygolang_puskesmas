package database

import (
	"fmt"
	"os"
	"time"
	// Data zona waktu ikut dibenamkan ke binary, karena image alpine tidak punya Asia/Jakarta.
	_ "time/tzdata"

	"github.com/joho/godotenv"
	"go.uber.org/zap"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

// ConnectPostgresFromEnv memuat konfigurasi .env/environment dan membuka koneksi GORM PostgreSQL.
func ConnectPostgresFromEnv() (*gorm.DB, error) {
	// Abaikan jika file .env belum ada agar variabel environment OS tetap dapat dipakai.
	_ = godotenv.Load()

	dsn := BuildDSNFromEnv()
	db, err := gorm.Open(postgres.Open(dsn), &gorm.Config{
		// Hanya query gagal dan lambat yang dicatat agar log request tetap mudah dibaca.
		Logger: newGormLogger(zapWriter{}, logger.Warn),
	})
	if err != nil {
		return nil, fmt.Errorf("gagal membuka koneksi PostgreSQL: %w", err)
	}

	sqlDB, err := db.DB()
	if err != nil {
		return nil, fmt.Errorf("gagal mengakses pool SQL database: %w", err)
	}

	sqlDB.SetMaxOpenConns(25)
	sqlDB.SetMaxIdleConns(5)
	sqlDB.SetConnMaxLifetime(5 * time.Minute)

	if err := sqlDB.Ping(); err != nil {
		return nil, fmt.Errorf("gagal ping PostgreSQL: %w", err)
	}

	return db, nil
}

// zapWriter meneruskan log GORM ke Zap.
type zapWriter struct{}

func (zapWriter) Printf(format string, args ...any) {
	zap.L().Warn("database", zap.String("detail", fmt.Sprintf(format, args...)))
}

// newGormLogger membuat logger GORM yang tidak mencatat nilai parameter query (NIK, BPJS, dll.).
func newGormLogger(w logger.Writer, level logger.LogLevel) logger.Interface {
	return logger.New(w, logger.Config{
		SlowThreshold:             200 * time.Millisecond,
		LogLevel:                  level,
		IgnoreRecordNotFoundError: true,
		ParameterizedQueries:      true,
	})
}

// BuildDSNFromEnv membentuk string DSN PostgreSQL dari DB_DSN atau variabel DB_*.
func BuildDSNFromEnv() string {
	if dsn := os.Getenv("DB_DSN"); dsn != "" {
		return dsn
	}

	host := getEnvOrDefault("DB_HOST", "localhost")
	port := getEnvOrDefault("DB_PORT", "5432")
	user := getEnvOrDefault("DB_USER", "postgres")
	password := getEnvOrDefault("DB_PASSWORD", "postgres")
	name := getEnvOrDefault("DB_NAME", "puskesmas")
	sslmode := getEnvOrDefault("DB_SSLMODE", "disable")

	return fmt.Sprintf(
		"host=%s user=%s password=%s dbname=%s port=%s sslmode=%s TimeZone=Asia/Jakarta",
		host, user, password, name, port, sslmode,
	)
}

func getEnvOrDefault(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}
