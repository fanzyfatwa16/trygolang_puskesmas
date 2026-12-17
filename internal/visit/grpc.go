package visit

import (
	"GoLang/internal/contract"
	"GoLang/internal/pb/visitv1"
	"GoLang/pkg/grpcx"
	"GoLang/pkg/middleware"
	"GoLang/pkg/validator"
	"context"
	"errors"
	"log"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

// GRPCPolicy: status kunjungan hanya dibaca dan dimajukan medical-svc atas nama dokter.
var GRPCPolicy = grpcx.Policy{
	visitv1.VisitService_GetVisitState_FullMethodName:     {middleware.RoleDokter},
	visitv1.VisitService_UpdateVisitStatus_FullMethodName: {middleware.RoleDokter},
}

// GRPCServer melayani panggilan gRPC dari service lain.
type GRPCServer struct {
	visitv1.UnimplementedVisitServiceServer
	svc *Service
}

// NewGRPCServer membuat instance GRPCServer menggunakan Service yang diberikan.
func NewGRPCServer(svc *Service) *GRPCServer {
	return &GRPCServer{svc: svc}
}

// GetVisitState menjawab status kunjungan dan dokternya untuk medical-svc.
func (g *GRPCServer) GetVisitState(ctx context.Context, req *visitv1.GetVisitStateRequest) (*visitv1.GetVisitStateResponse, error) {
	visitID, err := validator.ValidateUUID(req.GetVisitId())
	if err != nil {
		return nil, toStatus("GetVisitState", err)
	}
	state, err := g.svc.GetVisitState(ctx, grpcx.TenantID(ctx), visitID)
	if err != nil {
		return nil, toStatus("GetVisitState", err)
	}
	return &visitv1.GetVisitStateResponse{Status: state.Status, DoctorId: state.DoctorID.String()}, nil
}

// UpdateVisitStatus memajukan status kunjungan untuk medical-svc.
func (g *GRPCServer) UpdateVisitStatus(ctx context.Context, req *visitv1.UpdateVisitStatusRequest) (*visitv1.UpdateVisitStatusResponse, error) {
	visitID, err := validator.ValidateUUID(req.GetVisitId())
	if err != nil {
		return nil, toStatus("UpdateVisitStatus", err)
	}
	if err := g.svc.UpdateVisitStatus(ctx, grpcx.TenantID(ctx), visitID, req.GetStatus()); err != nil {
		return nil, toStatus("UpdateVisitStatus", err)
	}
	return &visitv1.UpdateVisitStatusResponse{Status: req.GetStatus()}, nil
}

// toStatus mengubah error bisnis menjadi kode gRPC, setara 400, 404, 409, dan 500 pada HTTP.
func toStatus(method string, err error) error {
	switch {
	case errors.Is(err, validator.ErrInvalidUUID):
		return status.Error(codes.InvalidArgument, err.Error())
	case errors.Is(err, contract.ErrVisitNotFound):
		return status.Error(codes.NotFound, contract.ErrVisitNotFound.Error())
	case errors.Is(err, contract.ErrInvalidTransition):
		return status.Error(codes.FailedPrecondition, contract.ErrInvalidTransition.Error())
	default:
		// Detail error hanya dicatat di log server.
		log.Printf("[ERROR] gRPC %s: %v", method, err)
		return status.Error(codes.Internal, "terjadi kesalahan pada server")
	}
}
