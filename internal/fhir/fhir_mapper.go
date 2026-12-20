// Package fhir memetakan data kunjungan Puskesmas ke resource HL7 FHIR R4 sesuai pola SATUSEHAT.
package fhir

import (
	"GoLang/internal/contract"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
)

// Sistem identifier dan kode yang dipakai SATUSEHAT.
const (
	SystemNIK         = "https://fhir.kemkes.go.id/id/nik"
	SystemBPJS        = "http://fhir.kemkes.go.id/id/bpjs"
	SystemICD10       = "http://hl7.org/fhir/sid/icd-10"
	SystemLOINC       = "http://loinc.org"
	SystemUCUM        = "http://unitsofmeasure.org"
	systemActCode     = "http://terminology.hl7.org/CodeSystem/v3-ActCode"
	systemObsCategory = "http://terminology.hl7.org/CodeSystem/observation-category"
	systemCondClinic  = "http://terminology.hl7.org/CodeSystem/condition-clinical"
	systemCondCat     = "http://terminology.hl7.org/CodeSystem/condition-category"
	systemPartType    = "http://terminology.hl7.org/CodeSystem/v3-ParticipationType"
	// Identifier lokal untuk data yang di SATUSEHAT asli memakai ID IHS (dokter, poli, Puskesmas).
	systemLocalSIP    = "urn:puskesmas:sip"
	systemLocalClinic = "urn:puskesmas:poli"
	systemLocalOrg    = "urn:puskesmas:kode"
	systemLocalVisit  = "urn:puskesmas:kunjungan"
)

// Bundle adalah kumpulan resource yang dikirim sekaligus (type transaction).
type Bundle struct {
	ResourceType string  `json:"resourceType"`
	Type         string  `json:"type"`
	Entry        []Entry `json:"entry"`
}

// Entry adalah satu resource di dalam Bundle beserta cara menyimpannya.
type Entry struct {
	FullURL  string       `json:"fullUrl"`
	Resource any          `json:"resource"`
	Request  EntryRequest `json:"request"`
}

// EntryRequest menunjukkan method dan tipe resource tujuan.
type EntryRequest struct {
	Method string `json:"method"`
	URL    string `json:"url"`
}

// Tipe data dasar FHIR.
type (
	Identifier struct {
		Use    string `json:"use,omitempty"`
		System string `json:"system"`
		Value  string `json:"value"`
	}
	Coding struct {
		System  string `json:"system"`
		Code    string `json:"code"`
		Display string `json:"display,omitempty"`
	}
	CodeableConcept struct {
		Coding []Coding `json:"coding,omitempty"`
		Text   string   `json:"text,omitempty"`
	}
	Reference struct {
		Reference string `json:"reference"`
		Display   string `json:"display,omitempty"`
	}
	Period struct {
		Start string `json:"start,omitempty"`
		End   string `json:"end,omitempty"`
	}
	Quantity struct {
		Value  float64 `json:"value"`
		Unit   string  `json:"unit,omitempty"`
		System string  `json:"system,omitempty"`
		Code   string  `json:"code,omitempty"`
	}
	HumanName struct {
		Use  string `json:"use,omitempty"`
		Text string `json:"text"`
	}
	Annotation struct {
		Text string `json:"text"`
	}
)

// Patient adalah resource pasien.
type Patient struct {
	ResourceType string       `json:"resourceType"`
	ID           string       `json:"id,omitempty"`
	Identifier   []Identifier `json:"identifier"`
	Active       bool         `json:"active"`
	Name         []HumanName  `json:"name"`
	Gender       string       `json:"gender"`
	BirthDate    string       `json:"birthDate"`
}

// Practitioner adalah resource tenaga kesehatan (dokter).
type Practitioner struct {
	ResourceType string       `json:"resourceType"`
	Identifier   []Identifier `json:"identifier"`
	Name         []HumanName  `json:"name"`
}

// Organization adalah resource fasilitas kesehatan (Puskesmas).
type Organization struct {
	ResourceType string       `json:"resourceType"`
	Identifier   []Identifier `json:"identifier"`
	Active       bool         `json:"active"`
	Name         string       `json:"name"`
}

// Location adalah resource ruangan (poli).
type Location struct {
	ResourceType         string       `json:"resourceType"`
	Identifier           []Identifier `json:"identifier"`
	Name                 string       `json:"name"`
	ManagingOrganization Reference    `json:"managingOrganization"`
}

