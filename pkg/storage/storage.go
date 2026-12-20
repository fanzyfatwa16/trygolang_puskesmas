// Package storage menyimpan file seperti foto pengguna di object storage S3-compatible (MinIO).
package storage

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"
	"sync"

	"github.com/minio/minio-go/v7"
	"github.com/minio/minio-go/v7/pkg/credentials"
)

// ErrNotFound menandakan file tidak ada di penyimpanan.
var ErrNotFound = errors.New("file tidak ditemukan di penyimpanan")

// Object adalah isi file beserta informasinya. Body wajib ditutup oleh pemanggil.
type Object struct {
	Body        io.ReadCloser
	Size        int64
	ContentType string
}

// Storage adalah kontrak penyimpanan file, sehingga test bisa memakai Memory tanpa MinIO.
type Storage interface {
	Put(ctx context.Context, key string, data []byte, contentType string) error
	Get(ctx context.Context, key string) (*Object, error)
	Remove(ctx context.Context, key string) error
}

// MinIO menyimpan file di satu bucket privat. File hanya bisa diambil lewat API kita, bukan URL publik.
type MinIO struct {
	client *minio.Client
	bucket string

	mu    sync.Mutex
	ready bool // bucket sudah dipastikan ada
}

// FromEnv membuat penyimpanan MinIO dari environment. Hasilnya nil tanpa error jika MINIO_ENDPOINT
// kosong, artinya fitur foto dimatikan dan endpoint-nya menjawab 503.
func FromEnv() (Storage, error) {
	endpoint := strings.TrimSpace(os.Getenv("MINIO_ENDPOINT"))
	if endpoint == "" {
		return nil, nil
	}
	accessKey, secretKey := os.Getenv("MINIO_ACCESS_KEY"), os.Getenv("MINIO_SECRET_KEY")
	if accessKey == "" || len(secretKey) < 8 {
		return nil, errors.New("MINIO_ACCESS_KEY wajib diisi dan MINIO_SECRET_KEY minimal 8 karakter")
	}
	bucket := strings.TrimSpace(os.Getenv("MINIO_BUCKET"))
	if bucket == "" {
		bucket = "puskesmas"
	}
	client, err := minio.New(endpoint, &minio.Options{
		Creds:  credentials.NewStaticV4(accessKey, secretKey, ""),
		Secure: os.Getenv("MINIO_USE_SSL") == "true",
	})
	if err != nil {
		return nil, fmt.Errorf("konfigurasi MinIO tidak valid: %w", err)
	}
	return &MinIO{client: client, bucket: bucket}, nil
}

// ensureBucket membuat bucket saat pertama kali dipakai. Jika MinIO belum siap, dicoba lagi di request berikutnya.
func (m *MinIO) ensureBucket(ctx context.Context) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.ready {
		return nil
	}
	exists, err := m.client.BucketExists(ctx, m.bucket)
	if err != nil {
		return err
	}
	if !exists {
		if err := m.client.MakeBucket(ctx, m.bucket, minio.MakeBucketOptions{}); err != nil {
			return err
		}
	}
	m.ready = true
	return nil
}

// Put menyimpan file.
func (m *MinIO) Put(ctx context.Context, key string, data []byte, contentType string) error {
	if err := m.ensureBucket(ctx); err != nil {
		return err
	}
	_, err := m.client.PutObject(ctx, m.bucket, key, bytes.NewReader(data), int64(len(data)),
		minio.PutObjectOptions{ContentType: contentType})
	return err
}

// Get mengambil file.
func (m *MinIO) Get(ctx context.Context, key string) (*Object, error) {
	obj, err := m.client.GetObject(ctx, m.bucket, key, minio.GetObjectOptions{})
	if err != nil {
		return nil, err
	}
	info, err := obj.Stat()
	if err != nil {
		_ = obj.Close()
		if minio.ToErrorResponse(err).Code == "NoSuchKey" {
			return nil, ErrNotFound
		}
		return nil, err
	}
	return &Object{Body: obj, Size: info.Size, ContentType: info.ContentType}, nil
}

// Remove menghapus file. Menghapus file yang tidak ada tidak dianggap error.
func (m *MinIO) Remove(ctx context.Context, key string) error {
	return m.client.RemoveObject(ctx, m.bucket, key, minio.RemoveObjectOptions{})
}

// Memory adalah penyimpanan di memori untuk test.
type Memory struct {
	mu    sync.Mutex
	files map[string]memoryFile
	Err   error // jika diisi, semua operasi gagal dengan error ini (meniru MinIO mati)
}

type memoryFile struct {
	data        []byte
	contentType string
}

// NewMemory membuat penyimpanan memori kosong.
func NewMemory() *Memory { return &Memory{files: map[string]memoryFile{}} }

// Put menyimpan salinan data.
func (m *Memory) Put(_ context.Context, key string, data []byte, contentType string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.Err != nil {
		return m.Err
	}
	m.files[key] = memoryFile{data: bytes.Clone(data), contentType: contentType}
	return nil
}

// Get mengambil data.
func (m *Memory) Get(_ context.Context, key string) (*Object, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.Err != nil {
		return nil, m.Err
	}
	f, ok := m.files[key]
	if !ok {
		return nil, ErrNotFound
	}
	return &Object{Body: io.NopCloser(bytes.NewReader(f.data)), Size: int64(len(f.data)), ContentType: f.contentType}, nil
}

// Remove menghapus data.
func (m *Memory) Remove(_ context.Context, key string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.Err != nil {
		return m.Err
	}
	delete(m.files, key)
	return nil
}

// Keys mengembalikan semua key yang tersimpan.
func (m *Memory) Keys() []string {
	m.mu.Lock()
	defer m.mu.Unlock()
	keys := make([]string, 0, len(m.files))
	for k := range m.files {
		keys = append(keys, k)
	}
	return keys
}
