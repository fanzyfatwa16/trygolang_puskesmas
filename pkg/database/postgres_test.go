package database

import (
	"bytes"
	"context"
	"database/sql"
	"errors"
	"log"
	"strings"
	"testing"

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
