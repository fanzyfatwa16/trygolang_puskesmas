package user

import (
	"GoLang/pkg/middleware"
	"GoLang/pkg/request"
	"GoLang/pkg/response"
	"GoLang/pkg/validator"
	"errors"
	"io"
	"net/http"

	"github.com/gin-gonic/gin"
)

// Handler menyediakan endpoint HTTP akun dan foto.
type Handler struct {
	svc *Service
}

// NewHandler membuat instance Handler.
func NewHandler(svc *Service) *Handler {
	return &Handler{svc: svc}
}

// Create menangani POST /api/v1/users.
func (h *Handler) Create(c *gin.Context) {
	var req CreateUserRequest
	if !request.BindJSON(c, &req) {
		return
	}
	u, err := h.svc.Create(c.Request.Context(), middleware.GetTenantID(c), req)
	if err != nil {
		handleError(c, err)
		return
	}
	response.Created(c, "akun berhasil dibuat", ToUserResponse(u))
}

// List menangani GET /api/v1/users.
func (h *Handler) List(c *gin.Context) {
	page, limit, err := validator.ParsePagination(c.Query("page"), c.Query("limit"))
	if err != nil {
		response.Error(c, http.StatusBadRequest, "parameter pagination tidak valid", err.Error())
		return
	}
	users, total, err := h.svc.List(c.Request.Context(), middleware.GetTenantID(c), page, limit)
	if err != nil {
		handleError(c, err)
		return
	}
	out := make([]UserResponse, 0, len(users))
	for i := range users {
		out = append(out, ToUserResponse(&users[i]))
	}
	totalPages := (int(total) + limit - 1) / limit
	response.Paginated(c, "daftar akun berhasil diambil", out,
		response.PaginationMeta{Page: page, Limit: limit, Total: int(total), TotalPages: totalPages})
}

// Me menangani GET /api/v1/users/me: profil akun yang sedang login.
func (h *Handler) Me(c *gin.Context) {
	me := middleware.IdentityFromContext(c.Request.Context())
	u, err := h.svc.Get(c.Request.Context(), middleware.GetTenantID(c), me.UserID)
	if err != nil {
		handleError(c, err)
		return
	}
	response.OK(c, "profil berhasil diambil", ToUserResponse(u))
}

// UploadPhoto menangani PUT /api/v1/users/:id/photo dengan form-data field "photo".
func (h *Handler) UploadPhoto(c *gin.Context) {
	ctx := c.Request.Context()
	// Hak akses diperiksa sebelum file dibaca, supaya upload orang yang tidak berhak tidak diproses.
	if !CanChangePhoto(middleware.IdentityFromContext(ctx), c.Param("id")) {
		handleError(c, ErrPhotoForbidden)
		return
	}
	// Body dipotong di batas ukuran, jadi file raksasa tidak sempat memenuhi memori atau disk.
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, MaxPhotoBytes+64<<10)
	file, err := c.FormFile("photo")
	if err != nil {
		var tooLarge *http.MaxBytesError
		if errors.As(err, &tooLarge) {
			handleError(c, ErrPhotoTooLarge)
			return
		}
		response.Error(c, http.StatusBadRequest, "validasi input gagal", `kirim foto sebagai form-data dengan key "photo" bertipe File`)
		return
	}
	if file.Size > MaxPhotoBytes {
		handleError(c, ErrPhotoTooLarge)
		return
	}
	f, err := file.Open()
	if err != nil {
		handleError(c, err)
		return
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, MaxPhotoBytes+1))
	if err != nil {
		handleError(c, err)
		return
	}

	u, err := h.svc.UploadPhoto(ctx, middleware.GetTenantID(c), c.Param("id"), data)
	if err != nil {
		handleError(c, err)
		return
	}
	response.OK(c, "foto berhasil diunggah", ToUserResponse(u))
}

// GetPhoto menangani GET /api/v1/users/:id/photo dan mengirim file gambarnya langsung.
func (h *Handler) GetPhoto(c *gin.Context) {
	obj, err := h.svc.GetPhoto(c.Request.Context(), middleware.GetTenantID(c), c.Param("id"))
	if err != nil {
		handleError(c, err)
		return
	}
	defer obj.Body.Close()
	c.DataFromReader(http.StatusOK, obj.Size, obj.ContentType, obj.Body, map[string]string{
		"Cache-Control":          "private, max-age=300",
		"X-Content-Type-Options": "nosniff",
		"Content-Disposition":    "inline",
	})
}

func handleError(c *gin.Context, err error) {
	switch {
	case errors.Is(err, validator.ErrInvalidUUID), errors.Is(err, ErrInvalidUsername),
		errors.Is(err, ErrInvalidPhoto), errors.Is(err, ErrPhotoDimension):
		response.Error(c, http.StatusBadRequest, "validasi input gagal", err.Error())
	case errors.Is(err, ErrPhotoForbidden):
		response.Error(c, http.StatusForbidden, "akses ditolak", err.Error())
	case errors.Is(err, ErrUserNotFound), errors.Is(err, ErrPhotoNotFound):
		response.Error(c, http.StatusNotFound, "data tidak ditemukan", err.Error())
	case errors.Is(err, ErrDuplicateUser):
		response.Error(c, http.StatusConflict, "konflik data", err.Error())
	case errors.Is(err, ErrPhotoTooLarge):
		response.Error(c, http.StatusRequestEntityTooLarge, "file terlalu besar", err.Error())
	case errors.Is(err, ErrStorageUnavailable):
		response.Error(c, http.StatusServiceUnavailable, err.Error(), nil)
	default:
		middleware.LogError(c.Request.Context(), "http_error", err)
		response.Error(c, http.StatusInternalServerError, "terjadi kesalahan pada server", nil)
	}
}
