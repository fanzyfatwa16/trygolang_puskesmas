// Package token menerbitkan dan memverifikasi access token JWT.
package token

import (
	"errors"
	"fmt"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"
)

const (
	// MinSecretLength adalah panjang minimum secret HS256 dalam byte.
	MinSecretLength = 32
	issuer          = "puskesmas-api"
)

var (
	// ErrWeakSecret menandakan JWT_SECRET kosong atau terlalu pendek.
	ErrWeakSecret = fmt.Errorf("JWT_SECRET wajib diisi minimal %d karakter", MinSecretLength)
	// ErrInvalidToken menandakan token rusak, kedaluwarsa, atau tanda tangannya salah.
	ErrInvalidToken = errors.New("token tidak valid atau kedaluwarsa")
)

// Claims adalah identitas pengguna yang dibawa oleh token. Subject berisi ID pengguna.
type Claims struct {
	TenantID string `json:"tenant_id"`
	Role     string `json:"role"`
	jwt.RegisteredClaims
}

// Manager menerbitkan dan memverifikasi token dengan satu secret.
type Manager struct {
	secret []byte
	ttl    time.Duration
}

// NewManager membuat Manager dan menolak secret yang terlalu pendek.
func NewManager(secret string, ttl time.Duration) (*Manager, error) {
	if len(secret) < MinSecretLength {
		return nil, ErrWeakSecret
	}
	return &Manager{secret: []byte(secret), ttl: ttl}, nil
}

// Issue menerbitkan token untuk pengguna beserta waktu kedaluwarsanya.
func (m *Manager) Issue(userID, tenantID uuid.UUID, role string) (string, time.Time, error) {
	now := time.Now()
	expiresAt := now.Add(m.ttl)
	signed, err := jwt.NewWithClaims(jwt.SigningMethodHS256, Claims{
		TenantID: tenantID.String(),
		Role:     role,
		RegisteredClaims: jwt.RegisteredClaims{
			Issuer:    issuer,
			Subject:   userID.String(),
			IssuedAt:  jwt.NewNumericDate(now),
			ExpiresAt: jwt.NewNumericDate(expiresAt),
		},
	}).SignedString(m.secret)
	if err != nil {
		return "", time.Time{}, fmt.Errorf("gagal menandatangani token: %w", err)
	}
	return signed, expiresAt, nil
}

// Verify memeriksa algoritma, tanda tangan, penerbit, masa berlaku, dan format ID di dalam token.
func (m *Manager) Verify(raw string) (*Claims, error) {
	claims := &Claims{}
	_, err := jwt.ParseWithClaims(raw, claims,
		func(*jwt.Token) (interface{}, error) { return m.secret, nil },
		jwt.WithValidMethods([]string{jwt.SigningMethodHS256.Alg()}),
		jwt.WithIssuer(issuer),
		jwt.WithExpirationRequired(),
	)
	if err != nil {
		return nil, ErrInvalidToken
	}
	if uuid.Validate(claims.Subject) != nil || uuid.Validate(claims.TenantID) != nil {
		return nil, ErrInvalidToken
	}
	return claims, nil
}
