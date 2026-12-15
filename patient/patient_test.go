package patient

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
		{name: "too long", nik: "32010101019000012", wantErr: ErrInvalidNIK},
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

func TestValidateBPJS(t *testing.T) {
	tests := []struct {
		name    string
		noBPJS  string
		wantErr error
	}{
		{name: "valid 13 digits", noBPJS: "0001234567890", wantErr: nil},
		{name: "too short", noBPJS: "00012345", wantErr: ErrInvalidBPJS},
		{name: "too long", noBPJS: "00012345678901", wantErr: ErrInvalidBPJS},
		{name: "contains letter", noBPJS: "000123456789A", wantErr: ErrInvalidBPJS},
		{name: "empty", noBPJS: "", wantErr: ErrInvalidBPJS},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			err := ValidateBPJS(tc.noBPJS)
			if !errors.Is(err, tc.wantErr) {
				t.Fatalf("ValidateBPJS(%q) = %v, want %v", tc.noBPJS, err, tc.wantErr)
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
		{name: "male L", gender: "L", wantErr: nil},
		{name: "female P", gender: "P", wantErr: nil},
		{name: "lowercase l", gender: "l", wantErr: ErrInvalidGender},
		{name: "invalid X", gender: "X", wantErr: ErrInvalidGender},
		{name: "empty", gender: "", wantErr: ErrInvalidGender},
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

func TestServiceRegister(t *testing.T) {
	validInput := RegisterInput{
		NIK:       "3201010101900001",
		FullName:  "Budi Santoso",
		BirthDate: "1990-01-01",
		Address:   "Jl. Kesehatan No. 10",
		NoBPJS:    "0001234567890",
		Gender:    "L",
	}

	tests := []struct {
		name      string
		seedFirst bool
		input     RegisterInput
		wantErr   error
	}{
		{
			name:    "positive valid registration",
			input:   validInput,
			wantErr: nil,
		},
		{
			name: "negative invalid NIK",
			input: RegisterInput{
				NIK:       "12345",
				FullName:  "Siti Aminah",
				BirthDate: "1992-05-12",
				Address:   "Jl. Melati No. 5",
				NoBPJS:    "0001234567891",
				Gender:    "P",
			},
			wantErr: ErrInvalidNIK,
		},
		{
			name: "negative empty full name",
			input: RegisterInput{
				NIK:       "3201010101900002",
				FullName:  "   ",
				BirthDate: "1992-05-12",
				Address:   "Jl. Melati No. 5",
				NoBPJS:    "0001234567891",
				Gender:    "P",
			},
			wantErr: ErrEmptyFullName,
		},
		{
			name: "negative invalid birth date format",
			input: RegisterInput{
				NIK:       "3201010101900003",
				FullName:  "Siti Aminah",
				BirthDate: "bukan-tanggal",
				Address:   "Jl. Melati No. 5",
				NoBPJS:    "0001234567891",
				Gender:    "P",
			},
			wantErr: ErrInvalidBirthDate,
		},
		{
			name: "negative future birth date",
			input: RegisterInput{
				NIK:       "3201010101900004",
				FullName:  "Siti Aminah",
				BirthDate: "2999-01-01",
				Address:   "Jl. Melati No. 5",
				NoBPJS:    "0001234567891",
				Gender:    "P",
			},
			wantErr: ErrInvalidBirthDate,
		},
		{
			name: "negative invalid BPJS",
			input: RegisterInput{
				NIK:       "3201010101900005",
				FullName:  "Siti Aminah",
				BirthDate: "1992-05-12",
				Address:   "Jl. Melati No. 5",
				NoBPJS:    "12345",
				Gender:    "P",
			},
			wantErr: ErrInvalidBPJS,
		},
		{
			name: "negative invalid gender",
			input: RegisterInput{
				NIK:       "3201010101900006",
				FullName:  "Siti Aminah",
				BirthDate: "1992-05-12",
				Address:   "Jl. Melati No. 5",
				NoBPJS:    "0001234567891",
				Gender:    "X",
			},
			wantErr: ErrInvalidGender,
		},
		{
			name:      "negative duplicate NIK",
			seedFirst: true,
			input:     validInput,
			wantErr:   ErrDuplicateNIK,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			repo := NewInMemoryRepository()
			svc := NewService(repo)

			if tc.seedFirst {
				if _, err := svc.Register(validInput); err != nil {
					t.Fatalf("unexpected seed error: %v", err)
				}
			}

			got, err := svc.Register(tc.input)
			if !errors.Is(err, tc.wantErr) {
				t.Fatalf("Register() error = %v, want %v", err, tc.wantErr)
			}

			if tc.wantErr == nil {
				if got == nil {
					t.Fatal("expected registered patient pointer, got nil")
				}
				if got.ID == 0 {
					t.Fatal("expected assigned patient ID > 0")
				}
				if got.NIK != tc.input.NIK {
					t.Errorf("NIK = %q, want %q", got.NIK, tc.input.NIK)
				}
			}
		})
	}
}

func TestUpdatePatientName(t *testing.T) {
	// Pastikan pointer nil tidak menyebabkan panic.
	UpdatePatientName(nil, "Nama Baru")

	p := &Patient{ID: 1, FullName: "Nama Lama"}
	UpdatePatientName(p, "  Nama Baru  ")
	if p.FullName != "Nama Baru" {
		t.Fatalf("FullName = %q, want %q", p.FullName, "Nama Baru")
	}
}
