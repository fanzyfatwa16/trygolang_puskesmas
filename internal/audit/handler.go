package audit

import (
	"GoLang/pkg/middleware"
	"GoLang/pkg/response"
	"GoLang/pkg/validator"
	"encoding/json"
	"log"
	"net/http"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
)

// Handler menyediakan endpoint HTTP untuk membaca audit trail.
type Handler struct {
	repo *Repository
}

// NewHandler membuat instance Handler.
func NewHandler(repo *Repository) *Handler {
	return &Handler{repo: repo}
}

// RegisterRoutes mendaftarkan rute audit, khusus ADMIN. Tidak ada rute ubah atau hapus.
func (h *Handler) RegisterRoutes(rg *gin.RouterGroup) {
	rg.GET("/audit-logs", middleware.RequireRoles(middleware.RoleAdmin), h.List)
}

// LogResponse adalah DTO output satu catatan audit.
type LogResponse struct {
	ID            string          `json:"id"`
	TenantID      string          `json:"tenant_id"`
	ActorID       string          `json:"actor_id"`
	ActorRole     string          `json:"actor_role"`
	Action        string          `json:"action"`
	EntityType    string          `json:"entity_type"`
	EntityID      string          `json:"entity_id"`
	Detail        json.RawMessage `json:"detail"`
	CorrelationID string          `json:"correlation_id"`
	CreatedAt     string          `json:"created_at"`
}

// List menangani GET /api/v1/audit-logs?page=1&limit=10&action=LOGIN.
func (h *Handler) List(c *gin.Context) {
	page, limit, err := validator.ParsePagination(c.Query("page"), c.Query("limit"))
	if err != nil {
		response.Error(c, http.StatusBadRequest, "parameter pagination tidak valid", err.Error())
		return
	}
	tenantID, err := validator.ValidateUUID(middleware.GetTenantID(c))
	if err != nil {
		response.Error(c, http.StatusBadRequest, "validasi input gagal", err.Error())
		return
	}
	action := strings.ToUpper(strings.TrimSpace(c.Query("action")))
	logs, total, err := h.repo.List(c.Request.Context(), tenantID, action, page, limit)
	if err != nil {
		log.Printf("[ERROR] %s %s: %v", c.Request.Method, c.Request.URL.Path, err)
		response.Error(c, http.StatusInternalServerError, "terjadi kesalahan pada server", nil)
		return
	}

	items := make([]LogResponse, 0, len(logs))
	for _, l := range logs {
		items = append(items, LogResponse{
			ID:            l.ID.String(),
			TenantID:      l.TenantID.String(),
			ActorID:       l.ActorID.String(),
			ActorRole:     l.ActorRole,
			Action:        l.Action,
			EntityType:    l.EntityType,
			EntityID:      l.EntityID.String(),
			Detail:        l.Detail,
			CorrelationID: l.CorrelationID,
			CreatedAt:     l.CreatedAt.Format(time.RFC3339),
		})
	}
	response.Paginated(c, "audit log berhasil diambil", items, response.PaginationMeta{
		Page:       page,
		Limit:      limit,
		Total:      int(total),
		TotalPages: (int(total) + limit - 1) / limit,
	})
}
