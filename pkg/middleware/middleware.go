package middleware

import (
	"GoLang/pkg/response"
	"GoLang/pkg/token"
	"context"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"io"
	"net/http"
	"regexp"
	"runtime/debug"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"go.uber.org/zap"
)

const (
	// ContextCorrelationID adalah key context Gin untuk correlation ID request.
	ContextCorrelationID = "correlation_id"
	// ContextTenantID adalah key context Gin untuk ID tenant aktif.
	ContextTenantID = "tenant_id"
	// HeaderCorrelationID adalah header HTTP untuk meneruskan correlation ID.
	HeaderCorrelationID = "X-Correlation-ID"
	// HeaderTenantID bersifat opsional dan hanya dicocokkan dengan tenant di token.
	HeaderTenantID = "X-Tenant-ID"
	// ContextUserID adalah key context Gin untuk ID pengguna yang sudah login.
	ContextUserID = "user_id"
	// ContextRole adalah key context Gin untuk role pengguna yang sudah login.
	ContextRole = "role"
)

// correlationFormat membatasi ID dari client agar aman ditulis ke log dan diteruskan lewat gRPC.
var correlationFormat = regexp.MustCompile(`^[A-Za-z0-9._-]{1,64}$`)

// CorrelationID memastikan setiap request memiliki X-Correlation-ID di header dan context.
func CorrelationID() gin.HandlerFunc {
	return func(c *gin.Context) {
		id := strings.TrimSpace(c.GetHeader(HeaderCorrelationID))
		if !correlationFormat.MatchString(id) {
			id = generateCorrelationID()
		}
		c.Set(ContextCorrelationID, id)
		c.Header(HeaderCorrelationID, id)
		// Disimpan juga di context request agar bisa diteruskan ke service lain.
		c.Request = c.Request.WithContext(WithCorrelationID(c.Request.Context(), id))
		c.Next()
	}
}

// RequireAuth menolak request tanpa Bearer token yang valid. Tenant, pengguna, dan role
// hanya diambil dari token terverifikasi. X-Tenant-ID boleh dikirim, tetapi harus sama dengan
// tenant di token; jika berbeda ditolak 403 (mitigasi API1:2023 BOLA lintas Puskesmas).
func RequireAuth(tokens *token.Manager) gin.HandlerFunc {
	return func(c *gin.Context) {
		scheme, raw, _ := strings.Cut(c.GetHeader("Authorization"), " ")
		claims, err := tokens.Verify(strings.TrimSpace(raw))
		if !strings.EqualFold(scheme, "Bearer") || err != nil {
			c.Header("WWW-Authenticate", "Bearer")
			response.Error(c, http.StatusUnauthorized, "autentikasi diperlukan", token.ErrInvalidToken.Error())
			c.Abort()
			return
		}
		if h := strings.TrimSpace(c.GetHeader(HeaderTenantID)); h != "" && !strings.EqualFold(h, claims.TenantID) {
			response.Error(c, http.StatusForbidden, "akses lintas Puskesmas ditolak", nil)
			c.Abort()
			return
		}
		c.Set(ContextTenantID, claims.TenantID)
		c.Set(ContextUserID, claims.Subject)
		c.Set(ContextRole, claims.Role)
		// Disimpan juga di context request untuk audit trail dan diteruskan ke service lain.
		c.Request = c.Request.WithContext(WithIdentity(c.Request.Context(), Identity{UserID: claims.Subject, Role: claims.Role}))
		c.Next()
	}
}

// RequestLogger mencatat setiap request sebagai JSON. Yang dicatat hanya path tanpa query string, dan
// header maupun body tidak pernah ikut, agar token, password, dan data pasien tidak bocor ke log.
func RequestLogger() gin.HandlerFunc {
	return func(c *gin.Context) {
		start := time.Now()
		c.Next()

		status := c.Writer.Status()
		level := zap.InfoLevel
		switch {
		case status >= http.StatusInternalServerError:
			level = zap.ErrorLevel
		case status >= http.StatusBadRequest:
			level = zap.WarnLevel
		}
		zap.L().Log(level, "http_request",
			zap.String("method", c.Request.Method),
			zap.String("path", c.Request.URL.Path),
			zap.Int("status", status),
			zap.Duration("latency", time.Since(start)),
			zap.String("tenant_id", GetTenantID(c)),
			zap.String("user_id", c.GetString(ContextUserID)),
			zap.String("role", c.GetString(ContextRole)),
			zap.String("correlation_id", GetCorrelationID(c)),
		)
	}
}

