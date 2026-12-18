// Package logger menyiapkan structured logging Zap dalam format JSON.
package logger

import (
	"io"
	"os"

	"go.uber.org/zap"
	"go.uber.org/zap/zapcore"
)

// New membuat logger JSON yang menyertakan nama service di setiap baris.
func New(service string, w io.Writer) *zap.Logger {
	cfg := zap.NewProductionEncoderConfig()
	cfg.TimeKey = "time"
	cfg.EncodeTime = zapcore.ISO8601TimeEncoder
	cfg.EncodeDuration = zapcore.StringDurationEncoder
	core := zapcore.NewCore(zapcore.NewJSONEncoder(cfg), zapcore.Lock(zapcore.AddSync(w)), zap.InfoLevel)
	return zap.New(core).With(zap.String("service", service))
}

// Setup memasang logger global (zap.L) dan mengalihkan paket log bawaan Go ke logger yang sama.
func Setup(service string) {
	l := New(service, os.Stdout)
	zap.ReplaceGlobals(l)
	zap.RedirectStdLog(l)
}
