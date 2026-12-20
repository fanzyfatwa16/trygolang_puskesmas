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

// MaxPageLimit membatasi jumlah data per halaman (OWASP API4:2023).
const MaxPageLimit = 100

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
	// ErrInvalidUUID menandakan ID di path atau referensi bukan UUID yang valid.
	ErrInvalidUUID = errors.New("format UUID tidak valid")
	// ErrTooLong menandakan teks melebihi panjang maksimum.
	ErrTooLong = errors.New("input terlalu panjang")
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

// ValidateBPJSNumber memastikan nomor BPJS terdiri dari tepat 13 digit angka.
func ValidateBPJSNumber(noBPJS string) error {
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

// ValidateMaxLength membatasi jumlah karakter (bukan byte), sama seperti VARCHAR(n).
func ValidateMaxLength(field, value string, max int) error {
	if utf8.RuneCountInString(value) > max {
		return fmt.Errorf("%w: %s maksimal %d karakter", ErrTooLong, field, max)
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

// ParsePagination memvalidasi parameter page (>= 1) dan limit (1..MaxPageLimit).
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

// MaskNIK menyamarkan bagian tengah NIK, misalnya 3201********0001.
func MaskNIK(nik string) string {
	return maskMiddle(nik)
}

// MaskBPJS menyamarkan bagian tengah nomor BPJS, misalnya 0001*****7890.
func MaskBPJS(noBPJS string) string {
	return maskMiddle(noBPJS)
}

// maskMiddle hanya menyisakan 4 karakter pertama dan terakhir; nilai pendek disamarkan seluruhnya.
func maskMiddle(value string) string {
	trimmed := strings.TrimSpace(value)
	if len(trimmed) <= 8 {
		return strings.Repeat("*", len(trimmed))
	}
	return trimmed[:4] + strings.Repeat("*", len(trimmed)-8) + trimmed[len(trimmed)-4:]
}

// ValidateUUID membaca dan memvalidasi UUID (OWASP API1:2023 BOLA).
func ValidateUUID(raw string) (uuid.UUID, error) {
	parsed, err := uuid.Parse(strings.TrimSpace(raw))
	if err != nil {
		return uuid.Nil, ErrInvalidUUID
	}
	return parsed, nil
}

// MaxReportDays membatasi rentang laporan agar satu request tidak bisa menyedot data bertahun-tahun
// sekaligus (OWASP API4:2023). Dihitung termasuk tanggal awal dan akhir.
const MaxReportDays = 31

// ErrInvalidReportRange menandakan rentang tanggal laporan tidak valid.
var ErrInvalidReportRange = errors.New("rentang tanggal laporan tidak valid")

// ValidateReportDateRange memeriksa start_date dan end_date (YYYY-MM-DD): keduanya wajib, end tidak
// boleh sebelum start, dan rentangnya paling lama MaxReportDays hari.
func ValidateReportDateRange(rawStart, rawEnd string) (start, end time.Time, err error) {
	rawStart, rawEnd = strings.TrimSpace(rawStart), strings.TrimSpace(rawEnd)
	if rawStart == "" || rawEnd == "" {
		return start, end, fmt.Errorf("%w: start_date dan end_date wajib diisi", ErrInvalidReportRange)
	}
	if start, err = time.Parse(time.DateOnly, rawStart); err != nil {
		return start, end, fmt.Errorf("%w: start_date harus berformat YYYY-MM-DD", ErrInvalidReportRange)
	}
	if end, err = time.Parse(time.DateOnly, rawEnd); err != nil {
		return start, end, fmt.Errorf("%w: end_date harus berformat YYYY-MM-DD", ErrInvalidReportRange)
	}
	if end.Before(start) {
		return start, end, fmt.Errorf("%w: end_date tidak boleh sebelum start_date", ErrInvalidReportRange)
	}
	if days := int(end.Sub(start).Hours()/24) + 1; days > MaxReportDays {
		return start, end, fmt.Errorf("%w: maksimal %d hari, yang diminta %d hari", ErrInvalidReportRange, MaxReportDays, days)
	}
	return start, end, nil
}
