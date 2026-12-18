package user

import (
	"GoLang/internal/audit"
	"GoLang/internal/master"
	"context"
	"errors"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgconn"
	"gorm.io/gorm"
)

// Repository menyimpan akun pengguna di PostgreSQL. Setiap query dibatasi tenant.
type Repository struct {
	db *gorm.DB
}

// NewRepository membuat instance Repository.
func NewRepository(db *gorm.DB) *Repository {
	return &Repository{db: db}
}

// Create menyimpan akun baru beserta catatan audit-nya dalam satu transaksi.
func (r *Repository) Create(ctx context.Context, u *master.User) error {
	return r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := tx.Create(u).Error; err != nil {
			var pgErr *pgconn.PgError
			if errors.As(err, &pgErr) && pgErr.Code == "23505" {
				return ErrDuplicateUser
			}
			return err
		}
		return audit.Record(ctx, tx, audit.Entry{
			TenantID: u.TenantID, Action: audit.ActionCreateUser, EntityType: "user", EntityID: u.ID,
			Detail: map[string]any{"username": u.Username, "role": u.Role},
		})
	})
}

// List mengambil akun milik satu tenant, urut username.
func (r *Repository) List(ctx context.Context, tenantID uuid.UUID, page, limit int) ([]master.User, int64, error) {
	var users []master.User
	var total int64
	q := r.db.WithContext(ctx).Model(&master.User{}).Where("tenant_id = ?", tenantID)
	if err := q.Count(&total).Error; err != nil {
		return nil, 0, err
	}
	err := q.Order("username").Offset((page - 1) * limit).Limit(limit).Find(&users).Error
	return users, total, err
}

// FindByID mengambil akun berdasarkan ID di dalam tenant yang sama.
func (r *Repository) FindByID(ctx context.Context, tenantID, id uuid.UUID) (*master.User, error) {
	var u master.User
	err := r.db.WithContext(ctx).Where("id = ? AND tenant_id = ?", id, tenantID).First(&u).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, ErrUserNotFound
	}
	return &u, err
}

// SetPhoto mengganti lokasi foto beserta catatan audit-nya dalam satu transaksi.
func (r *Repository) SetPhoto(ctx context.Context, u *master.User, key string, sizeBytes int, contentType string) error {
	return r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		res := tx.Model(&master.User{}).Where("id = ? AND tenant_id = ?", u.ID, u.TenantID).
			Updates(map[string]any{"photo_key": key, "updated_at": time.Now().UTC()})
		if res.Error != nil {
			return res.Error
		}
		if res.RowsAffected == 0 {
			return ErrUserNotFound
		}
		return audit.Record(ctx, tx, audit.Entry{
			TenantID: u.TenantID, Action: audit.ActionUploadUserPhoto, EntityType: "user", EntityID: u.ID,
			Detail: map[string]any{"size_bytes": sizeBytes, "content_type": contentType},
		})
	})
}
