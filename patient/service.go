package patient

import (
	"errors"
	"fmt"
	"strings"
)

// Service encapsulates business logic for patient registration and lookup.
type Service struct {
	repo PatientRepository
}

// NewService constructs a Service backed by the given PatientRepository.
func NewService(repo PatientRepository) *Service {
	return &Service{repo: repo}
}

// Register validates patient input, checks for duplicate NIK, and persists a new Patient.
func (s *Service) Register(input RegisterInput) (*Patient, error) {
	nik := strings.TrimSpace(input.NIK)
	fullName := strings.TrimSpace(input.FullName)
	address := strings.TrimSpace(input.Address)
	noBPJS := strings.TrimSpace(input.NoBPJS)
	gender := strings.TrimSpace(input.Gender)

	if err := ValidateNIK(nik); err != nil {
		return nil, fmt.Errorf("gagal validasi pasien: %w", err)
	}
	if err := ValidateFullName(fullName); err != nil {
		return nil, fmt.Errorf("gagal validasi pasien: %w", err)
	}
	birthDate, err := ValidateBirthDate(input.BirthDate)
	if err != nil {
		return nil, fmt.Errorf("gagal validasi pasien: %w", err)
	}
	if err := ValidateBPJS(noBPJS); err != nil {
		return nil, fmt.Errorf("gagal validasi pasien: %w", err)
	}
	if err := ValidateGender(gender); err != nil {
		return nil, fmt.Errorf("gagal validasi pasien: %w", err)
	}

	existing, err := s.repo.FindByNIK(nik)
	if err == nil && existing != nil {
		return nil, fmt.Errorf("gagal registrasi pasien: %w", ErrDuplicateNIK)
	}
	if err != nil && !errors.Is(err, ErrPatientNotFound) {
		return nil, fmt.Errorf("gagal memeriksa data pasien: %w", err)
	}

	p := &Patient{
		NIK:       nik,
		FullName:  fullName,
		BirthDate: birthDate,
		Address:   address,
		NoBPJS:    noBPJS,
		Gender:    gender,
	}
	if err := s.repo.Save(p); err != nil {
		return nil, fmt.Errorf("gagal menyimpan pasien: %w", err)
	}

	return p, nil
}

// FindByNIK validates the NIK format and retrieves the matching patient.
func (s *Service) FindByNIK(nik string) (*Patient, error) {
	cleaned := strings.TrimSpace(nik)
	if err := ValidateNIK(cleaned); err != nil {
		return nil, fmt.Errorf("gagal validasi pencarian: %w", err)
	}

	p, err := s.repo.FindByNIK(cleaned)
	if err != nil {
		return nil, fmt.Errorf("gagal mencari pasien: %w", err)
	}
	return p, nil
}

// UpdateName updates the full name of an existing patient identified by NIK.
func (s *Service) UpdateName(nik, newName string) (*Patient, error) {
	if err := ValidateFullName(newName); err != nil {
		return nil, fmt.Errorf("gagal validasi nama baru: %w", err)
	}

	p, err := s.FindByNIK(nik)
	if err != nil {
		return nil, err
	}

	UpdatePatientName(p, newName)
	if err := s.repo.Save(p); err != nil {
		return nil, fmt.Errorf("gagal memperbarui pasien: %w", err)
	}
	return p, nil
}

// ListAll returns all registered patients.
func (s *Service) ListAll() ([]*Patient, error) {
	return s.repo.FindAll()
}
