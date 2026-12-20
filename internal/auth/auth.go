// Package auth menangani login pengguna dan penerbitan access token.
package auth

import (
	"GoLang/internal/audit"
	"GoLang/internal/master"
	"GoLang/pkg/middleware"
	"GoLang/pkg/response"
	"GoLang/pkg/token"
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"golang.org/x/crypto/bcrypt"
	"gorm.io/gorm"
)

var (
	// ErrInvalidCredentials sengaja tidak membedakan username salah, password salah, atau akun nonaktif.
	ErrInvalidCredentials = errors.New("username atau password salah")
	// ErrUserNotFound menandakan username tidak terdaftar.
	ErrUserNotFound = errors.New("pengguna tidak ditemukan")
)

// LoginRequest adalah DTO input login.
type LoginRequest struct {
	Username string `json:"username"`
	Password string `json:"password"`
}

// LoginResponse adalah DTO output login.
type LoginResponse struct {
	AccessToken string `json:"access_token"`
	TokenType   string `json:"token_type"`
	ExpiresAt   string `json:"expires_at"`
	Role        string `json:"role"`
	TenantID    string `json:"tenant_id"`
}

// UserRepository mendefinisikan kontrak pencarian pengguna beserta tenant-nya dan pencatatan login.
type UserRepository interface {
	FindByUsername(ctx context.Context, username string) (*master.User, error)
	RecordLogin(ctx context.Context, user *master.User) error
}

// GormUserRepository adalah implementasi GORM PostgreSQL untuk UserRepository.
type GormUserRepository struct {
	db *gorm.DB
}

// NewGormUserRepository membuat instance GormUserRepository.
func NewGormUserRepository(db *gorm.DB) *GormUserRepository {
	return &GormUserRepository{db: db}
}

// FindByUsername mengambil pengguna berdasarkan username beserta relasi Tenant.
func (r *GormUserRepository) FindByUsername(ctx context.Context, username string) (*master.User, error) {
	var user master.User
	err := r.db.WithContext(ctx).Preload("Tenant").Where("username = ?", username).First(&user).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, ErrUserNotFound
	}
	if err != nil {
		return nil, err
	}
	return &user, nil
}

// RecordLogin mencatat login berhasil ke audit trail. Pelakunya belum ada di context karena token baru dibuat.
func (r *GormUserRepository) RecordLogin(ctx context.Context, user *master.User) error {
	ctx = middleware.WithIdentity(ctx, middleware.Identity{UserID: user.ID.String(), Role: user.Role})
	return audit.Record(ctx, r.db, audit.Entry{
		TenantID: user.TenantID, Action: audit.ActionLogin, EntityType: "user", EntityID: user.ID,
		Detail: map[string]any{"username": user.Username},
	})
}

// Service mengelola logika login.
type Service struct {
	users     UserRepository
	tokens    *token.Manager
	dummyHash []byte
}

// NewService membuat instance Service.
func NewService(users UserRepository, tokens *token.Manager) (*Service, error) {
	dummyHash, err := bcrypt.GenerateFromPassword([]byte("dummy"), bcrypt.DefaultCost)
	if err != nil {
		return nil, fmt.Errorf("gagal menyiapkan hash: %w", err)
	}
	return &Service{users: users, tokens: tokens, dummyHash: dummyHash}, nil
}

// Login memeriksa kredensial serta status aktif pengguna dan tenant, lalu menerbitkan token.
func (s *Service) Login(ctx context.Context, req LoginRequest) (*LoginResponse, error) {
	user, err := s.users.FindByUsername(ctx, strings.TrimSpace(req.Username))
	if errors.Is(err, ErrUserNotFound) {
		// Tetap jalankan bcrypt agar waktu respons tidak membocorkan username yang terdaftar.
		_ = bcrypt.CompareHashAndPassword(s.dummyHash, []byte(req.Password))
		return nil, ErrInvalidCredentials
	}
	if err != nil {
		return nil, fmt.Errorf("gagal mengambil pengguna: %w", err)
	}

	if bcrypt.CompareHashAndPassword([]byte(user.PasswordHash), []byte(req.Password)) != nil {
		return nil, ErrInvalidCredentials
	}
	if !user.IsActive || user.Tenant == nil || !user.Tenant.IsActive {
		return nil, ErrInvalidCredentials
	}

	accessToken, expiresAt, err := s.tokens.Issue(user.ID, user.TenantID, user.Role)
	if err != nil {
		return nil, err
	}
	// Token tidak diberikan jika login tidak bisa dicatat.
	if err := s.users.RecordLogin(ctx, user); err != nil {
		return nil, err
	}
	return &LoginResponse{
		AccessToken: accessToken,
		TokenType:   "Bearer",
		ExpiresAt:   expiresAt.UTC().Format(time.RFC3339),
		Role:        user.Role,
		TenantID:    user.TenantID.String(),
	}, nil
}

// Handler menyediakan endpoint HTTP login.
type Handler struct {
	svc *Service
}

// NewHandler membuat instance Handler.
func NewHandler(svc *Service) *Handler {
	return &Handler{svc: svc}
}

// Login menangani POST /api/v1/auth/login.
func (h *Handler) Login(c *gin.Context) {
	var req LoginRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Error(c, http.StatusBadRequest, "format JSON tidak valid", nil)
		return
	}
	if strings.TrimSpace(req.Username) == "" || req.Password == "" {
		response.Error(c, http.StatusBadRequest, "username dan password wajib diisi", nil)
		return
	}

	res, err := h.svc.Login(c.Request.Context(), req)
	if errors.Is(err, ErrInvalidCredentials) {
		response.Error(c, http.StatusUnauthorized, err.Error(), nil)
		return
	}
	if err != nil {
		middleware.LogError(c.Request.Context(), "http_error", err)
		response.Error(c, http.StatusInternalServerError, "terjadi kesalahan pada server", nil)
		return
	}

	c.Header("Cache-Control", "no-store")
	response.OK(c, "login berhasil", res)
}
