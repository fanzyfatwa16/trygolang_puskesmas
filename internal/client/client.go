// Package client berisi client gRPC untuk memanggil service lain.
package client

import (
	"GoLang/internal/contract"
	"GoLang/internal/pb/masterv1"
	"GoLang/internal/pb/notificationv1"
	"GoLang/internal/pb/visitv1"
	"GoLang/pkg/grpcx"
	"GoLang/pkg/middleware"
	"context"
	"fmt"
	"time"

	"github.com/google/uuid"
	"go.uber.org/zap"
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

// NotificationClient memenuhi contract.Notifier dengan memanggil notification-svc.
type NotificationClient struct {
	rpc notificationv1.NotificationServiceClient
}

// NewNotificationClient membuat client untuk notification-svc.
func NewNotificationClient(conn grpc.ClientConnInterface) *NotificationClient {
	return &NotificationClient{rpc: notificationv1.NewNotificationServiceClient(conn)}
}

// Notify mengirim event di goroutine terpisah, sehingga response ke pengguna tidak menunggu
// notification-svc. Batas waktunya 5 detik (dari grpcx.Dial); jika gagal, cukup dicatat di log.
func (n *NotificationClient) Notify(ctx context.Context, e contract.Event) {
	// WithoutCancel: event tetap terkirim walaupun request HTTP-nya sudah selesai,
	// sambil tetap membawa role dan correlation ID dari request asal.
	ctx = grpcx.WithTenant(context.WithoutCancel(ctx), e.TenantID)
	req := &notificationv1.PublishEventRequest{
		Event: e.Type, Message: e.Message, VisitId: e.VisitID.String(), QueueCode: e.QueueCode,
	}
	go func() {
		if _, err := n.rpc.PublishEvent(ctx, req); err != nil {
			zap.L().Warn("notification_failed", zap.String("event", e.Type),
				zap.String("correlation_id", middleware.CorrelationIDFromContext(ctx)), zap.Error(err))
		}
	}()
}

// GetEncounterParties meminta master-svc data Puskesmas, pasien, dokter, dan poli satu kunjungan.
func (m *MasterClient) GetEncounterParties(ctx context.Context, tenantID, patientID, doctorID, clinicID uuid.UUID) (contract.EncounterParties, error) {
	resp, err := m.rpc.GetEncounterParties(grpcx.WithTenant(ctx, tenantID), &masterv1.GetEncounterPartiesRequest{
		PatientId: patientID.String(), DoctorId: doctorID.String(), ClinicId: clinicID.String(),
	})
	if status.Code(err) == codes.NotFound {
		return contract.EncounterParties{}, contract.ErrMasterDataNotFound
	}
	if err != nil {
		return contract.EncounterParties{}, unavailable("master-svc", err)
	}
	// Jawaban service lain tetap diperiksa: ID dan tanggal yang rusak dianggap service bermasalah.
	var parsed [4]uuid.UUID
	for i, raw := range []string{resp.GetOrganization().GetId(), resp.GetPatient().GetId(), resp.GetPractitioner().GetId(), resp.GetLocation().GetId()} {
		if parsed[i], err = uuid.Parse(raw); err != nil {
			return contract.EncounterParties{}, unavailable("master-svc", err)
		}
	}
	birth, err := time.Parse(time.DateOnly, resp.GetPatient().GetBirthDate())
	if err != nil {
		return contract.EncounterParties{}, unavailable("master-svc", err)
	}
	p := resp.GetPatient()
	return contract.EncounterParties{
		Organization: contract.Organization{ID: parsed[0], Code: resp.GetOrganization().GetCode(), Name: resp.GetOrganization().GetName()},
		Patient: contract.PatientIdentity{
			ID: parsed[1], NIK: p.GetNik(), NoBPJS: p.GetNoBpjs(), FullName: p.GetFullName(), Gender: p.GetGender(), BirthDate: birth,
		},
		Practitioner: contract.Practitioner{ID: parsed[2], FullName: resp.GetPractitioner().GetFullName(), SIPNumber: resp.GetPractitioner().GetSipNumber()},
		Location:     contract.Location{ID: parsed[3], Code: resp.GetLocation().GetCode(), Name: resp.GetLocation().GetName()},
	}, nil
}

// GetVisitRecord meminta visit-svc data kunjungan beserta TTV-nya.
func (v *VisitClient) GetVisitRecord(ctx context.Context, tenantID, visitID uuid.UUID) (contract.VisitRecord, error) {
	resp, err := v.rpc.GetVisitRecord(grpcx.WithTenant(ctx, tenantID), &visitv1.GetVisitRecordRequest{VisitId: visitID.String()})
	if err != nil {
		return contract.VisitRecord{}, visitError(err)
	}
	bad := func(err error) (contract.VisitRecord, error) {
		return contract.VisitRecord{}, unavailable("visit-svc", err)
	}
	var ids [4]uuid.UUID
	for i, raw := range []string{resp.GetVisitId(), resp.GetPatientId(), resp.GetDoctorId(), resp.GetClinicId()} {
		if ids[i], err = uuid.Parse(raw); err != nil {
			return bad(err)
		}
	}
	registered, err := time.Parse(time.RFC3339, resp.GetRegisteredAt())
	if err != nil {
		return bad(err)
	}
	updated, err := time.Parse(time.RFC3339, resp.GetUpdatedAt())
	if err != nil {
		return bad(err)
	}
	r := contract.VisitRecord{
		ID: ids[0], PatientID: ids[1], DoctorID: ids[2], ClinicID: ids[3], Status: resp.GetStatus(),
		QueueCode: resp.GetQueueCode(), RegisteredAt: registered, UpdatedAt: updated,
	}
	if ttv := resp.GetVitalSign(); ttv != nil {
		recorded, err := time.Parse(time.RFC3339, ttv.GetRecordedAt())
		if err != nil {
			return bad(err)
		}
		r.VitalSign = &contract.VitalSignRecord{
			ChiefComplaint: ttv.GetChiefComplaint(), SystolicBP: int(ttv.GetSystolicBp()), DiastolicBP: int(ttv.GetDiastolicBp()),
			TemperatureC: ttv.GetTemperatureC(), WeightKg: ttv.GetWeightKg(), HeightCm: ttv.GetHeightCm(), RecordedAt: recorded,
		}
	}
	return r, nil
}

// GetReportNames meminta master-svc nama-nama untuk laporan kunjungan. NIK datang sudah tersamar.
func (m *MasterClient) GetReportNames(ctx context.Context, tenantID uuid.UUID, patientIDs, doctorIDs, clinicIDs []uuid.UUID) (contract.ReportNames, error) {
	toStrings := func(ids []uuid.UUID) []string {
		out := make([]string, len(ids))
		for i, id := range ids {
			out[i] = id.String()
		}
		return out
	}
	resp, err := m.rpc.GetReportNames(grpcx.WithTenant(ctx, tenantID), &masterv1.GetReportNamesRequest{
		PatientIds: toStrings(patientIDs), DoctorIds: toStrings(doctorIDs), ClinicIds: toStrings(clinicIDs),
	})
	if status.Code(err) == codes.NotFound {
		return contract.ReportNames{}, contract.ErrMasterDataNotFound
	}
	if err != nil {
		return contract.ReportNames{}, unavailable("master-svc", err)
	}

	names := contract.ReportNames{
		PuskesmasName: resp.GetPuskesmasName(),
		Patients:      make(map[uuid.UUID]contract.ReportPatient, len(resp.GetPatients())),
		Doctors:       make(map[uuid.UUID]string, len(resp.GetDoctors())),
		Clinics:       make(map[uuid.UUID]string, len(resp.GetClinics())),
	}
	// ID rusak dari service lain dianggap service bermasalah, sama seperti method lain.
	for _, p := range resp.GetPatients() {
		id, err := uuid.Parse(p.GetId())
		if err != nil {
			return contract.ReportNames{}, unavailable("master-svc", err)
		}
		names.Patients[id] = contract.ReportPatient{FullName: p.GetFullName(), NIKMasked: p.GetNikMasked()}
	}
	for _, list := range []struct {
		items []*masterv1.NamedItem
		into  map[uuid.UUID]string
	}{{resp.GetDoctors(), names.Doctors}, {resp.GetClinics(), names.Clinics}} {
		for _, item := range list.items {
			id, err := uuid.Parse(item.GetId())
			if err != nil {
				return contract.ReportNames{}, unavailable("master-svc", err)
			}
			list.into[id] = item.GetName()
		}
	}
	return names, nil
}
