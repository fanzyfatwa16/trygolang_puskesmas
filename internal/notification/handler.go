package notification

import (
	"GoLang/pkg/middleware"
	"GoLang/pkg/response"
	"GoLang/pkg/validator"
	"errors"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
)

const (
	// heartbeatInterval: komentar kosong dikirim berkala supaya koneksi tidak diputus proxy.
	heartbeatInterval = 15 * time.Second
	// maxStreamDuration: stream ditutup berkala, sehingga client harus menyambung lagi dengan token
	// yang masih berlaku. Token yang sudah kedaluwarsa tidak bisa terus mendengar selamanya.
	maxStreamDuration = 30 * time.Minute
)

// Handler menyediakan endpoint stream notifikasi.
type Handler struct {
	hub *Hub
}

// NewHandler membuat instance Handler.
func NewHandler(hub *Hub) *Handler {
	return &Handler{hub: hub}
}

var anyRole = middleware.RequireRoles(middleware.RoleAdmin, middleware.RolePetugas, middleware.RolePerawat, middleware.RoleDokter, middleware.RoleApoteker)

// RegisterRoutes mendaftarkan rute pada group /api/v1 yang sudah dilindungi RequireAuth.
// Token wajib dikirim lewat header Authorization, tidak pernah lewat query URL (?token=).
func (h *Handler) RegisterRoutes(rg *gin.RouterGroup) {
	rg.GET("/notifications/stream", anyRole, h.Stream)
}

// Stream menangani GET /api/v1/notifications/stream (Server-Sent Events).
func (h *Handler) Stream(c *gin.Context) {
	tenantID, err := validator.ValidateUUID(middleware.GetTenantID(c))
	if err != nil {
		response.Error(c, http.StatusUnauthorized, "autentikasi diperlukan", nil)
		return
	}
	events, unsubscribe, err := h.hub.Subscribe(tenantID)
	if errors.Is(err, ErrTooManySubscribers) {
		response.Error(c, http.StatusServiceUnavailable, err.Error(), nil)
		return
	}
	defer unsubscribe()

	c.Header("Content-Type", "text/event-stream")
	c.Header("Cache-Control", "no-cache")
	c.Header("Connection", "keep-alive")
	c.Header("X-Accel-Buffering", "no") // agar proxy seperti nginx tidak menahan event
	c.Status(http.StatusOK)
	c.SSEvent("connected", gin.H{"message": "terhubung ke notifikasi Puskesmas"})
	c.Writer.Flush()

	heartbeat := time.NewTicker(heartbeatInterval)
	defer heartbeat.Stop()
	deadline := time.NewTimer(maxStreamDuration)
	defer deadline.Stop()
	for {
		select {
		case <-c.Request.Context().Done(): // client menutup koneksi: hentikan goroutine dengan bersih
			return
		case <-deadline.C:
			return
		case <-heartbeat.C:
			_, _ = c.Writer.WriteString(": ping\n\n")
			c.Writer.Flush()
		case e, ok := <-events:
			if !ok {
				return
			}
			c.SSEvent("notification", e)
			c.Writer.Flush()
		}
	}
}
