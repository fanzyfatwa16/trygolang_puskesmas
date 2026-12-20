// Program satusehat-sim: tiruan API SATUSEHAT untuk latihan, port 8085. Jangan dipakai di production.
package main

import (
	"GoLang/internal/satusehatsim"
	"GoLang/pkg/logger"
	"net/http"
	"os"
	"time"

	"github.com/joho/godotenv"
	"go.uber.org/zap"
)

func main() {
	_ = godotenv.Load()
	logger.Setup("satusehat-sim")
	if os.Getenv("APP_ENV") == "production" {
		zap.L().Fatal("satusehat-sim hanya untuk latihan, tidak boleh jalan di production")
	}
	id, secret := os.Getenv("SATUSEHAT_CLIENT_ID"), os.Getenv("SATUSEHAT_CLIENT_SECRET")
	if id == "" || len(secret) < 16 {
		zap.L().Fatal("SATUSEHAT_CLIENT_ID wajib diisi dan SATUSEHAT_CLIENT_SECRET minimal 16 karakter")
	}
	port := os.Getenv("SATUSEHAT_SIM_PORT")
	if port == "" {
		port = "8085"
	}

	srv := &http.Server{
		Addr:              ":" + port,
		Handler:           logRequests(satusehatsim.New(id, secret).Handler()),
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       15 * time.Second,
		WriteTimeout:      15 * time.Second,
	}
	zap.L().Info("http_listening", zap.String("port", port))
	if err := srv.ListenAndServe(); err != nil {
		zap.L().Fatal("gagal menjalankan HTTP", zap.Error(err))
	}
}

type statusRecorder struct {
	http.ResponseWriter
	status int
}

func (r *statusRecorder) WriteHeader(code int) {
	r.status = code
	r.ResponseWriter.WriteHeader(code)
}

// logRequests mencatat method, path, dan status. Query tidak dicatat karena berisi NIK.
func logRequests(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		rec := &statusRecorder{ResponseWriter: w, status: http.StatusOK}
		next.ServeHTTP(rec, r)
		zap.L().Info("http_request", zap.String("method", r.Method), zap.String("path", r.URL.Path),
			zap.Int("status", rec.status), zap.Duration("latency", time.Since(start)))
	})
}
