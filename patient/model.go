package patient

import (
	"strings"
	"time"
)

// Patient merepresentasikan pasien Puskesmas yang terdaftar.
type Patient struct {
	ID        uint      `json:"id"`
	NIK       string    `json:"nik"`
	FullName  string    `json:"full_name"`
	BirthDate time.Time `json:"birth_date"`
	Address   string    `json:"address"`
	NoBPJS    string    `json:"no_bpjs"`
	Gender    string    `json:"gender"`
}

// RegisterInput menampung input mentah registrasi pasien.
type RegisterInput struct {
	NIK       string
	FullName  string
	BirthDate string // Format: YYYY-MM-DD
	Address   string
	NoBPJS    string
	Gender    string
}

// UpdatePatientName mengubah nama lengkap pasien langsung melalui pointer.
// Tidak melakukan apa pun jika p nil atau newName kosong.
func UpdatePatientName(p *Patient, newName string) {
	if p == nil {
		return
	}
	trimmed := strings.TrimSpace(newName)
	if trimmed == "" {
		return
	}
	p.FullName = trimmed
}
