// Package contract berisi bentuk data yang dipertukarkan antar-service. Paket ini sengaja tidak
// meng-import modul mana pun agar master, visit, dan medical tetap tidak saling bergantung.
package contract

import (
	"errors"

	"github.com/google/uuid"
)

// Status kunjungan. Urutannya tidak boleh dilompati:
// REGISTERED -> TTV_DONE -> EXAMINED -> COMPLETED.
const (
	StatusRegistered = "REGISTERED" // sudah daftar di loket
	StatusTTVDone    = "TTV_DONE"   // tanda-tanda vital sudah dicatat perawat
	StatusExamined   = "EXAMINED"   // sudah didiagnosis dokter
	StatusCompleted  = "COMPLETED"  // resep sudah terbit, kunjungan selesai
)

var (
	// ErrVisitNotFound menandakan kunjungan tidak ada pada tenant aktif.
	ErrVisitNotFound = errors.New("kunjungan tidak ditemukan")
	// ErrInvalidTransition menandakan perubahan status melompati alur kunjungan.
	ErrInvalidTransition = errors.New("perubahan status kunjungan tidak sesuai urutan")
	// ErrUnavailable menandakan service lain mati, terlalu lama menjawab, atau menolak request.
	ErrUnavailable = errors.New("layanan pendukung sedang tidak tersedia, coba lagi")
)

// RegistrationCheck adalah jawaban master-svc sebelum kunjungan didaftarkan.
type RegistrationCheck struct {
	PatientExists  bool   `json:"patient_exists"`
	BPJSActive     bool   `json:"bpjs_active"`
	NoBPJSMasked   string `json:"no_bpjs_masked"`
	DoctorInClinic bool   `json:"doctor_in_clinic"`
}

// VisitState adalah status kunjungan dan dokter yang ditugaskan, dijawab oleh visit-svc.
type VisitState struct {
	Status   string    `json:"status"`
	DoctorID uuid.UUID `json:"doctor_id"`
}

// UpdateVisitStatusRequest adalah body perubahan status kunjungan antar-service.
type UpdateVisitStatusRequest struct {
	Status string `json:"status" binding:"required"`
}
