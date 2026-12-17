// Package testdb menyediakan database PostgreSQL sementara untuk test.
package testdb

import (
	"GoLang/pkg/database"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/stdlib"
	"github.com/joho/godotenv"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

// Open membuat schema PostgreSQL sementara, menjalankan file migrasi yang diminta secara berurutan, lalu menghapusnya setelah
// test selesai. Data asli di schema public tidak disentuh. Test dilewati jika database tidak aktif.
func Open(t *testing.T, migrations ...string) *gorm.DB {
	t.Helper()
	if testing.Short() {
		t.Skip("mode -short: test database dilewati")
	}
	_ = godotenv.Load("../../.env")
	if os.Getenv("APP_ENV") == "production" {
		t.Skip("test database tidak dijalankan di production")
	}
	cfg, err := pgx.ParseConfig(database.BuildDSNFromEnv())
	if err != nil {
		t.Skip("konfigurasi database tidak valid")
	}
	cfg.ConnectTimeout = 3 * time.Second

	admin := stdlib.OpenDB(*cfg)
	t.Cleanup(func() { _ = admin.Close() })
	if err := admin.Ping(); err != nil {
		if os.Getenv("CI") != "" {
			t.Fatal("PostgreSQL wajib aktif di CI") // jangan sampai test database terlewat diam-diam
		}
		t.Skip("PostgreSQL tidak aktif, test database dilewati")
	}
	schema := "test_tmp_" + strings.ReplaceAll(uuid.NewString(), "-", "")
	if _, err := admin.Exec("CREATE SCHEMA " + schema); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if _, err := admin.Exec("DROP SCHEMA " + schema + " CASCADE"); err != nil {
			t.Errorf("gagal menghapus schema test %s: %v", schema, err)
		}
	})

	testCfg := cfg.Copy()
	testCfg.RuntimeParams["search_path"] = schema
	conn := stdlib.OpenDB(*testCfg)
	t.Cleanup(func() { _ = conn.Close() })
	db, err := gorm.Open(postgres.New(postgres.Config{Conn: conn}), &gorm.Config{Logger: logger.Discard})
	if err != nil {
		t.Fatal(err)
	}
	for _, file := range migrations {
		sql, err := os.ReadFile("../../migrations/" + file)
		if err != nil {
			t.Fatal(err)
		}
		if err := db.Exec(string(sql)).Error; err != nil {
			t.Fatalf("migrasi %s: %v", file, err)
		}
	}
	return db
}