// Encounter adalah resource kunjungan rawat jalan.
type Encounter struct {
	ResourceType    string                 `json:"resourceType"`
	Identifier      []Identifier           `json:"identifier"`
	Status          string                 `json:"status"`
	Class           Coding                 `json:"class"`
	Subject         Reference              `json:"subject"`
	Participant     []EncounterParticipant `json:"participant"`
	Period          Period                 `json:"period"`
	ReasonCode      []CodeableConcept      `json:"reasonCode,omitempty"`
	Location        []EncounterLocation    `json:"location"`
	StatusHistory   []StatusHistory        `json:"statusHistory"`
	ServiceProvider Reference              `json:"serviceProvider"`
}

// EncounterParticipant adalah dokter yang menangani kunjungan.
type EncounterParticipant struct {
	Type       []CodeableConcept `json:"type"`
	Individual Reference         `json:"individual"`
}

// EncounterLocation adalah poli tempat kunjungan berlangsung.
type EncounterLocation struct {
	Location Reference `json:"location"`
}

// StatusHistory mencatat kapan status kunjungan berubah.
type StatusHistory struct {
	Status string `json:"status"`
	Period Period `json:"period"`
}

// Observation adalah resource hasil pengukuran, di sini untuk TTV.
type Observation struct {
	ResourceType      string            `json:"resourceType"`
	Status            string            `json:"status"`
	Category          []CodeableConcept `json:"category"`
	Code              CodeableConcept   `json:"code"`
	Subject           Reference         `json:"subject"`
	Encounter         Reference         `json:"encounter"`
	EffectiveDateTime string            `json:"effectiveDateTime"`
	ValueQuantity     Quantity          `json:"valueQuantity"`
}

// Condition adalah resource diagnosis (ICD-10).
type Condition struct {
	ResourceType   string            `json:"resourceType"`
	ClinicalStatus CodeableConcept   `json:"clinicalStatus"`
	Category       []CodeableConcept `json:"category"`
	Code           CodeableConcept   `json:"code"`
	Subject        Reference         `json:"subject"`
	Encounter      Reference         `json:"encounter"`
	RecordedDate   string            `json:"recordedDate"`
	Note           []Annotation      `json:"note,omitempty"`
}

// MedicationRequest adalah resource satu obat dalam resep.
type MedicationRequest struct {
	ResourceType              string             `json:"resourceType"`
	Status                    string             `json:"status"`
	Intent                    string             `json:"intent"`
	MedicationCodeableConcept CodeableConcept    `json:"medicationCodeableConcept"`
	Subject                   Reference          `json:"subject"`
	Encounter                 Reference          `json:"encounter"`
	AuthoredOn                string             `json:"authoredOn"`
	Requester                 Reference          `json:"requester"`
	DosageInstruction         []DosageText       `json:"dosageInstruction"`
	DispenseRequest           DispenseQuantities `json:"dispenseRequest"`
}

// DosageText adalah aturan pakai obat dalam bentuk teks.
type DosageText struct {
	Text string `json:"text"`
}

// DispenseQuantities adalah jumlah obat yang diserahkan apotek.
type DispenseQuantities struct {
	Quantity Quantity `json:"quantity"`
}

// Diagnosis adalah diagnosis dokter yang dipetakan ke Condition.
type Diagnosis struct {
	ID         uuid.UUID
	ICD10Code  string
	Notes      string
	RecordedAt time.Time
}

// Medication adalah satu obat di resep yang dipetakan ke MedicationRequest.
type Medication struct {
	ID        uuid.UUID
	Name      string
	Dosage    string
	Frequency string
	Quantity  int
}

// Record adalah seluruh data satu kunjungan yang akan dipetakan.
type Record struct {
	Parties      contract.EncounterParties
	Visit        contract.VisitRecord
	Diagnosis    *Diagnosis   // nil jika dokter belum mengisi diagnosis
	Medications  []Medication // kosong jika resep belum terbit
	PrescribedAt time.Time
}

// Options mengatur hasil pemetaan.
type Options struct {
	// PatientIHS diisi nomor IHS dari SATUSEHAT. Jika ada, resource Patient tidak ikut dikirim
	// (SATUSEHAT sudah memilikinya) dan semua resource merujuk ke Patient/{IHS}.
	PatientIHS string
}

// encounterStatus memetakan status kunjungan Puskesmas ke status Encounter FHIR.
var encounterStatus = map[string]string{
	contract.StatusRegistered: "arrived",
	contract.StatusTTVDone:    "in-progress",
	contract.StatusExamined:   "in-progress",
	contract.StatusCompleted:  "finished",
}

