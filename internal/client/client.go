// Package client berisi client gRPC untuk memanggil service lain.
package client

import (
	"GoLang/internal/contract"
	"GoLang/internal/pb/masterv1"
	"GoLang/internal/pb/visitv1"
	"GoLang/pkg/grpcx"
	"context"
	"fmt"

	"github.com/google/uuid"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

// MasterClient memenuhi visit.MasterReader dengan memanggil master-svc.
type MasterClient struct{ rpc masterv1.MasterServiceClient }

// NewMasterClient membuat client untuk master-svc.
func NewMasterClient(conn grpc.ClientConnInterface) *MasterClient {
	return &MasterClient{rpc: masterv1.NewMasterServiceClient(conn)}
}

// CheckRegistration bertanya ke master-svc apakah pasien, BPJS, dan dokternya memenuhi syarat.
func (m *MasterClient) CheckRegistration(ctx context.Context, tenantID, patientID, doctorID, clinicID uuid.UUID) (contract.RegistrationCheck, error) {
	resp, err := m.rpc.CheckRegistration(grpcx.WithTenant(ctx, tenantID), &masterv1.CheckRegistrationRequest{
		PatientId: patientID.String(),
		DoctorId:  doctorID.String(),
		ClinicId:  clinicID.String(),
	})
	if err != nil {
		return contract.RegistrationCheck{}, unavailable("master-svc", err)
	}
	return contract.RegistrationCheck{
		PatientExists:  resp.GetPatientExists(),
		BPJSActive:     resp.GetBpjsActive(),
		NoBPJSMasked:   resp.GetNoBpjsMasked(),
		DoctorInClinic: resp.GetDoctorInClinic(),
	}, nil
}

// VisitClient memenuhi medical.VisitStateReader dengan memanggil visit-svc.
type VisitClient struct{ rpc visitv1.VisitServiceClient }

// NewVisitClient membuat client untuk visit-svc.
func NewVisitClient(conn grpc.ClientConnInterface) *VisitClient {
	return &VisitClient{rpc: visitv1.NewVisitServiceClient(conn)}
}

// GetVisitState bertanya ke visit-svc tentang status kunjungan dan dokternya.
func (v *VisitClient) GetVisitState(ctx context.Context, tenantID, visitID uuid.UUID) (contract.VisitState, error) {
	resp, err := v.rpc.GetVisitState(grpcx.WithTenant(ctx, tenantID), &visitv1.GetVisitStateRequest{VisitId: visitID.String()})
	if err != nil {
		return contract.VisitState{}, visitError(err)
	}
	doctorID, err := uuid.Parse(resp.GetDoctorId())
	if err != nil {
		return contract.VisitState{}, unavailable("visit-svc", err)
	}
	return contract.VisitState{Status: resp.GetStatus(), DoctorID: doctorID}, nil
}

// UpdateVisitStatus meminta visit-svc memajukan status kunjungan.
func (v *VisitClient) UpdateVisitStatus(ctx context.Context, tenantID, visitID uuid.UUID, newStatus string) error {
	_, err := v.rpc.UpdateVisitStatus(grpcx.WithTenant(ctx, tenantID), &visitv1.UpdateVisitStatusRequest{
		VisitId: visitID.String(),
		Status:  newStatus,
	})
	if err != nil {
		return visitError(err)
	}
	return nil
}

// visitError mengembalikan kode gRPC dari visit-svc menjadi error bisnis yang dikenal modul medical.
func visitError(err error) error {
	switch status.Code(err) {
	case codes.NotFound:
		return contract.ErrVisitNotFound
	case codes.FailedPrecondition:
		return contract.ErrInvalidTransition
	}
	return unavailable("visit-svc", err)
}

// unavailable membungkus kegagalan jaringan dan kode tak terduga menjadi ErrUnavailable.
func unavailable(service string, err error) error {
	return fmt.Errorf("%w: %s: %v", contract.ErrUnavailable, service, err)
}
