# Tahap 1: build binary Go
FROM golang:1.27-alpine AS builder
WORKDIR /src

# go.mod dan go.sum disalin lebih dulu agar unduhan dependency tersimpan di cache
COPY go.mod go.sum ./
RUN go mod download

COPY . .
RUN CGO_ENABLED=0 GOOS=linux go build -trimpath -ldflags="-s -w" -o /out/api ./cmd/api

# Tahap 2: image akhir hanya berisi binary, tanpa source code
FROM alpine:3.22
RUN adduser -D -H -u 10001 app
COPY --from=builder /out/api /usr/local/bin/api

# Jalankan sebagai user biasa, bukan root
USER app
EXPOSE 8080
CMD ["api"]
