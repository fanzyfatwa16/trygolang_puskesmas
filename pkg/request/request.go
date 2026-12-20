// Package request berisi helper pembacaan body request yang dipakai semua modul.
package request

import (
	"GoLang/pkg/response"
	"errors"
	"fmt"
	"net/http"
	"reflect"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/gin-gonic/gin/binding"
	playground "github.com/go-playground/validator/v10"
)

func init() {
	// Pesan error memakai nama field JSON (full_name), bukan nama field Go (FullName).
	if v, ok := binding.Validator.Engine().(*playground.Validate); ok {
		v.RegisterTagNameFunc(func(f reflect.StructField) string {
			name, _, _ := strings.Cut(f.Tag.Get("json"), ",")
			return name
		})
	}
}

// BindJSON mengikat body ke DTO dan langsung menulis 400 jika JSON rusak atau melanggar tag binding.
func BindJSON(c *gin.Context, dst interface{}) bool {
	err := c.ShouldBindJSON(dst)
	if err == nil {
		return true
	}

	var fieldErrs playground.ValidationErrors
	if !errors.As(err, &fieldErrs) {
		response.Error(c, http.StatusBadRequest, "format JSON tidak valid", nil)
		return false
	}

	messages := make([]string, 0, len(fieldErrs))
	for _, fe := range fieldErrs {
		messages = append(messages, bindingMessage(fe))
	}
	response.Error(c, http.StatusBadRequest, "validasi input gagal", strings.Join(messages, "; "))
	return false
}

// bindingMessage tidak menyertakan nilai input agar data sensitif tidak ikut dikembalikan.
func bindingMessage(fe playground.FieldError) string {
	switch fe.Tag() {
	case "required":
		return fe.Field() + " wajib diisi"
	case "min":
		return fmt.Sprintf("%s minimal %s %s", fe.Field(), fe.Param(), unit(fe))
	case "max":
		return fmt.Sprintf("%s maksimal %s %s", fe.Field(), fe.Param(), unit(fe))
	case "oneof":
		return fmt.Sprintf("%s harus salah satu dari: %s", fe.Field(), strings.ReplaceAll(fe.Param(), " ", ", "))
	default:
		return fe.Field() + " tidak valid"
	}
}

func unit(fe playground.FieldError) string {
	if fe.Kind() == reflect.Slice {
		return "item"
	}
	return "karakter"
}
