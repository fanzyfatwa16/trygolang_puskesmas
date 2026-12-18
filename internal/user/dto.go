// Package user mengelola akun petugas Puskesmas dan foto profilnya.
package user

import (
	"GoLang/internal/master"
	"time"
)

// CreateUserRequest adalah DTO input pembuatan akun. Tenant tidak diterima dari body,
// selalu diambil dari token ADMIN yang membuat akun.
type CreateUserRequest struct {
	Username string `json:"username" binding:"required,min=3,max=40"`
	Email    string `json:"email" binding:"required,email,max=150"`
	Password string `json:"password" binding:"required,min=8,max=72"`
	Role     string `json:"role" binding:"required,oneof=ADMIN PETUGAS PERAWAT DOKTER APOTEKER"`
}

// UserResponse adalah DTO output akun. Password hash dan lokasi file di MinIO tidak pernah dikirim.
type UserResponse struct {
	ID        string `json:"id"`
	TenantID  string `json:"tenant_id"`
	Username  string `json:"username"`
	Email     string `json:"email"`
	Role      string `json:"role"`
	IsActive  bool   `json:"is_active"`
	PhotoURL  string `json:"photo_url,omitempty"`
	CreatedAt string `json:"created_at"`
}

// ToUserResponse memetakan model ke DTO output.
func ToUserResponse(u *master.User) UserResponse {
	resp := UserResponse{
		ID:        u.ID.String(),
		TenantID:  u.TenantID.String(),
		Username:  u.Username,
		Email:     u.Email,
		Role:      u.Role,
		IsActive:  u.IsActive,
		CreatedAt: u.CreatedAt.UTC().Format(time.RFC3339),
	}
	if u.PhotoKey != nil {
		resp.PhotoURL = "/api/v1/users/" + u.ID.String() + "/photo"
	}
	return resp
}
