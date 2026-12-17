// Package grpcx berisi perlengkapan gRPC bersama: metadata, interceptor, server, dan koneksi client.
package grpcx

import (
	"GoLang/pkg/middleware"
	"GoLang/pkg/validator"
	"context"
	"crypto/sha256"
	"crypto/subtle"
	"log"
	"runtime/debug"
	"slices"
	"time"

	"github.com/google/uuid"
	"google.golang.org/grpc"
	"google.golang.org/grpc/backoff"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/reflection"
	"google.golang.org/grpc/status"
)

// Nama metadata gRPC, setara dengan header pada HTTP.
const (
	MetaInternalKey   = "x-internal-service-key"
	MetaTenantID      = "x-tenant-id"
	MetaUserRole      = "x-user-role"
	MetaCorrelationID = "x-correlation-id"
)

const (
	// callTimeout membatasi waktu tunggu agar service yang lambat tidak ikut menjatuhkan pemanggilnya.
	callTimeout = 5 * time.Second
	// maxReconnectDelay membuat client cepat tersambung lagi setelah service tujuan dinyalakan ulang.
	maxReconnectDelay = 3 * time.Second
)

// Policy berisi role yang boleh memanggil setiap method. Method yang tidak terdaftar selalu ditolak.
type Policy map[string][]string

type tenantKey struct{}

// TenantID mengambil tenant yang sudah diperiksa interceptor.
func TenantID(ctx context.Context) uuid.UUID {
	id, _ := ctx.Value(tenantKey{}).(uuid.UUID)
	return id
}

// NewServer membuat server gRPC yang setiap panggilannya dicatat, lalu diperiksa kunci, tenant, dan role-nya.
// withReflection membuat Postman bisa membaca daftar method; jangan dinyalakan di production.
func NewServer(key string, policy Policy, withReflection bool) *grpc.Server {
	s := grpc.NewServer(grpc.ChainUnaryInterceptor(logging, recovery, authorize(key, policy)))
	if withReflection {
		reflection.Register(s)
	}
	return s
}

// authorize memercayai tenant dan role hanya jika kunci antar-service benar. Keduanya berasal dari JWT
// yang sudah diverifikasi service pemanggil.
func authorize(key string, policy Policy) grpc.UnaryServerInterceptor {
	want := sha256.Sum256([]byte(key))
	return func(ctx context.Context, req any, info *grpc.UnaryServerInfo, handler grpc.UnaryHandler) (any, error) {
		got := sha256.Sum256([]byte(meta(ctx, MetaInternalKey)))
		if key == "" || subtle.ConstantTimeCompare(got[:], want[:]) != 1 {
			return nil, status.Error(codes.Unauthenticated, "akses internal ditolak")
		}
		tenantID, err := validator.ValidateUUID(meta(ctx, MetaTenantID))
		if err != nil {
			return nil, status.Error(codes.InvalidArgument, "x-tenant-id wajib berupa UUID")
		}
		if !slices.Contains(policy[info.FullMethod], meta(ctx, MetaUserRole)) {
			return nil, status.Error(codes.PermissionDenied, "role tidak memiliki izin untuk aksi ini")
		}
		return handler(context.WithValue(ctx, tenantKey{}, tenantID), req)
	}
}

// logging mencatat setiap panggilan tanpa isi request dan tanpa kunci.
func logging(ctx context.Context, req any, info *grpc.UnaryServerInfo, handler grpc.UnaryHandler) (any, error) {
	start := time.Now()
	resp, err := handler(ctx, req)
	log.Printf("[gRPC] %s %s latency=%s tenant=%q role=%q correlation_id=%q",
		status.Code(err), info.FullMethod, time.Since(start),
		meta(ctx, MetaTenantID), meta(ctx, MetaUserRole), meta(ctx, MetaCorrelationID))
	return resp, err
}

// recovery mencegah satu panggilan yang panic mematikan seluruh service.
func recovery(ctx context.Context, req any, info *grpc.UnaryServerInfo, handler grpc.UnaryHandler) (resp any, err error) {
	defer func() {
		if r := recover(); r != nil {
			log.Printf("[ERROR] panic %s: %v\n%s", info.FullMethod, r, debug.Stack())
			err = status.Error(codes.Internal, "terjadi kesalahan pada server")
		}
	}()
	return handler(ctx, req)
}

// Dial menyiapkan koneksi ke service lain. Koneksi baru dibuka saat panggilan pertama.
// Jalurnya belum dienkripsi (TLS), jadi hanya untuk jaringan internal.
func Dial(addr, key string) (*grpc.ClientConn, error) {
	retry := backoff.DefaultConfig
	retry.MaxDelay = maxReconnectDelay
	return grpc.NewClient(addr,
		grpc.WithTransportCredentials(insecure.NewCredentials()),
		grpc.WithConnectParams(grpc.ConnectParams{Backoff: retry, MinConnectTimeout: callTimeout}),
		grpc.WithUnaryInterceptor(func(ctx context.Context, method string, req, reply any, cc *grpc.ClientConn, invoke grpc.UnaryInvoker, opts ...grpc.CallOption) error {
			ctx, cancel := context.WithTimeout(ctx, callTimeout)
			defer cancel()
			ctx = metadata.AppendToOutgoingContext(ctx,
				MetaInternalKey, key,
				MetaUserRole, middleware.IdentityFromContext(ctx).Role,
				MetaCorrelationID, middleware.CorrelationIDFromContext(ctx),
			)
			return invoke(ctx, method, req, reply, cc, opts...)
		}),
	)
}

// WithTenant menitipkan tenant ke metadata panggilan berikutnya.
func WithTenant(ctx context.Context, tenantID uuid.UUID) context.Context {
	return metadata.AppendToOutgoingContext(ctx, MetaTenantID, tenantID.String())
}

func meta(ctx context.Context, name string) string {
	if v := metadata.ValueFromIncomingContext(ctx, name); len(v) == 1 {
		return v[0]
	}
	return ""
}
