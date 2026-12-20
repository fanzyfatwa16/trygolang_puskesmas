package fhir

import (
	"GoLang/internal/contract"
	"encoding/json"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
)

func sampleRecord() Record {
	at := time.Date(2026, 12, 18, 1, 0, 0, 0, time.UTC)
	return Record{
		Parties: contract.EncounterParties{
			Organization: contract.Organization{ID: uuid.New(), Code: "PKM-MENTENG", Name: "Puskesmas Menteng"},
			Patient: contract.PatientIdentity{
				ID: uuid.New(), NIK: "3171010101900001", NoBPJS: "0001234567890", FullName: "Budi Santoso",
				Gender: "L", BirthDate: time.Date(1990, 1, 1, 0, 0, 0, 0, time.UTC),
			},
			Practitioner: contract.Practitioner{ID: uuid.New(), FullName: "dr. Andi", SIPNumber: "SIP-001"},
			Location:     contract.Location{ID: uuid.New(), Code: "UMUM", Name: "Poli Umum"},
		},
		Visit: contract.VisitRecord{
			ID: uuid.New(), Status: contract.StatusCompleted, QueueCode: "A-001",
			RegisteredAt: at, UpdatedAt: at.Add(40 * time.Minute),
			VitalSign: &contract.VitalSignRecord{
				ChiefComplaint: "demam", SystolicBP: 120, DiastolicBP: 80, TemperatureC: 37.5,
				WeightKg: 60, HeightCm: 165, RecordedAt: at.Add(10 * time.Minute),
			},
		},
		Diagnosis:    &Diagnosis{ID: uuid.New(), ICD10Code: "J00", Notes: "common cold", RecordedAt: at.Add(30 * time.Minute)},
		Medications:  []Medication{{ID: uuid.New(), Name: "Paracetamol 500mg", Dosage: "500mg", Frequency: "3x1", Quantity: 10}},
		PrescribedAt: at.Add(40 * time.Minute),
	}
}

// resources mengelompokkan resource Bundle per tipe dalam bentuk JSON umum, seperti yang dibaca SATUSEHAT.
func resources(t *testing.T, b Bundle) map[string][]map[string]any {
	t.Helper()
	raw, err := json.Marshal(b)
	if err != nil {
		t.Fatal(err)
	}
	var parsed struct {
		Entry []struct {
			Resource map[string]any `json:"resource"`
		} `json:"entry"`
	}
	if err := json.Unmarshal(raw, &parsed); err != nil {
		t.Fatal(err)
	}
	out := map[string][]map[string]any{}
	for _, e := range parsed.Entry {
		rt := e.Resource["resourceType"].(string)
		out[rt] = append(out[rt], e.Resource)
	}
	return out
}

// Latihan Hari 5: no_bpjs dipetakan sebagai identifier Patient dengan system BPJS.
func TestPatientIdentifiers(t *testing.T) {
	r := sampleRecord()
	got := resources(t, MapBundle(r, Options{}))["Patient"]
	if len(got) != 1 {
		t.Fatalf("Patient = %d, want 1", len(got))
	}
	p := got[0]
	ids := map[string]string{}
	for _, raw := range p["identifier"].([]any) {
		id := raw.(map[string]any)
		ids[id["system"].(string)] = id["value"].(string)
	}
	want := map[string]string{
		"https://fhir.kemkes.go.id/id/nik": "3171010101900001",
		"http://fhir.kemkes.go.id/id/bpjs": "0001234567890",
	}
	if !reflect.DeepEqual(ids, want) {
		t.Errorf("identifier = %v, want %v", ids, want)
	}
	if p["gender"] != "male" || p["birthDate"] != "1990-01-01" {
		t.Errorf("gender/birthDate = %v/%v", p["gender"], p["birthDate"])
	}

	// Pasien tanpa nomor BPJS tidak boleh punya identifier BPJS kosong.
	r.Parties.Patient.NoBPJS, r.Parties.Patient.Gender = "", "P"
	p = resources(t, MapBundle(r, Options{}))["Patient"][0]
	if n := len(p["identifier"].([]any)); n != 1 || p["gender"] != "female" {
		t.Errorf("tanpa BPJS: identifier = %d, gender = %v", n, p["gender"])
	}
}

