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
	// ContextCorrelationID is the Gin context key storing the request correlation ID.
	ContextCorrelationID = "correlation_id"
	// ContextTenantID is the Gin context key storing the active tenant ID.
	ContextTenantID = "tenant_id"
	// HeaderCorrelationID is the HTTP header used to propagate correlation IDs.
	HeaderCorrelationID = "X-Correlation-ID"
	// ContextUserID is the Gin context key storing the authenticated user ID.
	ContextUserID = "user_id"
	// ContextRole is the Gin context key storing the authenticated user's role.
	ContextRole = "role"
)

// CorrelationID ensures every request has an X-Correlation-ID header and context value.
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

// RequireAuth rejects requests without a valid Bearer token and takes the tenant,
// user, and role only from the verified token, never from client-supplied headers.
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

// RequestLogger logs HTTP requests without query strings to avoid leaking sensitive URL data.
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

// GetTenantID extracts the resolved tenant ID from Gin context.
func GetTenantID(c *gin.Context) string {
	if v, ok := c.Get(ContextTenantID); ok {
		if s, ok := v.(string); ok {
			return s
		}
	}
	return ""
}

// GetCorrelationID extracts the correlation ID from Gin context.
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