// Recovery mengubah panic menjadi 500 dan mencatat detailnya di log server saja.
func Recovery() gin.HandlerFunc {
	return gin.CustomRecoveryWithWriter(io.Discard, func(c *gin.Context, r any) {
		LogError(c.Request.Context(), "panic", fmt.Errorf("%v", r), zap.ByteString("stack", debug.Stack()))
		response.Error(c, http.StatusInternalServerError, "terjadi kesalahan pada server", nil)
		c.Abort()
	})
}

// LogError mencatat detail error beserta correlation ID agar bisa dicocokkan dengan request-nya.
func LogError(ctx context.Context, msg string, err error, fields ...zap.Field) {
	zap.L().Error(msg, append(fields, zap.Error(err), zap.String("correlation_id", CorrelationIDFromContext(ctx)))...)
}

// GetTenantID mengambil ID tenant dari context Gin.
func GetTenantID(c *gin.Context) string {
	if v, ok := c.Get(ContextTenantID); ok {
		if s, ok := v.(string); ok {
			return s
		}
	}
	return ""
}

// GetCorrelationID mengambil correlation ID dari context Gin.
func GetCorrelationID(c *gin.Context) string {
	if v, ok := c.Get(ContextCorrelationID); ok {
		if s, ok := v.(string); ok {
			return s
		}
	}
	return ""
}

// correlationKey adalah key context Go (bukan Gin) untuk correlation ID.
type correlationKey struct{}

// WithCorrelationID menyimpan correlation ID ke context.
func WithCorrelationID(ctx context.Context, id string) context.Context {
	return context.WithValue(ctx, correlationKey{}, id)
}

// CorrelationIDFromContext mengambil correlation ID dari context request untuk diteruskan ke service lain.
func CorrelationIDFromContext(ctx context.Context) string {
	id, _ := ctx.Value(correlationKey{}).(string)
	return id
}

// Identity adalah pengguna yang menjalankan request.
type Identity struct {
	UserID string
	Role   string
}

// identityKey adalah key context Go (bukan Gin) untuk identitas pengguna.
type identityKey struct{}

// WithIdentity menyimpan identitas pengguna yang sudah terverifikasi ke context.
func WithIdentity(ctx context.Context, id Identity) context.Context {
	return context.WithValue(ctx, identityKey{}, id)
}

// IdentityFromContext mengambil identitas pengguna; kosong jika belum login.
func IdentityFromContext(ctx context.Context) Identity {
	id, _ := ctx.Value(identityKey{}).(Identity)
	return id
}

func generateCorrelationID() string {
	buf := make([]byte, 8)
	if _, err := rand.Read(buf); err != nil {
		return fmt.Sprintf("req-%d", time.Now().UnixNano())
	}
	return hex.EncodeToString(buf)
}

// localOrigin hanya mencocokkan halaman yang dibuka dari komputer sendiri.
var localOrigin = regexp.MustCompile(`^http://(localhost|127\.0\.0\.1):[0-9]{1,5}$`)

// DevCORS mengizinkan Swagger UI di satu port (misalnya 8081) memanggil service di port lain
// (8082, 8083). Hanya untuk development dan hanya untuk alamat localhost; jangan dipakai di production.
func DevCORS() gin.HandlerFunc {
	return func(c *gin.Context) {
		if origin := c.GetHeader("Origin"); localOrigin.MatchString(origin) {
			h := c.Writer.Header()
			h.Set("Access-Control-Allow-Origin", origin)
			h.Add("Vary", "Origin")
			h.Set("Access-Control-Allow-Methods", "GET, POST, PUT, OPTIONS")
			h.Set("Access-Control-Allow-Headers", "Authorization, Content-Type, X-Tenant-ID, X-Correlation-ID")
			h.Set("Access-Control-Expose-Headers", HeaderCorrelationID)
			h.Set("Access-Control-Max-Age", "600")
			if c.Request.Method == http.MethodOptions {
				c.AbortWithStatus(http.StatusNoContent)
				return
			}
		}
		c.Next()
	}
}
