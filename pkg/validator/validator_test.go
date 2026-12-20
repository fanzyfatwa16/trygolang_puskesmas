package validator

import (
	"errors"
	"testing"
)

func TestValidateNIK(t *testing.T) {
	tests := []struct {
		name    string
		nik     string
		wantErr error
	}{
		{name: "valid 16 digits", nik: "3201010101900001", wantErr: nil},
		{name: "too short", nik: "12345", wantErr: ErrInvalidNIK},
		{name: "contains letter", nik: "320101010190000A", wantErr: ErrInvalidNIK},
		{name: "empty", nik: "", wantErr: ErrInvalidNIK},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			err := ValidateNIK(tc.nik)
			if !errors.Is(err, tc.wantErr) {
				t.Fatalf("ValidateNIK(%q) = %v, want %v", tc.nik, err, tc.wantErr)
			}
		})
	}
}

func TestValidateBPJSNumber(t *testing.T) {
	tests := []struct {
		name    string
		noBPJS  string
		wantErr error
	}{
		{name: "valid 13 digits", noBPJS: "0001234567890", wantErr: nil},
		{name: "too short", noBPJS: "12345", wantErr: ErrInvalidBPJS},
		{name: "contains letter", noBPJS: "000123456789A", wantErr: ErrInvalidBPJS},
		{name: "empty", noBPJS: "", wantErr: ErrInvalidBPJS},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			err := ValidateBPJSNumber(tc.noBPJS)
			if !errors.Is(err, tc.wantErr) {
				t.Fatalf("ValidateBPJSNumber(%q) = %v, want %v", tc.noBPJS, err, tc.wantErr)
			}
		})
	}
}

func TestValidateGender(t *testing.T) {
	tests := []struct {
		name    string
		gender  string
		wantErr error
	}{
		{name: "valid L", gender: "L", wantErr: nil},
		{name: "valid P", gender: "P", wantErr: nil},
		{name: "lowercase l", gender: "l", wantErr: ErrInvalidGender},
		{name: "invalid X", gender: "X", wantErr: ErrInvalidGender},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			err := ValidateGender(tc.gender)
			if !errors.Is(err, tc.wantErr) {
				t.Fatalf("ValidateGender(%q) = %v, want %v", tc.gender, err, tc.wantErr)
			}
		})
	}
}

func TestParsePagination(t *testing.T) {
	tests := []struct {
		name      string
		pageStr   string
		limitStr  string
		wantPage  int
		wantLimit int
		wantErr   bool
	}{
		{name: "defaults when empty", pageStr: "", limitStr: "", wantPage: 1, wantLimit: 10},
		{name: "valid custom", pageStr: "2", limitStr: "25", wantPage: 2, wantLimit: 25},
		{name: "max limit boundary 100", pageStr: "1", limitStr: "100", wantPage: 1, wantLimit: 100},
		{name: "negative page=0", pageStr: "0", limitStr: "10", wantErr: true},
		{name: "negative page=-2", pageStr: "-2", limitStr: "10", wantErr: true},
		{name: "negative page=abc", pageStr: "abc", limitStr: "10", wantErr: true},
		{name: "negative limit=0", pageStr: "1", limitStr: "0", wantErr: true},
		{name: "negative limit=-10", pageStr: "1", limitStr: "-10", wantErr: true},
		{name: "negative limit=5000", pageStr: "1", limitStr: "5000", wantErr: true},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			page, limit, err := ParsePagination(tc.pageStr, tc.limitStr)
			if (err != nil) != tc.wantErr {
				t.Fatalf("ParsePagination(%q, %q) err = %v, wantErr = %v", tc.pageStr, tc.limitStr, err, tc.wantErr)
			}
			if !tc.wantErr && (page != tc.wantPage || limit != tc.wantLimit) {
				t.Fatalf("ParsePagination = (%d, %d), want (%d, %d)", page, limit, tc.wantPage, tc.wantLimit)
			}
		})
	}
}

func TestMasking(t *testing.T) {
	tests := []struct{ name, got, want string }{
		{"BPJS", MaskBPJS("0001234567890"), "0001*****7890"},
		{"NIK", MaskNIK("3201010101900001"), "3201********0001"},
		{"nilai pendek", MaskNIK("12345678"), "********"},
		{"kosong", MaskNIK(""), ""},
	}
	for _, tc := range tests {
		if tc.got != tc.want {
			t.Errorf("%s: got %q, want %q", tc.name, tc.got, tc.want)
		}
	}
}

func TestValidateUUID(t *testing.T) {
	id, err := ValidateUUID("11111111-1111-1111-1111-111111111111")
	if err != nil {
		t.Fatalf("expected valid UUID, got error: %v", err)
	}
	if id.String() != "11111111-1111-1111-1111-111111111111" {
		t.Fatalf("unexpected UUID string: %s", id.String())
	}

	if _, err := ValidateUUID("not-a-uuid"); !errors.Is(err, ErrInvalidUUID) {
		t.Fatalf("expected ErrInvalidUUID, got %v", err)
	}
}

func TestValidateReportDateRange(t *testing.T) {
	cases := []struct {
		name, start, end string
		ok               bool
	}{
		{"satu hari", "2026-12-20", "2026-12-20", true},
		{"satu bulan penuh (31 hari)", "2026-12-01", "2026-12-31", true},
		{"Februari kabisat", "2028-02-01", "2028-02-29", true},
		{"spasi dirapikan", " 2026-12-01 ", "2026-12-05 ", true},
		{"32 hari", "2026-12-01", "2027-01-01", false},
		{"setahun", "2026-01-01", "2026-12-31", false},
		{"akhir sebelum awal", "2026-12-20", "2026-12-19", false},
		{"start kosong", "", "2026-12-20", false},
		{"end kosong", "2026-12-01", "", false},
		{"format DD-MM-YYYY", "01-12-2026", "20-12-2026", false},
		{"tanggal tidak ada", "2026-02-30", "2026-03-01", false},
		{"berisi SQL", "2026-12-01' OR '1'='1", "2026-12-20", false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, _, err := ValidateReportDateRange(tc.start, tc.end)
			if (err == nil) != tc.ok {
				t.Fatalf("err = %v, ok yang diharapkan %v", err, tc.ok)
			}
			if err != nil && !errors.Is(err, ErrInvalidReportRange) {
				t.Fatalf("error harus membungkus ErrInvalidReportRange: %v", err)
			}
		})
	}
}
