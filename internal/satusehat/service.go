// Package satusehat menyusun rekam medis kunjungan menjadi FHIR dan mengirimnya ke SATUSEHAT.
package satusehat

import (
	"GoLang/internal/contract"
	"GoLang/internal/fhir"
	"GoLang/internal/medical"
	"GoLang/pkg/middleware"
	"GoLang/pkg/validator"
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"go.uber.org/zap"
)

const (
	previewTimeout = 15 * time.Second
	// sendTimeout memberi ruang untuk token, pencarian pasien (dengan retry), dan kiriman Bundle.
	sendTimeout = 45 * time.Second
)

var (
	// ErrNotConfigured menandakan SATUSEHAT_BASE_URL belum diisi.
	ErrNotConfigured = errors.New("integrasi SATUSEHAT belum dikonfigurasi")
	// ErrNotCompleted menandakan kunjungan belum selesai (resep belum terbit).
	ErrNotCompleted = fmt.Errorf("%w: hanya kunjungan berstatus COMPLETED yang boleh dikirim ke SATUSEHAT", contract.ErrNotReady)
	// ErrAlreadySent menandakan kunjungan sudah pernah terkirim.
	ErrAlreadySent = errors.New("kunjungan ini sudah dikirim ke SATUSEHAT")
	// ErrInProgress menandakan kunjungan yang sama sedang dikirim oleh request lain.
	ErrInProgress = errors.New("kunjungan ini sedang dikirim, tunggu sebentar lalu cek lagi")
)

// PartiesReader membaca pihak-pihak kunjungan dari master-svc.
type PartiesReader interface {
	GetEncounterParties(ctx context.Context, tenantID, patientID, doctorID, clinicID uuid.UUID) (contract.EncounterParties, error)
}

// VisitReader membaca kunjungan dan TTV dari visit-svc.
type VisitReader interface {
	GetVisitRecord(ctx context.Context, tenantID, visitID uuid.UUID) (contract.VisitRecord, error)
}

// ClinicalReader membaca diagnosis dan resep milik medical-svc.
type ClinicalReader interface {
	FindDiagnosis(ctx context.Context, tenantID, visitID uuid.UUID) (*medical.Diagnosis, error)
	FindPrescription(ctx context.Context, tenantID, visitID uuid.UUID) (*medical.Prescription, error)
}

// Sender adalah client API SATUSEHAT (go-resty).
type Sender interface {
	FindPatientIHS(ctx context.Context, nik string) (string, error)
	SendBundle(ctx context.Context, bundle fhir.Bundle) (string, error)
}

// Service menyusun dan mengirim data kunjungan ke SATUSEHAT.
type Service struct {
	parties  PartiesReader
	visits   VisitReader
	clinical ClinicalReader
	repo     Repository
	sender   Sender // nil jika SATUSEHAT belum dikonfigurasi
}

// NewService membuat instance Service. sender boleh nil: pratinjau tetap jalan, pengiriman ditolak 503.
func NewService(parties PartiesReader, visits VisitReader, clinical ClinicalReader, repo Repository, sender Sender) *Service {
	return &Service{parties: parties, visits: visits, clinical: clinical, repo: repo, sender: sender}
}

// Result adalah hasil pengiriman ke SATUSEHAT.
type Result struct {
	VisitID       string    `json:"visit_id"`
	Status        string    `json:"status"`
	PatientIHS    string    `json:"patient_ihs"`
	EncounterID   string    `json:"encounter_id"`
	ResourceCount int       `json:"resource_count"`
	SentAt        time.Time `json:"sent_at"`
}

// Preview menyusun Bundle FHIR satu kunjungan tanpa mengirimnya.
func (s *Service) Preview(ctx context.Context, rawTenant, rawVisitID string) (fhir.Bundle, error) {
	tenantID, visitID, err := parseScope(rawTenant, rawVisitID)
	if err != nil {
		return fhir.Bundle{}, err
	}
	ctx, cancel := context.WithTimeout(ctx, previewTimeout)
	defer cancel()
	record, err := s.gather(ctx, tenantID, visitID)
	if err != nil {
		return fhir.Bundle{}, err
	}
	return fhir.MapBundle(record, fhir.Options{}), nil
}

// Send mengirim kunjungan yang sudah selesai ke SATUSEHAT, satu kali saja per kunjungan.
func (s *Service) Send(ctx context.Context, rawTenant, rawVisitID string) (*Result, error) {
	tenantID, visitID, err := parseScope(rawTenant, rawVisitID)
	if err != nil {
		return nil, err
	}
	if s.sender == nil {
		return nil, ErrNotConfigured
	}
	ctx, cancel := context.WithTimeout(ctx, sendTimeout)
	defer cancel()

	record, err := s.gather(ctx, tenantID, visitID)
	if err != nil {
		return nil, err
	}
	if record.Visit.Status != contract.StatusCompleted {
		return nil, ErrNotCompleted
	}

	sub, err := s.repo.Reserve(ctx, tenantID, visitID)
	if errors.Is(err, ErrAlreadySent) && sub != nil && sub.EncounterID != nil {
		return nil, fmt.Errorf("%w (encounter_id %s)", ErrAlreadySent, *sub.EncounterID)
	}
	if err != nil {
		return nil, err
	}

	result, err := s.deliver(ctx, record, sub)
	if err != nil {
		// Tanda PENDING dilepas agar kunjungan bisa dikirim ulang. Memakai context baru karena
		// context request mungkin sudah habis waktunya.
		releaseCtx, cancelRelease := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
		defer cancelRelease()
		if relErr := s.repo.Release(releaseCtx, sub.ID); relErr != nil {
			middleware.LogError(ctx, "satusehat_release_failed", relErr)
		}
		return nil, err
	}
	return result, nil
}

