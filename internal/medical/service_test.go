package medical

import (
	"GoLang/internal/contract"
	"GoLang/pkg/middleware"
	"GoLang/pkg/testdb"
	"context"
	"errors"
	"testing"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

const testTenant = "11111111-1111-1111-1111-111111111111"

// fakeVisits meniru visit-svc; updateErr meniru kegagalan saat mengubah status.
type fakeVisits struct {
	state     contract.VisitState
	updateErr error
}

func (f *fakeVisits) GetVisitState(context.Context, uuid.UUID, uuid.UUID) (contract.VisitState, error) {
	return f.state, nil
}

func (f *fakeVisits) UpdateVisitStatus(_ context.Context, _, _ uuid.UUID, newStatus string) error {
	if f.updateErr == nil {
		f.state.Status = newStatus
	}
	return f.updateErr
}

func seedVisit(t *testing.T) (*gorm.DB, string, uuid.UUID) {
	t.Helper()
	db := testdb.Open(t, "001_init_master.sql", "002_seed_master.sql", "003_init_visit_medical.sql", "007_init_audit_logs.sql")
	visitID := uuid.New()
	var doctorID uuid.UUID
	if err := db.Raw(`INSERT INTO visits (id, tenant_id, patient_id, clinic_id, doctor_id, visit_date, status)
		SELECT ?, d.tenant_id, p.id, d.clinic_id, d.id, '2026-12-16', 'TTV_DONE'
		FROM doctors d JOIN patients p ON p.tenant_id = d.tenant_id WHERE d.tenant_id = ? LIMIT 1
		RETURNING doctor_id`, visitID, testTenant).Row().Scan(&doctorID); err != nil {
		t.Fatal(err)
	}
	return db, visitID.String(), doctorID
}

// Status gagal diubah: diagnosis ikut dibatalkan. Setelah pulih, dokter bisa mengulang, termasuk
// jika status ternyata sudah EXAMINED tetapi diagnosisnya belum tersimpan.
func TestDiagnosisRollbackAndRetry(t *testing.T) {
	db, visitID, doctorID := seedVisit(t)
	visits := &fakeVisits{state: contract.VisitState{Status: contract.StatusTTVDone, DoctorID: doctorID}, updateErr: contract.ErrUnavailable}
	svc := NewService(NewGormRepository(db), visits)
	ctx := middleware.WithIdentity(context.Background(), middleware.Identity{UserID: uuid.NewString(), Role: middleware.RoleDokter})
	req := CreateDiagnosisRequest{DoctorID: doctorID.String(), Anamnesis: "demam", ICD10Code: "A09.9", DiagnosisNotes: "catatan"}
	rx := CreatePrescriptionRequest{DoctorID: doctorID.String(), Items: []PrescriptionItemRequest{{MedicineName: "Oralit", Dosage: "1 sachet", Frequency: "3x sehari", Quantity: 6}}}

	count := func(table string) (n int64) { db.Table(table).Count(&n); return }
	if _, err := svc.CreateDiagnosis(ctx, testTenant, visitID, req); !errors.Is(err, contract.ErrUnavailable) || count("diagnoses") != 0 {
		t.Fatalf("error = %v, diagnoses = %d", err, count("diagnoses"))
	}

	visits.updateErr = nil
	visits.state.Status = contract.StatusExamined
	if _, err := svc.CreatePrescription(ctx, testTenant, visitID, rx); !errors.Is(err, ErrDiagnosisRequired) {
		t.Fatalf("resep tanpa diagnosis: error = %v", err)
	}
	if _, err := svc.CreateDiagnosis(ctx, testTenant, visitID, req); err != nil {
		t.Fatalf("pengulangan diagnosis gagal: %v", err)
	}
	if _, err := svc.CreateDiagnosis(ctx, testTenant, visitID, req); !errors.Is(err, ErrDiagnosisExists) {
		t.Fatalf("diagnosis kedua: error = %v", err)
	}

	visits.updateErr = contract.ErrUnavailable
	if _, err := svc.CreatePrescription(ctx, testTenant, visitID, rx); !errors.Is(err, contract.ErrUnavailable) || count("prescriptions") != 0 || count("prescription_items") != 0 {
		t.Fatalf("resep harus dibatalkan seluruhnya: error = %v", err)
	}
	visits.updateErr = nil
	if _, err := svc.CreatePrescription(ctx, testTenant, visitID, rx); err != nil || count("prescription_items") != 1 {
		t.Fatalf("resep gagal: %v", err)
	}
}
