package app

import (
	"GoLang/docs"
	"io/fs"
	"mime"
	"net/http"
	"path"
	"strings"

	"github.com/gin-gonic/gin"
	swaggerFiles "github.com/swaggo/files/v2"
)

// swaggerInitializer menggantikan file bawaan Swagger UI yang menunjuk ke contoh Petstore.
// Token yang dimasukkan lewat tombol Authorize tidak disimpan di browser (persistAuthorization false).
const swaggerInitializer = `window.onload = function () {
  window.ui = SwaggerUIBundle({
    url: "/openapi.yaml",
    dom_id: "#swagger-ui",
    deepLinking: true,
    persistAuthorization: false,
    presets: [SwaggerUIBundle.presets.apis, SwaggerUIStandalonePreset],
    layout: "StandaloneLayout"
  });
};
`

// registerDocs memasang Swagger UI di /swagger dan dokumen OpenAPI di /openapi.yaml.
// Hanya dipanggil di luar production (OWASP API9:2023: dokumentasi tidak dibuka ke publik).
func registerDocs(r *gin.Engine) {
	r.GET("/openapi.yaml", func(c *gin.Context) {
		c.Data(http.StatusOK, "application/yaml; charset=utf-8", docs.OpenAPI)
	})
	r.GET("/swagger", func(c *gin.Context) { c.Redirect(http.StatusMovedPermanently, "/swagger/index.html") })
	r.GET("/swagger/*file", func(c *gin.Context) {
		name := strings.TrimPrefix(c.Param("file"), "/")
		if name == "" {
			c.Redirect(http.StatusMovedPermanently, "/swagger/index.html")
			return
		}
		if name == "swagger-initializer.js" {
			c.Data(http.StatusOK, "application/javascript; charset=utf-8", []byte(swaggerInitializer))
			return
		}
		data, err := fs.ReadFile(swaggerFiles.FS, name)
		if err != nil {
			c.Status(http.StatusNotFound)
			return
		}
		contentType := mime.TypeByExtension(path.Ext(name))
		if contentType == "" {
			contentType = "application/octet-stream"
		}
		c.Data(http.StatusOK, contentType, data)
	})
}