// vitalSigns adalah kode LOINC untuk setiap isian TTV.
var vitalSigns = []struct {
	code, display, unit string
	value               func(*contract.VitalSignRecord) float64
}{
	{"8480-6", "Systolic blood pressure", "mm[Hg]", func(v *contract.VitalSignRecord) float64 { return float64(v.SystolicBP) }},
	{"8462-4", "Diastolic blood pressure", "mm[Hg]", func(v *contract.VitalSignRecord) float64 { return float64(v.DiastolicBP) }},
	{"8310-5", "Body temperature", "Cel", func(v *contract.VitalSignRecord) float64 { return v.TemperatureC }},
	{"29463-7", "Body weight", "kg", func(v *contract.VitalSignRecord) float64 { return v.WeightKg }},
	{"8302-2", "Body height", "cm", func(v *contract.VitalSignRecord) float64 { return v.HeightCm }},
}

// MapBundle memetakan satu kunjungan menjadi Bundle transaction FHIR. Fungsi ini murni:
// tidak mengakses jaringan maupun database, dan hasilnya selalu sama untuk input yang sama.
func MapBundle(r Record, opt Options) Bundle {
	p := r.Parties
	urn := func(id uuid.UUID) string { return "urn:uuid:" + id.String() }
	orgRef := Reference{Reference: urn(p.Organization.ID), Display: p.Organization.Name}
	encounterURN := urn(r.Visit.ID)
	encRef := Reference{Reference: encounterURN}

	subject := Reference{Reference: urn(p.Patient.ID), Display: p.Patient.FullName}
	if opt.PatientIHS != "" {
		subject.Reference = "Patient/" + opt.PatientIHS
	}

	b := Bundle{ResourceType: "Bundle", Type: "transaction"}
	add := func(fullURL string, resource any, resourceType string) {
		b.Entry = append(b.Entry, Entry{FullURL: fullURL, Resource: resource, Request: EntryRequest{Method: "POST", URL: resourceType}})
	}

	if opt.PatientIHS == "" {
		add(urn(p.Patient.ID), MapPatient(p.Patient), "Patient")
	}
	add(urn(p.Organization.ID), Organization{
		ResourceType: "Organization", Active: true, Name: p.Organization.Name,
		Identifier: []Identifier{{System: systemLocalOrg, Value: p.Organization.Code}},
	}, "Organization")
	add(urn(p.Practitioner.ID), Practitioner{
		ResourceType: "Practitioner",
		Identifier:   []Identifier{{System: systemLocalSIP, Value: p.Practitioner.SIPNumber}},
		Name:         []HumanName{{Use: "official", Text: p.Practitioner.FullName}},
	}, "Practitioner")
	add(urn(p.Location.ID), Location{
		ResourceType: "Location", Name: p.Location.Name, ManagingOrganization: orgRef,
		Identifier: []Identifier{{System: systemLocalClinic, Value: p.Location.Code}},
	}, "Location")
	add(encounterURN, mapEncounter(r, subject, orgRef), "Encounter")

	if v := r.Visit.VitalSign; v != nil {
		for _, vs := range vitalSigns {
			add(urn(uuid.NewSHA1(r.Visit.ID, []byte(vs.code))), Observation{
				ResourceType: "Observation", Status: "final",
				Category: []CodeableConcept{{Coding: []Coding{{System: systemObsCategory, Code: "vital-signs", Display: "Vital Signs"}}}},
				Code:     CodeableConcept{Coding: []Coding{{System: SystemLOINC, Code: vs.code, Display: vs.display}}},
				Subject:  subject, Encounter: encRef, EffectiveDateTime: timestamp(v.RecordedAt),
				ValueQuantity: Quantity{Value: vs.value(v), Unit: vs.unit, System: SystemUCUM, Code: vs.unit},
			}, "Observation")
		}
	}

	if d := r.Diagnosis; d != nil {
		cond := Condition{
			ResourceType:   "Condition",
			ClinicalStatus: CodeableConcept{Coding: []Coding{{System: systemCondClinic, Code: "active", Display: "Active"}}},
			Category:       []CodeableConcept{{Coding: []Coding{{System: systemCondCat, Code: "encounter-diagnosis", Display: "Encounter Diagnosis"}}}},
			Code:           CodeableConcept{Coding: []Coding{{System: SystemICD10, Code: d.ICD10Code}}},
			Subject:        subject, Encounter: encRef, RecordedDate: timestamp(d.RecordedAt),
		}
		if d.Notes != "" {
			cond.Note = []Annotation{{Text: d.Notes}}
		}
		add(urn(d.ID), cond, "Condition")
	}

	for _, m := range r.Medications {
		add(urn(m.ID), MedicationRequest{
			ResourceType: "MedicationRequest", Status: "active", Intent: "order",
			// SATUSEHAT asli mewajibkan kode KFA; resep kita baru menyimpan nama obat.
			MedicationCodeableConcept: CodeableConcept{Text: m.Name},
			Subject:                   subject, Encounter: encRef, AuthoredOn: timestamp(r.PrescribedAt),
			Requester:         Reference{Reference: urn(p.Practitioner.ID), Display: p.Practitioner.FullName},
			DosageInstruction: []DosageText{{Text: strings.TrimSpace(m.Dosage + ", " + m.Frequency)}},
			DispenseRequest:   DispenseQuantities{Quantity: Quantity{Value: float64(m.Quantity)}},
		}, "MedicationRequest")
	}
	return b
}