func TestBundleContents(t *testing.T) {
	b := MapBundle(sampleRecord(), Options{})
	if b.ResourceType != "Bundle" || b.Type != "transaction" {
		t.Fatalf("bundle = %s/%s", b.ResourceType, b.Type)
	}
	count := map[string]int{}
	for _, e := range b.Entry {
		count[e.Request.URL]++
		if e.Request.Method != "POST" || !strings.HasPrefix(e.FullURL, "urn:uuid:") {
			t.Errorf("entry %s: request %s, fullUrl %s", e.Request.URL, e.Request.Method, e.FullURL)
		}
	}
	want := map[string]int{
		"Patient": 1, "Organization": 1, "Practitioner": 1, "Location": 1, "Encounter": 1,
		"Observation": 5, "Condition": 1, "MedicationRequest": 1,
	}
	if !reflect.DeepEqual(count, want) {
		t.Errorf("isi Bundle = %v, want %v", count, want)
	}

	got := resources(t, b)
	enc := got["Encounter"][0]
	if enc["status"] != "finished" || enc["class"].(map[string]any)["code"] != "AMB" {
		t.Errorf("Encounter status/class = %v/%v", enc["status"], enc["class"])
	}
	if n := len(enc["statusHistory"].([]any)); n != 3 {
		t.Errorf("statusHistory = %d, want 3 (arrived, in-progress, finished)", n)
	}
	cond := got["Condition"][0]["code"].(map[string]any)["coding"].([]any)[0].(map[string]any)
	if cond["system"] != SystemICD10 || cond["code"] != "J00" {
		t.Errorf("Condition coding = %v", cond)
	}

	loinc := map[string]float64{}
	for _, o := range got["Observation"] {
		code := o["code"].(map[string]any)["coding"].([]any)[0].(map[string]any)["code"].(string)
		loinc[code] = o["valueQuantity"].(map[string]any)["value"].(float64)
	}
	wantLOINC := map[string]float64{"8480-6": 120, "8462-4": 80, "8310-5": 37.5, "29463-7": 60, "8302-2": 165}
	if !reflect.DeepEqual(loinc, wantLOINC) {
		t.Errorf("TTV = %v, want %v", loinc, wantLOINC)
	}
}

// Dengan nomor IHS, Patient tidak ikut dikirim dan semua resource merujuk ke Patient/{IHS}.
func TestBundleWithPatientIHS(t *testing.T) {
	b := MapBundle(sampleRecord(), Options{PatientIHS: "P01234567890"})
	raw, _ := json.Marshal(b)
	got := resources(t, b)
	if len(got["Patient"]) != 0 {
		t.Error("Patient tidak boleh ikut dikirim jika IHS sudah diketahui")
	}
	for _, rt := range []string{"Encounter", "Observation", "Condition", "MedicationRequest"} {
		for _, res := range got[rt] {
			if ref := res["subject"].(map[string]any)["reference"]; ref != "Patient/P01234567890" {
				t.Errorf("%s.subject = %v", rt, ref)
			}
		}
	}
	if strings.Contains(string(raw), "3171010101900001") || strings.Contains(string(raw), "0001234567890") {
		t.Error("NIK/BPJS tidak perlu dikirim lagi setelah IHS diketahui")
	}
}

// Kunjungan yang belum selesai tetap bisa dipratinjau dengan status Encounter yang sesuai.
func TestEncounterStatusFollowsVisit(t *testing.T) {
	for status, want := range map[string]string{
		contract.StatusRegistered: "arrived", contract.StatusTTVDone: "in-progress",
		contract.StatusExamined: "in-progress", contract.StatusCompleted: "finished",
	} {
		r := sampleRecord()
		r.Visit.Status = status
		if status == contract.StatusRegistered {
			r.Visit.VitalSign, r.Diagnosis, r.Medications = nil, nil, nil
		}
		enc := resources(t, MapBundle(r, Options{}))["Encounter"][0]
		if enc["status"] != want {
			t.Errorf("%s: Encounter.status = %v, want %s", status, enc["status"], want)
		}
		if _, hasEnd := enc["period"].(map[string]any)["end"]; hasEnd != (want == "finished") {
			t.Errorf("%s: period.end hanya untuk kunjungan selesai", status)
		}
	}
}

// Hasil pemetaan harus sama setiap kali, supaya pratinjau dan kiriman bisa dibandingkan.
func TestMapBundleDeterministic(t *testing.T) {
	r := sampleRecord()
	a, _ := json.Marshal(MapBundle(r, Options{}))
	b, _ := json.Marshal(MapBundle(r, Options{}))
	if string(a) != string(b) {
		t.Error("MapBundle menghasilkan output berbeda untuk input yang sama")
	}
}

// Ringkasan untuk log tidak boleh memuat data pribadi.
func TestBundleStringHasNoPII(t *testing.T) {
	s := MapBundle(sampleRecord(), Options{}).String()
	for _, secret := range []string{"3171010101900001", "0001234567890", "Budi", "demam", "J00"} {
		if strings.Contains(s, secret) {
			t.Errorf("String() memuat %q: %s", secret, s)
		}
	}
}
