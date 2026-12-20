# Tahap 1: build semua binary Go
FROM golang:1.27-alpine AS builder
WORKDIR /src

# go.mod dan go.sum disalin lebih dulu agar unduhan dependency tersimpan di cache
COPY go.mod go.sum ./
RUN go mod download

COPY . .
# Satu image berisi semua program; docker-compose.yml memilih program mana yang dijalankan tiap container
RUN for svc in master-svc visit-svc medical-svc notification-svc satusehat-sim api; do \
      CGO_ENABLED=0 GOOS=linux go build -trimpath -ldflags="-s -w" -o /out/$svc ./cmd/$svc || exit 1; \
    done

# Tahap 2: image akhir hanya berisi binary, tanpa source code dan compiler
FROM alpine:3.22
RUN adduser -D -H -u 10001 app
COPY --from=builder /out/ /usr/local/bin/

# Jalankan sebagai user biasa, bukan root
USER app
EXPOSE 8080 8081 8082 8083 8084 8085 9081 9082 9084
CMD ["api"]