// MapPatient memetakan pasien ke resource Patient, termasuk NIK dan nomor BPJS sebagai identifier.
func MapPatient(p contract.PatientIdentity) Patient {
	ids := []Identifier{{Use: "official", System: SystemNIK, Value: p.NIK}}
	if p.NoBPJS != "" {
		ids = append(ids, Identifier{Use: "official", System: SystemBPJS, Value: p.NoBPJS})
	}
	return Patient{
		ResourceType: "Patient", Identifier: ids, Active: true,
		Name:      []HumanName{{Use: "official", Text: p.FullName}},
		Gender:    gender(p.Gender),
		BirthDate: p.BirthDate.Format(time.DateOnly),
	}
}

func mapEncounter(r Record, subject, orgRef Reference) Encounter {
	p, v := r.Parties, r.Visit
	status := encounterStatus[v.Status]
	if status == "" {
		status = "unknown"
	}
	start := timestamp(v.RegisteredAt)
	e := Encounter{
		ResourceType: "Encounter",
		Identifier:   []Identifier{{System: systemLocalVisit, Value: v.ID.String()}},
		Status:       status,
		Class:        Coding{System: systemActCode, Code: "AMB", Display: "ambulatory"},
		Subject:      subject,
		Participant: []EncounterParticipant{{
			Type:       []CodeableConcept{{Coding: []Coding{{System: systemPartType, Code: "ATND", Display: "attender"}}}},
			Individual: Reference{Reference: "urn:uuid:" + p.Practitioner.ID.String(), Display: p.Practitioner.FullName},
		}},
		Period:          Period{Start: start},
		Location:        []EncounterLocation{{Location: Reference{Reference: "urn:uuid:" + p.Location.ID.String(), Display: p.Location.Name}}},
		ServiceProvider: orgRef,
		StatusHistory:   []StatusHistory{{Status: "arrived", Period: Period{Start: start}}},
	}
	if v.VitalSign != nil {
		e.ReasonCode = []CodeableConcept{{Text: v.VitalSign.ChiefComplaint}}
		// Pasien mulai ditangani sejak TTV dicatat.
		e.StatusHistory[0].Period.End = timestamp(v.VitalSign.RecordedAt)
		e.StatusHistory = append(e.StatusHistory, StatusHistory{Status: "in-progress", Period: Period{Start: timestamp(v.VitalSign.RecordedAt)}})
	}
	if status == "finished" {
		end := timestamp(v.UpdatedAt)
		e.Period.End = end
		e.StatusHistory[len(e.StatusHistory)-1].Period.End = end
		e.StatusHistory = append(e.StatusHistory, StatusHistory{Status: "finished", Period: Period{Start: end, End: end}})
	}
	return e
}

// gender memetakan L/P ke kode FHIR.
func gender(g string) string {
	switch strings.ToUpper(g) {
	case "L":
		return "male"
	case "P":
		return "female"
	}
	return "unknown"
}

// timestamp menulis waktu dalam format FHIR dengan zona waktu UTC.
func timestamp(t time.Time) string {
	if t.IsZero() {
		return ""
	}
	return t.UTC().Format(time.RFC3339)
}

// String menampilkan ringkasan Bundle tanpa data pribadi, aman untuk log.
func (b Bundle) String() string {
	count := map[string]int{}
	for _, e := range b.Entry {
		count[e.Request.URL]++
	}
	return fmt.Sprintf("Bundle(%d entry: %v)", len(b.Entry), count)
}
