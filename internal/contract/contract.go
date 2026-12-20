// Package contract berisi bentuk data yang dipertukarkan antar-service. Paket ini sengaja tidak
// meng-import modul mana pun agar master, visit, dan medical tetap tidak saling bergantung.
package contract

import (
	"context"
	"errors"
	"time"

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
	PatientExists  bool
	BPJSActive     bool
	NoBPJSMasked   string
	DoctorInClinic bool
}

// VisitState adalah status kunjungan dan dokter yang ditugaskan, dijawab oleh visit-svc.
type VisitState struct {
	Status   string
	DoctorID uuid.UUID
}

// Jenis event notifikasi, dikirim setiap kali alur pasien maju satu langkah.
const (
	EventVisitRegistered        = "VISIT_REGISTERED"         // pasien mendapat nomor antrean
	EventTTVDone                = "TTV_DONE"                 // TTV selesai, pasien siap diperiksa dokter
	EventVisitExamined          = "VISIT_EXAMINED"           // diagnosis dokter tersimpan
	EventMedicalRecordFinalized = "MEDICAL_RECORD_FINALIZED" // resep terbit, kunjungan selesai
)

// Event adalah kabar untuk petugas di satu Puskesmas. Isinya tidak boleh memuat nama, NIK,
// nomor BPJS, maupun data medis pasien, karena dibaca semua petugas yang sedang login.
type Event struct {
	TenantID  uuid.UUID
	Type      string
	Message   string
	VisitID   uuid.UUID
	QueueCode string
}

// Notifier mengirim event ke notification-svc. Pengiriman tidak boleh menggagalkan atau
// memperlambat aksi utama: jika notification-svc mati, event cukup dicatat gagal di log.
type Notifier interface {
	Notify(ctx context.Context, e Event)
}

// ErrMasterDataNotFound menandakan pasien, dokter, atau poli sebuah kunjungan sudah tidak ada di master-svc.
var ErrMasterDataNotFound = errors.New("data pasien, dokter, atau poli kunjungan ini tidak ditemukan")

// ErrNotReady menandakan data belum lengkap untuk aksi yang diminta, misalnya kunjungan belum selesai.
var ErrNotReady = errors.New("data belum siap")

// EncounterParties adalah pihak-pihak dalam satu kunjungan, dijawab master-svc untuk pemetaan FHIR.
// Berisi NIK dan nomor BPJS asli: jangan pernah dicatat ke log tanpa validator.MaskNIK/MaskBPJS.
type EncounterParties struct {
	Organization Organization
	Patient      PatientIdentity
	Practitioner Practitioner
	Location     Location
}

// Organization adalah Puskesmas (tenant).
type Organization struct {
	ID   uuid.UUID
	Code string
	Name string
}

// PatientIdentity adalah identitas pasien yang dibutuhkan resource FHIR Patient.
type PatientIdentity struct {
	ID        uuid.UUID
	NIK       string
	NoBPJS    string
	FullName  string
	Gender    string // L atau P
	BirthDate time.Time
}

// Practitioner adalah dokter pemeriksa.
type Practitioner struct {
	ID        uuid.UUID
	FullName  string
	SIPNumber string
}

// Location adalah poli tempat pasien diperiksa.
type Location struct {
	ID   uuid.UUID
	Code string
	Name string
}

// VisitRecord adalah kunjungan beserta TTV-nya, dijawab visit-svc untuk pemetaan FHIR.
type VisitRecord struct {
	ID           uuid.UUID
	PatientID    uuid.UUID
	DoctorID     uuid.UUID
	ClinicID     uuid.UUID
	Status       string
	QueueCode    string
	RegisteredAt time.Time
	UpdatedAt    time.Time
	VitalSign    *VitalSignRecord // nil jika TTV belum diisi
}

// VitalSignRecord adalah hasil TTV yang dicatat perawat.
type VitalSignRecord struct {
	ChiefComplaint string
	SystolicBP     int
	DiastolicBP    int
	TemperatureC   float64
	WeightKg       float64
	HeightCm       float64
	RecordedAt     time.Time
}

// MaxReportIDs membatasi jumlah ID per jenis dalam satu permintaan nama laporan.
const MaxReportIDs = 10000

// ReportPatient adalah pasien di laporan kunjungan. NIK sudah disamarkan oleh master.
type ReportPatient struct {
	FullName  string
	NIKMasked string
}

// ReportNames berisi nama-nama yang dibutuhkan laporan kunjungan. ID yang tidak ditemukan di
// Puskesmas ini tidak ada di map.
type ReportNames struct {
	PuskesmasName string
	Patients      map[uuid.UUID]ReportPatient
	Doctors       map[uuid.UUID]string
	Clinics       map[uuid.UUID]string
}
