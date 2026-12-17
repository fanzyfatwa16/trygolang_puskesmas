package visit

import (
	"GoLang/pkg/middleware"
	"GoLang/pkg/testdb"
	"context"
	"errors"
	"fmt"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

func openTestDB(t *testing.T) *gorm.DB {
	t.Helper()
	return testdb.Open(t, "001_init_master.sql", "003_init_visit_medical.sql", "004_add_bpjs_active.sql", "007_init_audit_logs.sql")
}

// testCtx meniru context petugas yang sudah login, karena pendaftaran wajib punya pelaku untuk audit.
func testCtx() context.Context {
	return middleware.WithIdentity(context.Background(), middleware.Identity{UserID: uuid.NewString(), Role: middleware.RolePetugas})
}

// seedVisits menyiapkan poli, dokter, dan n pasien, lalu mengembalikan kunjungan siap daftar.
func seedVisits(t *testing.T, db *gorm.DB, n int) []*Visit {
	t.Helper()
	tenantID := uuid.MustParse("11111111-1111-1111-1111-111111111111")
	clinicID, doctorID := uuid.New(), uuid.New()
	exec := func(sql string, args ...any) {
		t.Helper()
		if err := db.Exec(sql, args...).Error; err != nil {
			t.Fatal(err)
		}
	}
	exec("INSERT INTO clinics (id, tenant_id, code, name) VALUES (?, ?, 'UMUM', 'Poli Umum')", clinicID, tenantID)
	exec("INSERT INTO doctors (id, tenant_id, clinic_id, sip_number, full_name, specialization) VALUES (?, ?, ?, 'SIP-1', 'dr. Test', 'Umum')", doctorID, tenantID, clinicID)

	visits := make([]*Visit, n)
	for i := range visits {
		patientID := uuid.New()
		exec("INSERT INTO patients (id, tenant_id, nik, no_bpjs, gender, full_name, birth_date) VALUES (?, ?, ?, ?, 'L', 'Pasien Test', '1990-01-01')",
			patientID, tenantID, fmt.Sprintf("%016d", i), fmt.Sprintf("%013d", i))
		visits[i] = &Visit{
			ID: uuid.New(), TenantID: tenantID, PatientID: patientID, ClinicID: clinicID, DoctorID: doctorID,
			VisitDate: time.Date(2026, 12, 16, 0, 0, 0, 0, time.UTC), Status: StatusRegistered,
		}
	}
	return visits
}

// registerAll mendaftarkan semua kunjungan secara serentak.
func registerAll(repo *GormRepository, visits []*Visit) ([]*Queue, []error) {
	queues, errs := make([]*Queue, len(visits)), make([]error, len(visits))
	start := make(chan struct{})
	var wg sync.WaitGroup
	for i, v := range visits {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			queues[i], errs[i] = repo.RegisterVisitWithQueue(testCtx(), v)
		}()
	}
	close(start)
	wg.Wait()
	return queues, errs
}

// Sepuluh petugas mendaftar bersamaan, termasuk pasien pertama hari itu: semua harus berhasil
// dengan nomor 1 sampai 10 tanpa kembar dan tanpa loncat.
func TestConcurrentQueueGeneration(t *testing.T) {
	db := openTestDB(t)
	visits := seedVisits(t, db, 10)
	queues, errs := registerAll(NewGormRepository(db), visits)

	seen := map[int]bool{}
	for i := range visits {
		if errs[i] != nil {
			t.Errorf("pendaftaran %d gagal: %v", i, errs[i])
			continue
		}
		if seen[queues[i].QueueNumber] {
			t.Errorf("nomor antrean kembar: %d", queues[i].QueueNumber)
		}
		seen[queues[i].QueueNumber] = true
	}
	for n := 1; n <= len(visits); n++ {
		if !seen[n] {
			t.Errorf("nomor antrean %d tidak terbit", n)
		}
	}
}

// Klik ganda untuk pasien yang sama: hanya satu yang tersimpan dan sisanya dibatalkan seluruhnya.
func TestConcurrentDoubleSubmit(t *testing.T) {
	db := openTestDB(t)
	first := seedVisits(t, db, 1)[0]
	visits := make([]*Visit, 10)
	for i := range visits {
		v := *first
		v.ID = uuid.New()
		visits[i] = &v
	}
	_, errs := registerAll(NewGormRepository(db), visits)

	success := 0
	for _, err := range errs {
		if err == nil {
			success++
		} else if !errors.Is(err, ErrDuplicateVisit) {
			t.Errorf("error = %v, want ErrDuplicateVisit", err)
		}
	}
	var visitCount, queueCount int64
	db.Model(&Visit{}).Count(&visitCount)
	db.Model(&Queue{}).Count(&queueCount)
	if success != 1 || visitCount != 1 || queueCount != 1 {
		t.Fatalf("berhasil = %d, visits = %d, queues = %d, want masing-masing 1", success, visitCount, queueCount)
	}
}
