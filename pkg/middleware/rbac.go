package middleware

import (
	"GoLang/pkg/response"
	"net/http"

	"github.com/gin-gonic/gin"
)

// Role pengguna. Nilainya harus sama dengan CHECK pada tabel users.
const (
	RoleAdmin    = "ADMIN"
	RolePetugas  = "PETUGAS"
	RolePerawat  = "PERAWAT"
	RoleDokter   = "DOKTER"
	RoleApoteker = "APOTEKER"
)

// RequireRoles membatasi rute hanya untuk role yang diizinkan (mitigasi API5:2023 BFLA).
// Dipasang setelah RequireAuth: 401 berarti belum login, 403 berarti role-nya tidak berhak.
func RequireRoles(allowed ...string) gin.HandlerFunc {
	roles := make(map[string]struct{}, len(allowed))
	for _, r := range allowed {
		roles[r] = struct{}{}
	}
	return func(c *gin.Context) {
		role := c.GetString(ContextRole)
		if role == "" {
			response.Error(c, http.StatusUnauthorized, "autentikasi diperlukan", nil)
			c.Abort()
			return
		}
		if _, ok := roles[role]; !ok {
			response.Error(c, http.StatusForbidden, "role anda tidak memiliki izin untuk aksi ini", nil)
			c.Abort()
			return
		}
		c.Next()
	}
}
