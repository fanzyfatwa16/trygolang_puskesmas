package user

import (
	"GoLang/internal/master"
	"GoLang/pkg/middleware"
	"GoLang/pkg/storage"
	"GoLang/pkg/validator"
	"context"
	"errors"
	"fmt"
	"io"
	"regexp"
	"strings"
	"time"

	"github.com/google/uuid"
	"go.uber.org/zap"
	"golang.org/x/crypto/bcrypt"
)

var (
	ErrUserNotFound       = errors.New("pengguna tidak ditemukan")
	ErrDuplicateUser      = errors.New("username atau email sudah dipakai")
	ErrInvalidUsername    = errors.New("username hanya boleh huruf kecil, angka, titik, dan garis bawah (3-40 karakter)")
	ErrPhotoForbidden     = errors.New("hanya ADMIN atau pemilik akun yang boleh mengganti foto")
	ErrPhotoNotFound      = errors.New("pengguna belum mengunggah foto")
	ErrInvalidPhoto       = errors.New("foto harus berupa gambar JPG atau PNG yang valid")
	ErrPhotoDimension     = fmt.Errorf("lebar dan tinggi foto maksimal %d piksel", maxPhotoSide)
	ErrPhotoTooLarge      = fmt.Errorf("ukuran foto maksimal %d MB", MaxPhotoBytes>>20)
	ErrStorageUnavailable = errors.New("penyimpanan foto sedang tidak tersedia, coba lagi")
)

var usernameFormat = regexp.MustCompile(`^[a-z0-9_.]{3,40}$`)

// storageTimeout mencegah request menggantung jika MinIO lambat atau mati.
const storageTimeout = 10 * time.Second

// Service berisi aturan bisnis akun dan foto.
type Service struct {
	repo  *Repository
	store storage.Storage // nil jika MinIO tidak dikonfigurasi
}

// NewService membuat instance Service.
func NewService(repo *Repository, store storage.Storage) *Service {
	return &Service{repo: repo, store: store}
}

// Create membuat akun baru di tenant milik ADMIN yang membuatnya.
func (s *Service) Create(ctx context.Context, tenantID string, req CreateUserRequest) (*master.User, error) {
	tid, err := validator.ValidateUUID(tenantID)
	if err != nil {
		return nil, err
	}
	username := strings.ToLower(strings.TrimSpace(req.Username))
	if !usernameFormat.MatchString(username) {
		return nil, ErrInvalidUsername
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(req.Password), bcrypt.DefaultCost)
	if err != nil {
		return nil, fmt.Errorf("gagal mengamankan password: %w", err)
	}
	u := &master.User{
		ID: uuid.New(), TenantID: tid, Username: username, Email: strings.ToLower(strings.TrimSpace(req.Email)),
		PasswordHash: string(hash), Role: req.Role, IsActive: true,
	}
	if err := s.repo.Create(ctx, u); err != nil {
		return nil, err
	}
	return u, nil
}

// List mengambil daftar akun satu tenant.
func (s *Service) List(ctx context.Context, tenantID string, page, limit int) ([]master.User, int64, error) {
	tid, err := validator.ValidateUUID(tenantID)
	if err != nil {
		return nil, 0, err
	}
	return s.repo.List(ctx, tid, page, limit)
}

// Get mengambil satu akun di tenant yang sama.
func (s *Service) Get(ctx context.Context, tenantID, userID string) (*master.User, error) {
	tid, err := validator.ValidateUUID(tenantID)
	if err != nil {
		return nil, err
	}
	id, err := validator.ValidateUUID(userID)
	if err != nil {
		return nil, err
	}
	return s.repo.FindByID(ctx, tid, id)
}

// CanChangePhoto: ADMIN boleh mengganti foto siapa pun di tenant-nya, role lain hanya fotonya sendiri.
func CanChangePhoto(actor middleware.Identity, userID string) bool {
	return actor.Role == middleware.RoleAdmin || strings.EqualFold(actor.UserID, userID)
}

// UploadPhoto memeriksa foto, menyimpannya ke MinIO, lalu mencatat lokasinya di database.
func (s *Service) UploadPhoto(ctx context.Context, tenantID, userID string, data []byte) (*master.User, error) {
	if !CanChangePhoto(middleware.IdentityFromContext(ctx), userID) {
		return nil, ErrPhotoForbidden
	}
	u, err := s.Get(ctx, tenantID, userID)
	if err != nil {
		return nil, err
	}
	if len(data) > MaxPhotoBytes {
		return nil, ErrPhotoTooLarge
	}
	clean, contentType, ext, err := processPhoto(data)
	if err != nil {
		return nil, err
	}
	if s.store == nil {
		return nil, ErrStorageUnavailable
	}

	// Nama file dibuat server dan dikelompokkan per tenant, tidak memakai nama file dari client.
	key := fmt.Sprintf("tenants/%s/users/%s/%s.%s", u.TenantID, u.ID, uuid.NewString(), ext)
	putCtx, cancel := context.WithTimeout(ctx, storageTimeout)
	defer cancel()
	if err := s.store.Put(putCtx, key, clean, contentType); err != nil {
		middleware.LogError(ctx, "storage_put_failed", err)
		return nil, ErrStorageUnavailable
	}
	if err := s.repo.SetPhoto(ctx, u, key, len(clean), contentType); err != nil {
		s.remove(ctx, key) // database gagal: file yang baru diunggah dibuang lagi
		return nil, err
	}

	old := u.PhotoKey
	u.PhotoKey = &key
	if old != nil {
		s.remove(ctx, *old)
	}
	return u, nil
}

// GetPhoto mengambil foto akun di tenant yang sama. Body wajib ditutup oleh pemanggil.
func (s *Service) GetPhoto(ctx context.Context, tenantID, userID string) (*storage.Object, error) {
	u, err := s.Get(ctx, tenantID, userID)
	if err != nil {
		return nil, err
	}
	if u.PhotoKey == nil {
		return nil, ErrPhotoNotFound
	}
	if s.store == nil {
		return nil, ErrStorageUnavailable
	}
	getCtx, cancel := context.WithTimeout(ctx, storageTimeout)
	obj, err := s.store.Get(getCtx, *u.PhotoKey)
	if err != nil {
		cancel()
		if errors.Is(err, storage.ErrNotFound) {
			return nil, ErrPhotoNotFound
		}
		middleware.LogError(ctx, "storage_get_failed", err)
		return nil, ErrStorageUnavailable
	}
	obj.Body = cancelOnClose{obj.Body, cancel}
	return obj, nil
}

// remove menghapus file lama. Kegagalannya cukup dicatat karena data utama sudah benar.
func (s *Service) remove(ctx context.Context, key string) {
	rmCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), storageTimeout)
	defer cancel()
	if err := s.store.Remove(rmCtx, key); err != nil {
		middleware.LogError(ctx, "storage_remove_failed", err, zap.String("key", key))
	}
}

// cancelOnClose membatalkan timeout setelah foto selesai dikirim ke client.
type cancelOnClose struct {
	body   io.ReadCloser
	cancel context.CancelFunc
}

func (c cancelOnClose) Read(p []byte) (int, error) { return c.body.Read(p) }

func (c cancelOnClose) Close() error {
	defer c.cancel()
	return c.body.Close()
}