// deliver mencari nomor IHS pasien, mengirim Bundle, lalu menyimpan hasilnya.
func (s *Service) deliver(ctx context.Context, record fhir.Record, sub *Submission) (*Result, error) {
	nik := record.Parties.Patient.NIK
	ihs, err := s.sender.FindPatientIHS(ctx, nik)
	if err != nil {
		return nil, err
	}
	bundle := fhir.MapBundle(record, fhir.Options{PatientIHS: ihs})
	encounterID, err := s.sender.SendBundle(ctx, bundle)
	if err != nil {
		return nil, err
	}

	count := len(bundle.Entry)
	sub.Status, sub.PatientIHS, sub.EncounterID, sub.ResourceCount = StatusSent, &ihs, &encounterID, &count
	sub.UpdatedAt = time.Now().UTC()
	result := &Result{
		VisitID: record.Visit.ID.String(), Status: StatusSent, PatientIHS: ihs, EncounterID: encounterID,
		ResourceCount: count, SentAt: sub.UpdatedAt,
	}
	// Log hanya memuat NIK yang disamarkan, tidak pernah NIK asli maupun isi rekam medis.
	zap.L().Info("satusehat_sent",
		zap.String("visit_id", result.VisitID),
		zap.String("encounter_id", encounterID),
		zap.String("patient_nik", validator.MaskNIK(nik)),
		zap.String("bundle", bundle.String()),
		zap.String("correlation_id", middleware.CorrelationIDFromContext(ctx)))

	// Bundle sudah diterima SATUSEHAT: context baru dipakai agar hasilnya tetap tersimpan walau
	// request pengguna sudah dibatalkan.
	saveCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
	defer cancel()
	if err := s.repo.MarkSent(saveCtx, sub); err != nil {
		// Tetap dianggap berhasil, dan tanda PENDING sengaja tidak dilepas: Encounter sudah ada di
		// SATUSEHAT, pengiriman ulang langsung akan membuatnya ganda.
		middleware.LogError(ctx, "satusehat_save_failed", err)
	}
	return result, nil
}

// gather mengumpulkan data kunjungan dari visit-svc, master-svc, dan database medical sendiri.
func (s *Service) gather(ctx context.Context, tenantID, visitID uuid.UUID) (fhir.Record, error) {
	visit, err := s.visits.GetVisitRecord(ctx, tenantID, visitID)
	if err != nil {
		return fhir.Record{}, fmt.Errorf("gagal mengambil kunjungan: %w", err)
	}
	parties, err := s.parties.GetEncounterParties(ctx, tenantID, visit.PatientID, visit.DoctorID, visit.ClinicID)
	if err != nil {
		return fhir.Record{}, fmt.Errorf("gagal mengambil data master: %w", err)
	}
	record := fhir.Record{Parties: parties, Visit: visit}

	d, err := s.clinical.FindDiagnosis(ctx, tenantID, visitID)
	switch {
	case err == nil:
		record.Diagnosis = &fhir.Diagnosis{ID: d.ID, ICD10Code: d.ICD10Code, Notes: d.DiagnosisNotes, RecordedAt: d.CreatedAt}
	case !errors.Is(err, medical.ErrDiagnosisNotFound):
		return fhir.Record{}, fmt.Errorf("gagal mengambil diagnosis: %w", err)
	}

	p, err := s.clinical.FindPrescription(ctx, tenantID, visitID)
	switch {
	case err == nil:
		record.PrescribedAt = p.CreatedAt
		for _, item := range p.Items {
			record.Medications = append(record.Medications, fhir.Medication{
				ID: item.ID, Name: item.MedicineName, Dosage: item.Dosage, Frequency: item.Frequency, Quantity: item.Quantity,
			})
		}
	case !errors.Is(err, medical.ErrPrescriptionNotFound):
		return fhir.Record{}, fmt.Errorf("gagal mengambil resep: %w", err)
	}
	return record, nil
}

func parseScope(rawTenant, rawVisitID string) (tenantID, visitID uuid.UUID, err error) {
	if tenantID, err = validator.ValidateUUID(rawTenant); err != nil {
		return uuid.Nil, uuid.Nil, fmt.Errorf("gagal validasi tenant: %w", err)
	}
	if visitID, err = validator.ValidateUUID(rawVisitID); err != nil {
		return uuid.Nil, uuid.Nil, fmt.Errorf("gagal validasi ID kunjungan: %w", err)
	}
	return tenantID, visitID, nil
}
