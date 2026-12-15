package patient

import (
	"errors"
	"regexp"
	"strings"
	"time"
)

var (
	// ErrInvalidNIK indicates the NIK does not consist of exactly 16 digits.
	ErrInvalidNIK = errors.New("NIK harus terdiri dari tepat 16 digit angka")
	// ErrInvalidBPJS indicates the BPJS number does not consist of exactly 13 digits.
	ErrInvalidBPJS = errors.New("nomor BPJS harus terdiri dari tepat 13 digit angka")
	// ErrInvalidGender indicates the gender is neither "L" nor "P".
	ErrInvalidGender = errors.New("gender harus bernilai 'L' atau 'P'")
	// ErrEmptyFullName indicates the patient's full name is empty.
	ErrEmptyFullName = errors.New("nama lengkap wajib diisi")
	// ErrInvalidBirthDate indicates the birth date is malformed or in the future.
	ErrInvalidBirthDate = errors.New("tanggal lahir harus berformat YYYY-MM-DD dan valid")
	// ErrDuplicateNIK indicates a patient with the same NIK is already registered.
	ErrDuplicateNIK = errors.New("pasien dengan NIK tersebut sudah terdaftar")
	// ErrPatientNotFound indicates no patient matches the lookup criteria.
	ErrPatientNotFound = errors.New("pasien tidak ditemukan")
)

var (
	nikRegex  = regexp.MustCompile(`^[0-9]{16}$`)
	bpjsRegex = regexp.MustCompile(`^[0-9]{13}$`)
)

// ValidateNIK checks that nik consists of exactly 16 numeric digits.
func ValidateNIK(nik string) error {
	if !nikRegex.MatchString(nik) {
		return ErrInvalidNIK
	}
	return nil
}

// ValidateBPJS checks that noBPJS consists of exactly 13 numeric digits.
func ValidateBPJS(noBPJS string) error {
	if !bpjsRegex.MatchString(noBPJS) {
		return ErrInvalidBPJS
	}
	return nil
}

// ValidateGender checks that gender is strictly "L" or "P".
func ValidateGender(gender string) error {
	if gender != "L" && gender != "P" {
		return ErrInvalidGender
	}
	return nil
}

// ValidateFullName checks that fullName contains non-whitespace characters.
func ValidateFullName(fullName string) error {
	if strings.TrimSpace(fullName) == "" {
		return ErrEmptyFullName
	}
	return nil
}

// ValidateBirthDate parses a YYYY-MM-DD date string and ensures it is not in the future.
func ValidateBirthDate(birthDateStr string) (time.Time, error) {
	parsed, err := time.Parse("2006-01-02", strings.TrimSpace(birthDateStr))
	if err != nil {
		return time.Time{}, ErrInvalidBirthDate
	}
	if parsed.After(time.Now()) {
		return time.Time{}, ErrInvalidBirthDate
	}
	return parsed, nil
}
