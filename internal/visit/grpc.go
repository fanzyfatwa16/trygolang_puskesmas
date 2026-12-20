package visit

import (
	"GoLang/internal/contract"
	"GoLang/internal/pb/visitv1"
	"GoLang/pkg/grpcx"
	"GoLang/pkg/middleware"
	"GoLang/pkg/validator"
	"context"
	"errors"
	"time"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

// GRPCPolicy: status kunjungan hanya dibaca dan dimajukan medical-svc atas nama dokter.
var GRPCPolicy = grpcx.Policy{
	visitv1.VisitService_GetVisitState_FullMethodName:     {middleware.RoleDokter},
	visitv1.VisitService_UpdateVisitStatus_FullMethodName: {middleware.RoleDokter},
	// Untuk pemetaan FHIR di medical-svc: dokter dan admin yang boleh melihat atau mengirim rekam medis.
	visitv1.VisitService_GetVisitRecord_FullMethodName: {middleware.RoleAdmin, middleware.RoleDokter},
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
		return nil, toStatus(ctx, err)
	}
	state, err := g.svc.GetVisitState(ctx, grpcx.TenantID(ctx), visitID)
	if err != nil {
		return nil, toStatus(ctx, err)
	}
	return &visitv1.GetVisitStateResponse{Status: state.Status, DoctorId: state.DoctorID.String()}, nil
}

// UpdateVisitStatus memajukan status kunjungan untuk medical-svc.
func (g *GRPCServer) UpdateVisitStatus(ctx context.Context, req *visitv1.UpdateVisitStatusRequest) (*visitv1.UpdateVisitStatusResponse, error) {
	visitID, err := validator.ValidateUUID(req.GetVisitId())
	if err != nil {
		return nil, toStatus(ctx, err)
	}
	if err := g.svc.UpdateVisitStatus(ctx, grpcx.TenantID(ctx), visitID, req.GetStatus()); err != nil {
		return nil, toStatus(ctx, err)
	}
	return &visitv1.UpdateVisitStatusResponse{Status: req.GetStatus()}, nil
}

// GetVisitRecord menjawab kunjungan beserta TTV-nya untuk medical-svc.
func (g *GRPCServer) GetVisitRecord(ctx context.Context, req *visitv1.GetVisitRecordRequest) (*visitv1.GetVisitRecordResponse, error) {
	visitID, err := validator.ValidateUUID(req.GetVisitId())
	if err != nil {
		return nil, toStatus(ctx, err)
	}
	r, err := g.svc.GetVisitRecord(ctx, grpcx.TenantID(ctx), visitID)
	if err != nil {
		return nil, toStatus(ctx, err)
	}
	resp := &visitv1.GetVisitRecordResponse{
		VisitId: r.ID.String(), PatientId: r.PatientID.String(), DoctorId: r.DoctorID.String(), ClinicId: r.ClinicID.String(),
		Status: r.Status, QueueCode: r.QueueCode,
		RegisteredAt: r.RegisteredAt.UTC().Format(time.RFC3339), UpdatedAt: r.UpdatedAt.UTC().Format(time.RFC3339),
	}
	if v := r.VitalSign; v != nil {
		resp.VitalSign = &visitv1.VitalSign{
			ChiefComplaint: v.ChiefComplaint, SystolicBp: int32(v.SystolicBP), DiastolicBp: int32(v.DiastolicBP),
			TemperatureC: v.TemperatureC, WeightKg: v.WeightKg, HeightCm: v.HeightCm,
			RecordedAt: v.RecordedAt.UTC().Format(time.RFC3339),
		}
	}
	return resp, nil
}

// toStatus mengubah error bisnis menjadi kode gRPC, setara 400, 404, 409, dan 500 pada HTTP.
func toStatus(ctx context.Context, err error) error {
	switch {
	case errors.Is(err, validator.ErrInvalidUUID):
		return status.Error(codes.InvalidArgument, err.Error())
	case errors.Is(err, contract.ErrVisitNotFound):
		return status.Error(codes.NotFound, contract.ErrVisitNotFound.Error())
	case errors.Is(err, contract.ErrInvalidTransition):
		return status.Error(codes.FailedPrecondition, contract.ErrInvalidTransition.Error())
	default:
		// Detail error hanya dicatat di log server.
		middleware.LogError(ctx, "grpc_error", err)
		return status.Error(codes.Internal, "terjadi kesalahan pada server")
	}
}
