# Image MinIO yang di-build sendiri dari source.
# MinIO tidak lagi menerbitkan image siap pakai untuk edisi gratisnya (minio/minio di Docker Hub sudah tidak ada),
# jadi versinya dikunci ke commit yang sama dengan minio.exe untuk laptop.
ARG MINIO_VERSION=v0.0.0-20260212201848-7aac2a2c5b7c

FROM golang:1.27-alpine AS builder
ARG MINIO_VERSION
RUN CGO_ENABLED=0 go install -trimpath -ldflags="-s -w" github.com/minio/minio@${MINIO_VERSION}

FROM alpine:3.22
# Folder data dibuat lebih dulu supaya volume Docker ikut dimiliki user minio, bukan root
RUN adduser -D -H -u 10002 minio && mkdir /data && chown minio /data
COPY --from=builder /go/bin/minio /usr/local/bin/minio
USER minio
EXPOSE 9000 9001
ENTRYPOINT ["minio"]
