package master

import (
	"context"
	"errors"
	"fmt"
	"io"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/google/uuid"
)

// fakeImportRepo menyimpan batch di memori dan bisa diatur gagal pada batch ke-n.
type fakeImportRepo struct {
	failAt  int32
	batches atomic.Int32
	mu      sync.Mutex
	saved   int
	sizes   []int
	block   chan struct{} // jika diisi, ImportBatch menunggu sampai channel ditutup
}

func (f *fakeImportRepo) ImportBatch(_ context.Context, _ uuid.UUID, patients []Patient) (map[int]string, error) {
	if f.block != nil {
		<-f.block
	}
	n := f.batches.Add(1)
	if f.failAt > 0 && n >= f.failAt {
		return nil, errors.New("koneksi database terputus")
	}
	f.mu.Lock()
	f.saved += len(patients)
	f.sizes = append(f.sizes, len(patients))
	f.mu.Unlock()
	return nil, nil
}

func (f *fakeImportRepo) RecordImport(context.Context, uuid.UUID, ImportSummary) error { return nil }

func csvRows(n int) io.Reader {
	var b strings.Builder
	b.WriteString("nik,no_bpjs,full_name,birth_date,gender\n")
	for i := range n {
		fmt.Fprintf(&b, "3171%012d,8%012d,Pasien %d,1990-01-01,L\n", i, i, i)
	}
	return strings.NewReader(b.String())
}

func TestImportBatchesOf500(t *testing.T) {
	repo := &fakeImportRepo{}
	svc := newTestService().SetImporter(repo)
	summary, err := svc.ImportPatientsCSV(context.Background(), seedTenant01ID.String(), csvRows(2_345))
	if err != nil {
		t.Fatal(err)
	}
	if summary.Imported != 2_345 || repo.saved != 2_345 {
		t.Errorf("imported = %d, saved = %d", summary.Imported, repo.saved)
	}
	for _, size := range repo.sizes {
		if size > importBatchSize {
			t.Errorf("batch berisi %d baris, maksimal %d", size, importBatchSize)
		}
	}
}

// Database gagal di tengah jalan: import berhenti dengan error, tidak menggantung.
func TestImportStopsOnDatabaseError(t *testing.T) {
	repo := &fakeImportRepo{failAt: 2}
	svc := newTestService().SetImporter(repo)
	done := make(chan error, 1)
	go func() {
		_, err := svc.ImportPatientsCSV(context.Background(), seedTenant01ID.String(), csvRows(20_000))
		done <- err
	}()
	select {
	case err := <-done:
		if err == nil || !strings.Contains(err.Error(), "koneksi database terputus") {
			t.Errorf("err = %v", err)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("import menggantung setelah database gagal")
	}
}

// Satu import per Puskesmas; Puskesmas lain tetap boleh import bersamaan.
func TestImportOnePerTenant(t *testing.T) {
	repo := &fakeImportRepo{block: make(chan struct{})}
	svc := newTestService().SetImporter(repo)
	first := make(chan error, 1)
	go func() {
		_, err := svc.ImportPatientsCSV(context.Background(), seedTenant01ID.String(), csvRows(10))
		first <- err
	}()
	// Tunggu sampai import pertama benar-benar berjalan.
	deadline := time.Now().Add(5 * time.Second)
	for {
		if _, busy := svc.importing.Load(seedTenant01ID); busy {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("import pertama tidak berjalan")
		}
		time.Sleep(5 * time.Millisecond)
	}

	if _, err := svc.ImportPatientsCSV(context.Background(), seedTenant01ID.String(), csvRows(1)); !errors.Is(err, ErrImportInProgress) {
		t.Errorf("import kedua di Menteng: err = %v, want ErrImportInProgress", err)
	}
	gambir := make(chan error, 1)
	go func() {
		_, err := svc.ImportPatientsCSV(context.Background(), seedTenant02ID.String(), csvRows(1))
		gambir <- err
	}()
	close(repo.block)
	if err := <-first; err != nil {
		t.Errorf("import pertama: %v", err)
	}
	if err := <-gambir; err != nil {
		t.Errorf("import Gambir: %v", err)
	}
	// Setelah selesai, Menteng boleh import lagi.
	if _, err := svc.ImportPatientsCSV(context.Background(), seedTenant01ID.String(), csvRows(1)); err != nil {
		t.Errorf("import setelah selesai: %v", err)
	}
}

func TestImportMaxRows(t *testing.T) {
	svc := newTestService().SetImporter(&fakeImportRepo{})
	summary, err := svc.ImportPatientsCSV(context.Background(), seedTenant01ID.String(), csvRows(MaxImportRows+5))
	if err != nil {
		t.Fatal(err)
	}
	if summary.TotalRows != MaxImportRows || summary.Imported != MaxImportRows {
		t.Errorf("total = %d, imported = %d, want %d", summary.TotalRows, summary.Imported, MaxImportRows)
	}
	if len(summary.Errors) != 1 || !strings.Contains(summary.Errors[0].Message, "maksimal") {
		t.Errorf("errors = %v", summary.Errors)
	}
}

// Ratusan baris salah: daftar error dibatasi 100, tetapi jumlah gagal tetap dihitung semua.
func TestImportErrorListIsCapped(t *testing.T) {
	var b strings.Builder
	b.WriteString("nik,no_bpjs,full_name,birth_date,gender\n")
	for i := range 300 {
		fmt.Fprintf(&b, "123,8%012d,Salah %d,1990-01-01,L\n", i, i)
	}
	svc := newTestService().SetImporter(&fakeImportRepo{})
	summary, err := svc.ImportPatientsCSV(context.Background(), seedTenant01ID.String(), strings.NewReader(b.String()))
	if err != nil {
		t.Fatal(err)
	}
	if summary.Failed != 300 || len(summary.Errors) != maxReportedErrors || !summary.ErrorsTruncated {
		t.Errorf("failed = %d, errors = %d, truncated = %v", summary.Failed, len(summary.Errors), summary.ErrorsTruncated)
	}
}

// Daftar error urut per baris dan berisi 100 baris paling awal, walau worker selesai tidak berurutan.
func TestImportErrorsSortedEarliestFirst(t *testing.T) {
	var b strings.Builder
	b.WriteString("nik,no_bpjs,full_name,birth_date,gender\n")
	for i := range 5_000 {
		fmt.Fprintf(&b, "123,8%012d,Salah %d,1990-01-01,L\n", i, i)
	}
	svc := newTestService().SetImporter(&fakeImportRepo{})
	summary, err := svc.ImportPatientsCSV(context.Background(), seedTenant01ID.String(), strings.NewReader(b.String()))
	if err != nil {
		t.Fatal(err)
	}
	for i, e := range summary.Errors {
		if e.Line != i+2 { // baris 1 adalah judul kolom
			t.Fatalf("errors[%d].line = %d, want %d", i, e.Line, i+2)
		}
	}
}
