package master

import (
	"GoLang/internal/contract"
	"GoLang/internal/pb/masterv1"
	"GoLang/pkg/grpcx"
	"GoLang/pkg/middleware"
	"GoLang/pkg/validator"
	"context"
	"errors"
	"time"

	"github.com/google/uuid"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

// GRPCPolicy: hanya role yang boleh mendaftarkan kunjungan yang boleh memeriksa syaratnya.
var GRPCPolicy = grpcx.Policy{
	masterv1.MasterService_CheckRegistration_FullMethodName: {middleware.RoleAdmin, middleware.RolePetugas},
	// Data FHIR berisi NIK dan BPJS asli, hanya untuk role yang boleh melihat atau mengirim rekam medis.
	masterv1.MasterService_GetEncounterParties_FullMethodName: {middleware.RoleAdmin, middleware.RoleDokter},
	// Laporan kunjungan hanya untuk ADMIN, sama seperti endpoint PDF-nya.
	masterv1.MasterService_GetReportNames_FullMethodName: {middleware.RoleAdmin},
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
		middleware.LogError(ctx, "grpc_error", err)
		return nil, status.Error(codes.Internal, "terjadi kesalahan pada server")
	}
	return &masterv1.CheckRegistrationResponse{
		PatientExists:  check.PatientExists,
		BpjsActive:     check.BPJSActive,
		NoBpjsMasked:   check.NoBPJSMasked,
		DoctorInClinic: check.DoctorInClinic,
	}, nil
}

// GetEncounterParties menjawab pihak-pihak satu kunjungan untuk pemetaan FHIR di medical-svc.
func (g *GRPCServer) GetEncounterParties(ctx context.Context, req *masterv1.GetEncounterPartiesRequest) (*masterv1.GetEncounterPartiesResponse, error) {
	raw := []string{req.GetPatientId(), req.GetDoctorId(), req.GetClinicId()}
	ids := make([]uuid.UUID, len(raw))
	for i, value := range raw {
		id, err := validator.ValidateUUID(value)
		if err != nil {
			return nil, status.Error(codes.InvalidArgument, err.Error())
		}
		ids[i] = id
	}

	p, err := g.svc.GetEncounterParties(ctx, grpcx.TenantID(ctx), ids[0], ids[1], ids[2])
	switch {
	case errors.Is(err, ErrTenantNotFound), errors.Is(err, ErrPatientNotFound),
		errors.Is(err, ErrDoctorNotFound), errors.Is(err, ErrClinicNotFound):
		return nil, status.Error(codes.NotFound, err.Error())
	case err != nil:
		middleware.LogError(ctx, "grpc_error", err)
		return nil, status.Error(codes.Internal, "terjadi kesalahan pada server")
	}
	return &masterv1.GetEncounterPartiesResponse{
		Organization: &masterv1.Organization{Id: p.Organization.ID.String(), Code: p.Organization.Code, Name: p.Organization.Name},
		Patient: &masterv1.Patient{
			Id: p.Patient.ID.String(), Nik: p.Patient.NIK, NoBpjs: p.Patient.NoBPJS, FullName: p.Patient.FullName,
			Gender: p.Patient.Gender, BirthDate: p.Patient.BirthDate.Format(time.DateOnly),
		},
		Practitioner: &masterv1.Practitioner{Id: p.Practitioner.ID.String(), FullName: p.Practitioner.FullName, SipNumber: p.Practitioner.SIPNumber},
		Location:     &masterv1.Location{Id: p.Location.ID.String(), Code: p.Location.Code, Name: p.Location.Name},
	}, nil
}

// GetReportNames menjawab nama-nama untuk laporan kunjungan PDF di visit-svc.
func (g *GRPCServer) GetReportNames(ctx context.Context, req *masterv1.GetReportNamesRequest) (*masterv1.GetReportNamesResponse, error) {
	lists := [][]string{req.GetPatientIds(), req.GetDoctorIds(), req.GetClinicIds()}
	parsed := make([][]uuid.UUID, len(lists))
	for i, raw := range lists {
		// Batas diperiksa sebelum parsing agar request raksasa tidak sempat diproses.
		if len(raw) > contract.MaxReportIDs {
			return nil, status.Error(codes.InvalidArgument, ErrTooManyReportIDs.Error())
		}
		parsed[i] = make([]uuid.UUID, 0, len(raw))
		for _, value := range raw {
			id, err := validator.ValidateUUID(value)
			if err != nil {
				return nil, status.Error(codes.InvalidArgument, err.Error())
			}
			parsed[i] = append(parsed[i], id)
		}
	}

	names, err := g.svc.GetReportNames(ctx, grpcx.TenantID(ctx), parsed[0], parsed[1], parsed[2])
	switch {
	case errors.Is(err, ErrTenantNotFound):
		return nil, status.Error(codes.NotFound, err.Error())
	case err != nil:
		middleware.LogError(ctx, "grpc_error", err)
		return nil, status.Error(codes.Internal, "terjadi kesalahan pada server")
	}

	resp := &masterv1.GetReportNamesResponse{
		PuskesmasName: names.PuskesmasName,
		Patients:      make([]*masterv1.ReportPatient, 0, len(names.Patients)),
		Doctors:       make([]*masterv1.NamedItem, 0, len(names.Doctors)),
		Clinics:       make([]*masterv1.NamedItem, 0, len(names.Clinics)),
	}
	for id, p := range names.Patients {
		resp.Patients = append(resp.Patients, &masterv1.ReportPatient{Id: id.String(), FullName: p.FullName, NikMasked: p.NIKMasked})
	}
	for id, name := range names.Doctors {
		resp.Doctors = append(resp.Doctors, &masterv1.NamedItem{Id: id.String(), Name: name})
	}
	for id, name := range names.Clinics {
		resp.Clinics = append(resp.Clinics, &masterv1.NamedItem{Id: id.String(), Name: name})
	}
	return resp, nil
}
