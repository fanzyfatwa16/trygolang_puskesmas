package patient

import (
	"errors"
	"regexp"
	"strings"
	"time"
)

var (
	// ErrInvalidNIK menandakan NIK tidak terdiri dari tepat 16 digit.
	ErrInvalidNIK = errors.New("NIK harus terdiri dari tepat 16 digit angka")
	// ErrInvalidBPJS menandakan nomor BPJS tidak terdiri dari tepat 13 digit.
	ErrInvalidBPJS = errors.New("nomor BPJS harus terdiri dari tepat 13 digit angka")
	// ErrInvalidGender menandakan gender bukan "L" atau "P".
	ErrInvalidGender = errors.New("gender harus bernilai 'L' atau 'P'")
	// ErrEmptyFullName menandakan nama lengkap kosong.
	ErrEmptyFullName = errors.New("nama lengkap wajib diisi")
	// ErrInvalidBirthDate menandakan tanggal lahir salah format atau di masa depan.
	ErrInvalidBirthDate = errors.New("tanggal lahir harus berformat YYYY-MM-DD dan valid")
	// ErrDuplicateNIK menandakan NIK sudah terdaftar.
	ErrDuplicateNIK = errors.New("pasien dengan NIK tersebut sudah terdaftar")
	// ErrPatientNotFound menandakan pasien tidak ditemukan.
	ErrPatientNotFound = errors.New("pasien tidak ditemukan")
)

var (
	nikRegex  = regexp.MustCompile(`^[0-9]{16}$`)
	bpjsRegex = regexp.MustCompile(`^[0-9]{13}$`)
)

// ValidateNIK memastikan NIK terdiri dari tepat 16 digit angka.
func ValidateNIK(nik string) error {
	if !nikRegex.MatchString(nik) {
		return ErrInvalidNIK
	}
	return nil
}

// ValidateBPJS memastikan nomor BPJS terdiri dari tepat 13 digit angka.
func ValidateBPJS(noBPJS string) error {
	if !bpjsRegex.MatchString(noBPJS) {
		return ErrInvalidBPJS
	}
	return nil
}

// ValidateGender memastikan gender bernilai "L" atau "P".
func ValidateGender(gender string) error {
	if gender != "L" && gender != "P" {
		return ErrInvalidGender
	}
	return nil
}

// ValidateFullName memastikan nama lengkap tidak kosong atau hanya spasi.
func ValidateFullName(fullName string) error {
	if strings.TrimSpace(fullName) == "" {
		return ErrEmptyFullName
	}
	return nil
}

// ValidateBirthDate membaca tanggal YYYY-MM-DD dan menolak tanggal di masa depan.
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
