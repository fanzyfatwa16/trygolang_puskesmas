package patient

import (
	"strings"
	"time"
)

// Patient represents a registered Puskesmas patient entity.
type Patient struct {
	ID        uint      `json:"id"`
	NIK       string    `json:"nik"`
	FullName  string    `json:"full_name"`
	BirthDate time.Time `json:"birth_date"`
	Address   string    `json:"address"`
	NoBPJS    string    `json:"no_bpjs"`
	Gender    string    `json:"gender"`
}

// RegisterInput holds raw input fields for patient registration.
type RegisterInput struct {
	NIK       string
	FullName  string
	BirthDate string // Format: YYYY-MM-DD
	Address   string
	NoBPJS    string
	Gender    string
}

// UpdatePatientName updates a patient's full name directly via pointer.
// Safely returns without action when p is nil or newName is blank.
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
