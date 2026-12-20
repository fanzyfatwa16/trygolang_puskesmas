package database

import (
	"bytes"
	"context"
	"database/sql"
	"errors"
	"log"
	"strings"
	"testing"

	"go.uber.org/zap"
	"go.uber.org/zap/zaptest/observer"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

// failingPool adalah koneksi palsu yang selalu gagal agar GORM mencatat query ke log.
type failingPool struct{ err error }

func (p failingPool) PrepareContext(context.Context, string) (*sql.Stmt, error) {
	return nil, p.err
}

func (p failingPool) ExecContext(context.Context, string, ...interface{}) (sql.Result, error) {
	return nil, p.err
}

func (p failingPool) QueryContext(context.Context, string, ...interface{}) (*sql.Rows, error) {
	return nil, p.err
}

func (p failingPool) QueryRowContext(context.Context, string, ...interface{}) *sql.Row {
	return nil
}

func runQuery(t *testing.T, level logger.LogLevel, queryErr error) string {
	t.Helper()
	var buf bytes.Buffer
	db, err := gorm.Open(postgres.New(postgres.Config{Conn: failingPool{err: queryErr}}), &gorm.Config{
		DisableAutomaticPing: true,
		Logger:               newGormLogger(log.New(&buf, "", 0), level),
	})
	if err != nil {
		t.Fatalf("gorm.Open: %v", err)
	}
	var rows []map[string]interface{}
	db.Table("patients").Where("nik = ?", "3201010101900001").Find(&rows)
	return buf.String()
}

func TestGormLoggerHidesQueryValues(t *testing.T) {
	for _, level := range []logger.LogLevel{logger.Info, logger.Warn} {
		out := runQuery(t, level, errors.New("koneksi terputus"))
		if !strings.Contains(out, "patients") {
			t.Fatalf("level %d: query seharusnya tercatat, log = %q", level, out)
		}
		if strings.Contains(out, "3201010101900001") {
			t.Fatalf("level %d: NIK bocor ke log: %q", level, out)
		}
	}
}

func TestGormLoggerIgnoresRecordNotFound(t *testing.T) {
	if out := runQuery(t, logger.Warn, gorm.ErrRecordNotFound); out != "" {
		t.Fatalf("record not found seharusnya tidak dicatat, log = %q", out)
	}
}

// Raw(...).Scan() di GORM memakai logger.Recorder yang melewati ParamsFilter, jadi nilai
// parameter tetap tertulis di SQL. zapWriter harus menyamarkannya sebelum masuk ke log.
func TestZapWriterHidesValuesOnScan(t *testing.T) {
	core, logs := observer.New(zap.DebugLevel)
	defer zap.ReplaceGlobals(zap.New(core))()

	db, err := gorm.Open(postgres.New(postgres.Config{Conn: failingPool{err: errors.New("koneksi terputus")}}), &gorm.Config{
		DisableAutomaticPing: true,
		Logger:               newGormLogger(zapWriter{}, logger.Warn),
	})
	if err != nil {
		t.Fatalf("gorm.Open: %v", err)
	}
	var niks []string
	db.Raw("INSERT INTO patients (nik, full_name) VALUES (?, ?) RETURNING nik", "3201010101900001", "Budi O'Neil").Scan(&niks)

	if logs.Len() == 0 {
		t.Fatal("query gagal seharusnya tercatat")
	}
	for _, entry := range logs.All() {
		detail := entry.ContextMap()["detail"].(string)
		if !strings.Contains(detail, "INSERT INTO patients") {
			t.Fatalf("SQL seharusnya tetap terlihat, log = %q", detail)
		}
		if strings.Contains(detail, "3201010101900001") || strings.Contains(detail, "Budi") || strings.Contains(detail, "Neil") {
			t.Fatalf("nilai parameter bocor ke log: %q", detail)
		}
	}
}

func TestRedactSQL(t *testing.T) {
	cases := map[string]string{
		`SELECT * FROM p WHERE nik = '3201'`:         `SELECT * FROM p WHERE nik = '?'`,
		`VALUES ('a','b'),('O''Neil', 3)`:            `VALUES ('?','?'),('?', 3)`,
		`SELECT 1`:                                   `SELECT 1`,
		`WHERE a = '' AND b = 'x'`:                   `WHERE a = '?' AND b = '?'`,
		`INSERT INTO "patients" ("nik") VALUES ($1)`: `INSERT INTO "patients" ("nik") VALUES ($1)`,
	}
	for in, want := range cases {
		if got := RedactSQL(in); got != want {
			t.Errorf("RedactSQL(%q) = %q, mau %q", in, got, want)
		}
	}
}
