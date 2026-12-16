// Package client berisi client HTTP (go-resty) untuk memanggil service lain.
package client

import (
	"GoLang/internal/contract"
	"GoLang/pkg/middleware"
	"context"
	"fmt"
	"net/http"
	"time"

	"github.com/go-resty/resty/v2"
	"github.com/google/uuid"
)

// timeout membatasi waktu tunggu agar service yang lambat tidak ikut menjatuhkan pemanggilnya.
const timeout = 5 * time.Second

// envelope mengikuti format response.APIResponse.
type envelope[T any] struct {
	Success bool `json:"success"`
	Data    T    `json:"data"`
}

func newResty(baseURL, serviceKey string) *resty.Client {
	return resty.New().
		SetBaseURL(baseURL).
		SetTimeout(timeout).
		SetRedirectPolicy(resty.NoRedirectPolicy()). // kunci internal tidak boleh ikut ke alamat lain
		SetHeader(middleware.HeaderInternalKey, serviceKey)
}

// newRequest meneruskan tenant dan correlation ID ke service tujuan.
func newRequest(ctx context.Context, c *resty.Client, tenantID uuid.UUID) *resty.Request {
	return c.R().
		SetContext(ctx).
		SetHeader(middleware.HeaderTenantID, tenantID.String()).
		SetHeader(middleware.HeaderCorrelationID, middleware.CorrelationIDFromContext(ctx))
}

// checkResponse mengubah kegagalan jaringan dan status tak terduga menjadi ErrUnavailable.
func checkResponse(service string, resp *resty.Response, err error, success bool) error {
	if err != nil {
		return fmt.Errorf("%w: %s: %v", contract.ErrUnavailable, service, err)
	}
	if resp.StatusCode() != http.StatusOK || !success {
		return fmt.Errorf("%w: %s menjawab HTTP %d", contract.ErrUnavailable, service, resp.StatusCode())
	}
	return nil
}

// MasterClient memenuhi visit.MasterReader dengan memanggil master-svc.
type MasterClient struct{ http *resty.Client }

// NewMasterClient membuat client untuk master-svc.
func NewMasterClient(baseURL, serviceKey string) *MasterClient {
	return &MasterClient{http: newResty(baseURL, serviceKey)}
}

// CheckRegistration bertanya ke master-svc apakah pasien, BPJS, dan dokternya memenuhi syarat.
func (m *MasterClient) CheckRegistration(ctx context.Context, tenantID, patientID, doctorID, clinicID uuid.UUID) (contract.RegistrationCheck, error) {
	var out envelope[contract.RegistrationCheck]
	resp, err := newRequest(ctx, m.http, tenantID).
		SetQueryParams(map[string]string{
			"patient_id": patientID.String(),
			"doctor_id":  doctorID.String(),
			"clinic_id":  clinicID.String(),
		}).
		SetResult(&out).
		Get("/internal/v1/master/validate")
	return out.Data, checkResponse("master-svc", resp, err, out.Success)
}

// VisitClient memenuhi medical.VisitStateReader dengan memanggil visit-svc.
type VisitClient struct{ http *resty.Client }

// NewVisitClient membuat client untuk visit-svc.
func NewVisitClient(baseURL, serviceKey string) *VisitClient {
	return &VisitClient{http: newResty(baseURL, serviceKey)}
}

// GetVisitState bertanya ke visit-svc tentang status kunjungan dan dokternya.
func (v *VisitClient) GetVisitState(ctx context.Context, tenantID, visitID uuid.UUID) (contract.VisitState, error) {
	var out envelope[contract.VisitState]
	resp, err := newRequest(ctx, v.http, tenantID).
		SetResult(&out).
		Get("/internal/v1/visits/" + visitID.String() + "/state")
	return out.Data, checkVisitResponse(resp, err, out.Success)
}

// UpdateVisitStatus meminta visit-svc memajukan status kunjungan.
func (v *VisitClient) UpdateVisitStatus(ctx context.Context, tenantID, visitID uuid.UUID, newStatus string) error {
	var out envelope[contract.UpdateVisitStatusRequest]
	resp, err := newRequest(ctx, v.http, tenantID).
		SetBody(contract.UpdateVisitStatusRequest{Status: newStatus}).
		SetResult(&out).
		Patch("/internal/v1/visits/" + visitID.String() + "/status")
	return checkVisitResponse(resp, err, out.Success)
}

func checkVisitResponse(resp *resty.Response, err error, success bool) error {
	if err == nil {
		// Hanya percaya 404/409 berformat JSON; 404 polos berarti alamat service-nya yang salah.
		isJSON := resty.IsJSONType(resp.Header().Get("Content-Type"))
		switch {
		case resp.StatusCode() == http.StatusNotFound && isJSON:
			return contract.ErrVisitNotFound
		case resp.StatusCode() == http.StatusConflict && isJSON:
			return contract.ErrInvalidTransition
		}
	}
	return checkResponse("visit-svc", resp, err, success)
}
