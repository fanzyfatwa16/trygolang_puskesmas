package master

import (
	"GoLang/internal/contract"
	"GoLang/pkg/validator"
	"context"
	"errors"
	"fmt"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

var (
	// ErrReportNotConfigured menandakan sumber data laporan belum dipasang.
	ErrReportNotConfigured = errors.New("fitur laporan belum dikonfigurasi")
	// ErrTooManyReportIDs menandakan permintaan nama laporan melebihi batas.
	ErrTooManyReportIDs = fmt.Errorf("maksimal %d ID per jenis data", contract.MaxReportIDs)
)

// ReportRepository membaca nama-nama untuk laporan kunjungan, terbatas pada satu tenant.
type ReportRepository interface {
	FindReportNames(ctx context.Context, tenantID uuid.UUID, patientIDs, doctorIDs, clinicIDs []uuid.UUID) (contract.ReportNames, error)
}

// SetReportRepository memasang sumber data laporan kunjungan.
func (s *Service) SetReportRepository(repo ReportRepository) *Service {
	s.reportRepo = repo
	return s
}

// GetReportNames menjawab nama Puskesmas, pasien (NIK tersamar), dokter, dan poli untuk laporan.
// ID yang bukan milik tenant ini diabaikan, sehingga laporan tidak bisa dipakai mengintip tenant lain.
func (s *Service) GetReportNames(ctx context.Context, tenantID uuid.UUID, patientIDs, doctorIDs, clinicIDs []uuid.UUID) (contract.ReportNames, error) {
	if s.reportRepo == nil {
		return contract.ReportNames{}, ErrReportNotConfigured
	}
	for _, ids := range [][]uuid.UUID{patientIDs, doctorIDs, clinicIDs} {
		if len(ids) > contract.MaxReportIDs {
			return contract.ReportNames{}, ErrTooManyReportIDs
		}
	}
	tenant, err := s.tenantRepo.FindByIDOrCode(ctx, tenantID.String())
	if err != nil {
		return contract.ReportNames{}, err
	}
	names, err := s.reportRepo.FindReportNames(ctx, tenantID, patientIDs, doctorIDs, clinicIDs)
	if err != nil {
		return contract.ReportNames{}, err
	}
	names.PuskesmasName = tenant.Name
	return names, nil
}

// GormReportRepository adalah implementasi GORM PostgreSQL untuk ReportRepository.
type GormReportRepository struct {
	db *gorm.DB
}

// NewGormReportRepository membuat instance GormReportRepository.
func NewGormReportRepository(db *gorm.DB) *GormReportRepository {
	return &GormReportRepository{db: db}
}

// FindReportNames mengambil nama dengan satu query per tabel. NIK langsung disamarkan di sini,
// sehingga NIK asli tidak pernah keluar dari repository untuk keperluan laporan.
func (r *GormReportRepository) FindReportNames(ctx context.Context, tenantID uuid.UUID, patientIDs, doctorIDs, clinicIDs []uuid.UUID) (contract.ReportNames, error) {
	names := contract.ReportNames{
		Patients: make(map[uuid.UUID]contract.ReportPatient, len(patientIDs)),
		Doctors:  make(map[uuid.UUID]string, len(doctorIDs)),
		Clinics:  make(map[uuid.UUID]string, len(clinicIDs)),
	}
	db := r.db.WithContext(ctx)

	if len(patientIDs) > 0 {
		var rows []struct {
			ID       uuid.UUID
			FullName string
			NIK      string `gorm:"column:nik"`
		}
		if err := db.Table("patients").Select("id, full_name, nik").
			Where("tenant_id = ? AND id IN ?", tenantID, patientIDs).Scan(&rows).Error; err != nil {
			return names, err
		}
		for _, p := range rows {
			names.Patients[p.ID] = contract.ReportPatient{FullName: p.FullName, NIKMasked: validator.MaskNIK(p.NIK)}
		}
	}

	lookup := func(table, column string, ids []uuid.UUID, into map[uuid.UUID]string) error {
		if len(ids) == 0 {
			return nil
		}
		var rows []struct {
			ID   uuid.UUID
			Name string
		}
		if err := db.Table(table).Select("id, "+column+" AS name").
			Where("tenant_id = ? AND id IN ?", tenantID, ids).Scan(&rows).Error; err != nil {
			return err
		}
		for _, row := range rows {
			into[row.ID] = row.Name
		}
		return nil
	}
	if err := lookup("doctors", "full_name", doctorIDs, names.Doctors); err != nil {
		return names, err
	}
	if err := lookup("clinics", "name", clinicIDs, names.Clinics); err != nil {
		return names, err
	}
	return names, nil
}
