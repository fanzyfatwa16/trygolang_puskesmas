// Package audit mencatat aksi kritis pengguna ke tabel audit_logs yang hanya bisa ditambah.
package audit

import (
	"GoLang/pkg/middleware"
	"GoLang/pkg/validator"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

// Aksi yang wajib dicatat.
const (
	ActionLogin              = "LOGIN"
	ActionCreatePatient      = "CREATE_PATIENT"
	ActionUpdatePatient      = "UPDATE_PATIENT"
	ActionCreateVisit        = "CREATE_VISIT"
	ActionCreateDiagnosis    = "CREATE_DIAGNOSIS"
	ActionCreatePrescription = "CREATE_PRESCRIPTION"
	ActionCreateUser         = "CREATE_USER"
	ActionUploadUserPhoto    = "UPLOAD_USER_PHOTO"
	ActionSendSatusehat      = "SEND_SATUSEHAT"
	ActionImportPatients     = "IMPORT_PATIENTS"
	ActionExportVisitReport  = "EXPORT_VISIT_REPORT"
)

// ErrNoActor menandakan aksi dijalankan tanpa identitas pengguna, sehingga tidak boleh disimpan.
var ErrNoActor = errors.New("identitas pengguna tidak tersedia untuk audit")

// Entry adalah satu aksi yang akan dicatat. Pelaku dan correlation ID diambil dari context.
type Entry struct {
	TenantID   uuid.UUID
	Action     string
	EntityType string
	EntityID   uuid.UUID
	Detail     map[string]any // jangan diisi keluhan, anamnesis, atau diagnosis pasien
}

// Log merepresentasikan satu baris audit_logs.
type Log struct {
	ID            uuid.UUID       `gorm:"type:uuid;default:gen_random_uuid();primaryKey"`
	TenantID      uuid.UUID       `gorm:"type:uuid;not null"`
	ActorID       uuid.UUID       `gorm:"type:uuid;not null"`
	ActorRole     string          `gorm:"type:varchar(30);not null"`
	Action        string          `gorm:"type:varchar(50);not null"`
	EntityType    string          `gorm:"type:varchar(50);not null"`
	EntityID      uuid.UUID       `gorm:"type:uuid;not null"`
	Detail        json.RawMessage `gorm:"type:jsonb;not null"`
	CorrelationID string          `gorm:"type:varchar(64);not null"`
	CreatedAt     time.Time
}

// TableName menetapkan nama tabel audit.
func (Log) TableName() string { return "audit_logs" }

// Record menulis catatan audit memakai tx milik aksi yang dicatat, sehingga keduanya tersimpan
// bersama atau batal bersama.
func Record(ctx context.Context, tx *gorm.DB, e Entry) error {
	actor := middleware.IdentityFromContext(ctx)
	actorID, err := uuid.Parse(actor.UserID)
	if err != nil || actor.Role == "" {
		return ErrNoActor
	}
	detail, err := json.Marshal(sanitize(e.Detail))
	if err != nil {
		return fmt.Errorf("gagal menyusun detail audit: %w", err)
	}
	if err := tx.WithContext(ctx).Create(&Log{
		ID:            uuid.New(),
		TenantID:      e.TenantID,
		ActorID:       actorID,
		ActorRole:     actor.Role,
		Action:        e.Action,
		EntityType:    e.EntityType,
		EntityID:      e.EntityID,
		Detail:        detail,
		CorrelationID: middleware.CorrelationIDFromContext(ctx),
		CreatedAt:     time.Now().UTC(),
	}).Error; err != nil {
		return fmt.Errorf("gagal mencatat audit: %w", err)
	}
	return nil
}

// sanitize membuang kredensial dan isi medis, serta menyamarkan NIK dan nomor BPJS.
func sanitize(detail map[string]any) map[string]any {
	clean := make(map[string]any, len(detail))
	for key, value := range detail {
		lower := strings.ToLower(key)
		switch {
		case containsAny(lower, "password", "token", "secret", "anamnesis", "complaint", "diagnosis_notes"):
			continue
		case lower == "nik":
			clean["nik_masked"] = validator.MaskNIK(fmt.Sprint(value))
		case lower == "no_bpjs":
			clean["no_bpjs_masked"] = validator.MaskBPJS(fmt.Sprint(value))
		default:
			clean[key] = value
		}
	}
	return clean
}

func containsAny(s string, words ...string) bool {
	for _, w := range words {
		if strings.Contains(s, w) {
			return true
		}
	}
	return false
}

// Repository membaca audit_logs. Sengaja tidak punya fungsi ubah atau hapus.
type Repository struct {
	db *gorm.DB
}

// NewRepository membuat instance Repository.
func NewRepository(db *gorm.DB) *Repository {
	return &Repository{db: db}
}

// List mengambil catatan audit satu tenant dari yang terbaru. action kosong berarti semua aksi.
func (r *Repository) List(ctx context.Context, tenantID uuid.UUID, action string, page, limit int) ([]Log, int64, error) {
	query := r.db.WithContext(ctx).Model(&Log{}).Where("tenant_id = ?", tenantID)
	if action != "" {
		query = query.Where("action = ?", action)
	}
	var total int64
	if err := query.Count(&total).Error; err != nil {
		return nil, 0, err
	}
	var logs []Log
	err := query.Order("created_at DESC, id").Offset((page - 1) * limit).Limit(limit).Find(&logs).Error
	return logs, total, err
}
