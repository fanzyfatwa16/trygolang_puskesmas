package master

import (
	"GoLang/internal/pb/masterv1"
	"GoLang/pkg/grpcx"
	"GoLang/pkg/middleware"
	"GoLang/pkg/validator"
	"context"
	"log"

	"github.com/google/uuid"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

// GRPCPolicy: hanya role yang boleh mendaftarkan kunjungan yang boleh memeriksa syaratnya.
var GRPCPolicy = grpcx.Policy{
	masterv1.MasterService_CheckRegistration_FullMethodName: {middleware.RoleAdmin, middleware.RolePetugas},
}

// GRPCServer melayani panggilan gRPC dari service lain.
type GRPCServer struct {
	masterv1.UnimplementedMasterServiceServer
	svc *Service
}

// NewGRPCServer membuat instance GRPCServer menggunakan Service yang diberikan.
func NewGRPCServer(svc *Service) *GRPCServer {
	return &GRPCServer{svc: svc}
}

// CheckRegistration memeriksa pasien, BPJS, dan dokter untuk visit-svc.
func (g *GRPCServer) CheckRegistration(ctx context.Context, req *masterv1.CheckRegistrationRequest) (*masterv1.CheckRegistrationResponse, error) {
	raw := []string{req.GetPatientId(), req.GetDoctorId(), req.GetClinicId()}
	ids := make([]uuid.UUID, len(raw))
	for i, value := range raw {
		id, err := validator.ValidateUUID(value)
		if err != nil {
			return nil, status.Error(codes.InvalidArgument, err.Error())
		}
		ids[i] = id
	}

	check, err := g.svc.CheckRegistration(ctx, grpcx.TenantID(ctx), ids[0], ids[1], ids[2])
	if err != nil {
		// Detail error hanya dicatat di log server.
		log.Printf("[ERROR] gRPC CheckRegistration: %v", err)
		return nil, status.Error(codes.Internal, "terjadi kesalahan pada server")
	}
	return &masterv1.CheckRegistrationResponse{
		PatientExists:  check.PatientExists,
		BpjsActive:     check.BPJSActive,
		NoBpjsMasked:   check.NoBPJSMasked,
		DoctorInClinic: check.DoctorInClinic,
	}, nil
}
