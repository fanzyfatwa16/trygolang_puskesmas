package validator

import (
	"errors"
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
)

// MaxPageLimit caps the maximum number of items returned per page (OWASP API4:2023).
const MaxPageLimit = 100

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
	// ErrInvalidUUID indicates a path/reference identifier is not a valid UUID.
	ErrInvalidUUID = errors.New("format UUID tidak valid")
	// ErrTooLong indicates a text field exceeds its maximum length.
	ErrTooLong = errors.New("input terlalu panjang")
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

// ValidateBPJSNumber checks that noBPJS consists of exactly 13 numeric digits.
func ValidateBPJSNumber(noBPJS string) error {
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

// ValidateMaxLength checks that value has at most max characters, matching VARCHAR(n) semantics.
func ValidateMaxLength(field, value string, max int) error {
	if utf8.RuneCountInString(value) > max {
		return fmt.Errorf("%w: %s maksimal %d karakter", ErrTooLong, field, max)
	}
	return nil
}

// ValidateBirthDate parses a YYYY-MM-DD date string and rejects future dates.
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

// ParsePagination validates and parses page (>= 1) and limit (1..MaxPageLimit) query parameters.
func ParsePagination(pageStr, limitStr string) (int, int, error) {
	page := 1
	limit := 10

	if pageStr != "" {
		p, err := strconv.Atoi(pageStr)
		if err != nil || p < 1 {
			return 0, 0, errors.New("parameter page harus bilangan bulat >= 1")
		}
		page = p
	}

	if limitStr != "" {
		l, err := strconv.Atoi(limitStr)
		if err != nil || l < 1 || l > MaxPageLimit {
			return 0, 0, fmt.Errorf("parameter limit harus antara 1 sampai %d", MaxPageLimit)
		}
		limit = l
	}

	return page, limit, nil
}

// MaskBPJS masks middle digits of a BPJS number for safe display in API responses.
func MaskBPJS(noBPJS string) string {
	trimmed := strings.TrimSpace(noBPJS)
	if len(trimmed) < 7 {
		return strings.Repeat("*", len(trimmed))
	}
	return trimmed[:4] + strings.Repeat("*", len(trimmed)-7) + trimmed[len(trimmed)-3:]
}

// ValidateUUID parses and validates a UUID string (OWASP API1:2023 BOLA).
func ValidateUUID(raw string) (uuid.UUID, error) {
	parsed, err := uuid.Parse(strings.TrimSpace(raw))
	if err != nil {
		return uuid.Nil, ErrInvalidUUID
	}
	return parsed, nil
}
