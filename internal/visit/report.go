package visit

import (
	"GoLang/internal/audit"
	"GoLang/pkg/validator"
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
)

// MaxReportRows membatasi jumlah kunjungan dalam satu PDF, karena membuat PDF memakan CPU dan memori.
const MaxReportRows = 10000

var (
	// ErrReportTooLarge menandakan kunjungan pada rentang itu melebihi MaxReportRows.
	ErrReportTooLarge = fmt.Errorf("laporan dibatasi %d kunjungan, persempit rentang tanggal", MaxReportRows)
	// ErrReportNotConfigured menandakan sumber data master untuk laporan belum dipasang.
	ErrReportNotConfigured = errors.New("fitur laporan belum dikonfigurasi")
)

// ReportRow adalah satu kunjungan mentah dari database, sebelum diberi nama dari master.
type ReportRow struct {
	VisitDate time.Time
	QueueCode string
	PatientID uuid.UUID
	DoctorID  uuid.UUID
	ClinicID  uuid.UUID
	Status    string
}

// ReportLine adalah satu baris tabel di PDF. NIK sudah tersamar.
type ReportLine struct {
	VisitDate   time.Time
	QueueCode   string
	PatientName string
	NIKMasked   string
	ClinicName  string
	DoctorName  string
	Status      string
}

// VisitReport adalah isi laporan kunjungan yang siap dirender ke PDF.
type VisitReport struct {
	PuskesmasName string
	Start, End    time.Time
	GeneratedAt   time.Time
	Lines         []ReportLine
}

// VisitReportPDF menyusun laporan kunjungan satu Puskesmas pada rentang tanggal tertentu dalam
// bentuk PDF, lalu mencatatnya ke audit. Mengembalikan isi PDF dan nama file yang disarankan.
func (s *Service) VisitReportPDF(ctx context.Context, rawTenant, rawStart, rawEnd string) ([]byte, string, error) {
	tenantID, err := validator.ValidateUUID(rawTenant)
	if err != nil {
		return nil, "", fmt.Errorf("gagal validasi tenant: %w", err)
	}
	start, end, err := validator.ValidateReportDateRange(rawStart, rawEnd)
	if err != nil {
		return nil, "", err
	}
	report, err := s.buildReport(ctx, tenantID, start, end)
	if err != nil {
		return nil, "", err
	}
	pdf, err := RenderVisitReportPDF(report)
	if err != nil {
		return nil, "", fmt.Errorf("gagal membuat PDF: %w", err)
	}
	// Ekspor data pasien wajib tercatat: siapa, kapan, rentang berapa, berapa baris. Tanpa NIK.
	if err := s.repo.RecordReportExport(ctx, tenantID, map[string]any{
		"start_date": start.Format(time.DateOnly), "end_date": end.Format(time.DateOnly), "rows": len(report.Lines),
	}); err != nil {
		return nil, "", fmt.Errorf("gagal mencatat audit laporan: %w", err)
	}
	name := fmt.Sprintf("laporan-kunjungan_%s_%s.pdf", start.Format(time.DateOnly), end.Format(time.DateOnly))
	return pdf, name, nil
}

func (s *Service) buildReport(ctx context.Context, tenantID uuid.UUID, start, end time.Time) (*VisitReport, error) {
	if s.master == nil {
		return nil, ErrReportNotConfigured
	}
	// Ambil satu baris lebih dari batas untuk mengetahui apakah datanya kelebihan.
	rows, err := s.repo.ListForReport(ctx, tenantID, start, end, MaxReportRows+1)
	if err != nil {
		return nil, err
	}
	if len(rows) > MaxReportRows {
		return nil, ErrReportTooLarge
	}

	// Nama diminta sekali untuk semua baris, bukan satu panggilan gRPC per kunjungan.
	patientIDs, doctorIDs, clinicIDs := uniqueIDs(rows)
	names, err := s.master.GetReportNames(ctx, tenantID, patientIDs, doctorIDs, clinicIDs)
	if err != nil {
		return nil, err
	}

	report := &VisitReport{
		PuskesmasName: names.PuskesmasName, Start: start, End: end,
		GeneratedAt: s.now().In(wib), Lines: make([]ReportLine, 0, len(rows)),
	}
	for _, row := range rows {
		patient := names.Patients[row.PatientID]
		report.Lines = append(report.Lines, ReportLine{
			VisitDate:   row.VisitDate,
			QueueCode:   orDash(row.QueueCode),
			PatientName: orDash(patient.FullName),
			NIKMasked:   orDash(patient.NIKMasked),
			ClinicName:  orDash(names.Clinics[row.ClinicID]),
			DoctorName:  orDash(names.Doctors[row.DoctorID]),
			Status:      row.Status,
		})
	}
	return report, nil
}

func uniqueIDs(rows []ReportRow) (patients, doctors, clinics []uuid.UUID) {
	seen := map[uuid.UUID]bool{}
	add := func(list []uuid.UUID, id uuid.UUID) []uuid.UUID {
		if seen[id] {
			return list
		}
		seen[id] = true
		return append(list, id)
	}
	for _, row := range rows {
		patients = add(patients, row.PatientID)
		doctors = add(doctors, row.DoctorID)
		clinics = add(clinics, row.ClinicID)
	}
	return patients, doctors, clinics
}

func orDash(s string) string {
	if s == "" {
		return "-"
	}
	return s
}

// ListForReport mengambil kunjungan pada rentang tanggal beserta kode antreannya, urut per tanggal.
func (r *GormRepository) ListForReport(ctx context.Context, tenantID uuid.UUID, start, end time.Time, limit int) ([]ReportRow, error) {
	var rows []ReportRow
	err := r.db.WithContext(ctx).Table("visits AS v").
		Select("v.visit_date, COALESCE(q.queue_code, '') AS queue_code, v.patient_id, v.doctor_id, v.clinic_id, v.status").
		Joins("LEFT JOIN queues q ON q.visit_id = v.id AND q.tenant_id = v.tenant_id").
		Where("v.tenant_id = ? AND v.visit_date BETWEEN ? AND ?", tenantID, start.Format(time.DateOnly), end.Format(time.DateOnly)).
		Order("v.visit_date, q.queue_code, v.created_at").
		Limit(limit).
		Scan(&rows).Error
	return rows, err
}

// RecordReportExport mencatat ekspor laporan ke audit. Detail hanya berisi rentang dan jumlah baris.
func (r *GormRepository) RecordReportExport(ctx context.Context, tenantID uuid.UUID, detail map[string]any) error {
	return audit.Record(ctx, r.db, audit.Entry{
		TenantID: tenantID, Action: audit.ActionExportVisitReport, EntityType: "visit_report", EntityID: uuid.New(), Detail: detail,
	})
}
