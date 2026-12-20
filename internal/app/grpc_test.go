package app

import (
	"GoLang/internal/contract"
	"GoLang/internal/pb/masterv1"
	"GoLang/internal/pb/visitv1"
	"GoLang/pkg/grpcx"
	"GoLang/pkg/middleware"
	"context"
	"net"
	"net/http"
	"testing"

	"github.com/google/uuid"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"
)

// Setiap method gRPC memeriksa kunci, lalu tenant, lalu role, sebelum menyentuh data.
func TestGRPCAccess(t *testing.T) {
	s := startServices(t)
	dial := func(addr string) *grpc.ClientConn {
		conn, err := grpc.NewClient(addr, grpc.WithTransportCredentials(insecure.NewCredentials()))
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = conn.Close() })
		return conn
	}
	master, visit := dial(s.cfg.MasterAddr), dial(s.cfg.VisitAddr)
	id := uuid.NewString()
	methods := []struct {
		conn    *grpc.ClientConn
		name    string
		req     any
		resp    func() any
		allowed string
		want    codes.Code // hasil untuk role yang diizinkan, dengan ID yang tidak ada
	}{
		{master, masterv1.MasterService_CheckRegistration_FullMethodName, &masterv1.CheckRegistrationRequest{PatientId: id, DoctorId: id, ClinicId: id}, func() any { return new(masterv1.CheckRegistrationResponse) }, "ADMIN PETUGAS", codes.OK},
		{master, masterv1.MasterService_GetReportNames_FullMethodName, &masterv1.GetReportNamesRequest{PatientIds: []string{id}, DoctorIds: []string{id}, ClinicIds: []string{id}}, func() any { return new(masterv1.GetReportNamesResponse) }, "ADMIN", codes.OK},
		{visit, visitv1.VisitService_GetVisitState_FullMethodName, &visitv1.GetVisitStateRequest{VisitId: id}, func() any { return new(visitv1.GetVisitStateResponse) }, "DOKTER", codes.NotFound},
		{visit, visitv1.VisitService_UpdateVisitStatus_FullMethodName, &visitv1.UpdateVisitStatusRequest{VisitId: id, Status: contract.StatusExamined}, func() any { return new(visitv1.UpdateVisitStatusResponse) }, "DOKTER", codes.NotFound},
	}
	for _, m := range methods {
		call := func(name string, want codes.Code, kv ...string) {
			t.Helper()
			ctx := metadata.AppendToOutgoingContext(context.Background(), kv...)
			if got := status.Code(m.conn.Invoke(ctx, m.name, m.req, m.resp())); got != want {
				t.Errorf("%s %s: kode = %s, want %s", m.name, name, got, want)
			}
		}
		role := "DOKTER"
		if m.allowed != "DOKTER" {
			role = "ADMIN"
		}
		call("tanpa metadata", codes.Unauthenticated)
		call("kunci salah", codes.Unauthenticated, grpcx.MetaInternalKey, "salah", grpcx.MetaTenantID, tenantMenteng, grpcx.MetaUserRole, role)
		call("tanpa tenant", codes.InvalidArgument, grpcx.MetaInternalKey, testKey, grpcx.MetaUserRole, role)
		call("tanpa role", codes.PermissionDenied, grpcx.MetaInternalKey, testKey, grpcx.MetaTenantID, tenantMenteng)
		for _, r := range []string{middleware.RoleAdmin, middleware.RolePetugas, middleware.RolePerawat, middleware.RoleDokter, middleware.RoleApoteker} {
			want := codes.PermissionDenied
			if containsWord(m.allowed, r) {
				want = m.want
			}
			call(r, want, grpcx.MetaInternalKey, testKey, grpcx.MetaTenantID, tenantMenteng, grpcx.MetaUserRole, r)
		}
	}
}

// captureMaster meniru master-svc dan menyimpan metadata yang diterimanya.
type captureMaster struct {
	masterv1.UnimplementedMasterServiceServer
	got chan metadata.MD
}

func (c captureMaster) CheckRegistration(ctx context.Context, _ *masterv1.CheckRegistrationRequest) (*masterv1.CheckRegistrationResponse, error) {
	md, _ := metadata.FromIncomingContext(ctx)
	c.got <- md
	return &masterv1.CheckRegistrationResponse{}, nil
}

// Tenant dan role yang diteruskan berasal dari token; correlation ID sama dengan milik request awal.
func TestGRPCMetadataForwarded(t *testing.T) {
	s := startServices(t)
	l, err := net.Listen("tcp", "localhost:0")
	if err != nil {
		t.Fatal(err)
	}
	fake := captureMaster{got: make(chan metadata.MD, 1)}
	srv := grpc.NewServer()
	masterv1.RegisterMasterServiceServer(srv, fake)
	go func() { _ = srv.Serve(l) }()
	t.Cleanup(srv.Stop)

	cfg := s.cfg
	cfg.MasterAddr = l.Addr().String()
	router, err := VisitRouter(cfg)
	if err != nil {
		t.Fatal(err)
	}
	headers := s.as(tenantMenteng, middleware.RolePetugas)
	headers["X-Correlation-ID"] = "uji-123"
	headers["X-User-Role"] = "ADMIN" // kiriman client tidak boleh ikut dipercaya
	p := person{ID: uuid.NewString(), ClinicID: uuid.NewString()}
	if got := serveOnce(router, http.MethodPost, "/api/v1/visits", registerBody(p, p), headers); got != http.StatusNotFound {
		t.Fatalf("status = %d, want 404", got)
	}
	md := <-fake.got
	for name, want := range map[string]string{
		grpcx.MetaInternalKey: testKey, grpcx.MetaTenantID: tenantMenteng,
		grpcx.MetaUserRole: middleware.RolePetugas, grpcx.MetaCorrelationID: "uji-123",
	} {
		if v := md.Get(name); len(v) != 1 || v[0] != want {
			t.Errorf("metadata %s tidak sesuai", name)
		}
	}
}
