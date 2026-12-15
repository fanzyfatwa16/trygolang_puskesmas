package middleware

import (
	"GoLang/pkg/response"
	"GoLang/pkg/token"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"log"
	"net/http"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
)

const (
	// ContextCorrelationID adalah key context Gin untuk correlation ID request.
	ContextCorrelationID = "correlation_id"
	// ContextTenantID adalah key context Gin untuk ID tenant aktif.
	ContextTenantID = "tenant_id"
	// HeaderCorrelationID adalah header HTTP untuk meneruskan correlation ID.
	HeaderCorrelationID = "X-Correlation-ID"
	// ContextUserID adalah key context Gin untuk ID pengguna yang sudah login.
	ContextUserID = "user_id"
	// ContextRole adalah key context Gin untuk role pengguna yang sudah login.
	ContextRole = "role"
)

// CorrelationID memastikan setiap request memiliki X-Correlation-ID di header dan context.
func CorrelationID() gin.HandlerFunc {
	return func(c *gin.Context) {
		id := strings.TrimSpace(c.GetHeader(HeaderCorrelationID))
		if id == "" {
			id = generateCorrelationID()
		}
		c.Set(ContextCorrelationID, id)
		c.Header(HeaderCorrelationID, id)
		c.Next()
	}
}

// RequireAuth menolak request tanpa Bearer token yang valid. Tenant, pengguna, dan role
// hanya diambil dari token terverifikasi, bukan dari header kiriman client.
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
		c.Set(ContextTenantID, claims.TenantID)
		c.Set(ContextUserID, claims.Subject)
		c.Set(ContextRole, claims.Role)
		c.Next()
	}
}

// RequestLogger mencatat request HTTP tanpa query string agar data sensitif di URL tidak bocor.
func RequestLogger() gin.HandlerFunc {
	return func(c *gin.Context) {
		start := time.Now()
		c.Next()

		latency := time.Since(start)
		status := c.Writer.Status()
		method := c.Request.Method
		path := c.Request.URL.Path

		log.Printf("[HTTP] %d %s %s latency=%s tenant=%s correlation_id=%s",
			status,
			method,
			path,
			latency,
			GetTenantID(c),
			GetCorrelationID(c),
		)
	}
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

func generateCorrelationID() string {
	buf := make([]byte, 8)
	if _, err := rand.Read(buf); err != nil {
		return fmt.Sprintf("req-%d", time.Now().UnixNano())
	}
	return hex.EncodeToString(buf)
}
