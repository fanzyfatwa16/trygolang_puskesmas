package master

import (
	"GoLang/pkg/validator"
	"context"
	"encoding/csv"
	"errors"
	"fmt"
	"io"
	"runtime"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"
)

const (
	// MaxImportBytes membatasi ukuran file CSV (100.000 baris pasien kira-kira 12 MB).
	MaxImportBytes = 20 << 20
	// MaxImportRows membatasi jumlah baris data dalam satu file.
	MaxImportRows = 100_000
	// importBatchSize adalah jumlah baris per INSERT ke PostgreSQL.
	importBatchSize = 500
	// maxReportedErrors membatasi daftar error di respons agar tetap kecil walau semua baris salah.
	maxReportedErrors = 100
)

var (
	// ErrImportHeader menandakan baris judul CSV tidak sesuai format.
	ErrImportHeader = errors.New("baris pertama CSV harus berisi judul kolom: nik,no_bpjs,full_name,birth_date,gender (phone dan address boleh ditambahkan)")
	// ErrImportEmpty menandakan file tidak berisi baris data.
	ErrImportEmpty = errors.New("file CSV tidak berisi data pasien")
	// ErrImportInProgress menandakan import lain di Puskesmas yang sama belum selesai.
	ErrImportInProgress = errors.New("import lain di Puskesmas ini masih berjalan, tunggu sampai selesai")
	// ErrImportNotConfigured menandakan service dibuat tanpa penyimpanan import.
	ErrImportNotConfigured = errors.New("fitur import belum dikonfigurasi")
)

// importColumns adalah kolom yang dikenali. Kolom lain ditolak, sama seperti DTO yang hanya
// menerima field tertentu (misalnya id atau bpjs_active tidak bisa diisi lewat CSV).
var importColumns = map[string]bool{
	"nik": true, "no_bpjs": true, "full_name": true, "birth_date": true, "gender": true, "phone": false, "address": false,
}

// ImportRepository menyimpan hasil import pasien.
type ImportRepository interface {
	// ImportBatch menyimpan satu batch dan mengembalikan baris yang dilewati karena NIK atau
	// nomor BPJS-nya sudah terdaftar (key: indeks di slice, value: alasan).
	ImportBatch(ctx context.Context, tenantID uuid.UUID, patients []Patient) (skipped map[int]string, err error)
	// RecordImport mencatat ringkasan import ke audit log.
	RecordImport(ctx context.Context, tenantID uuid.UUID, summary ImportSummary) error
}

// ImportError adalah satu baris yang gagal diimport. NIK disamarkan.
type ImportError struct {
	Line    int    `json:"line"`
	NIK     string `json:"nik,omitempty"`
	Message string `json:"message"`
}

// ImportSummary adalah ringkasan hasil import.
type ImportSummary struct {
	TotalRows       int           `json:"total_rows"`
	Imported        int           `json:"imported"`
	Failed          int           `json:"failed"`
	Errors          []ImportError `json:"errors"`
	ErrorsTruncated bool          `json:"errors_truncated"` // true jika error lebih dari 100 dan sisanya tidak ditampilkan
	Workers         int           `json:"workers"`
	DurationMS      int64         `json:"duration_ms"`
}

// SetImporter memasang penyimpanan untuk import CSV.
func (s *Service) SetImporter(repo ImportRepository) *Service {
	s.importRepo = repo
	return s
}

type importRow struct {
	line int
	req  CreatePatientRequest
}

// collector mengumpulkan hasil dari banyak worker sekaligus.
type collector struct {
	mu      sync.Mutex
	summary ImportSummary
}

func (c *collector) fail(line int, nik, message string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.summary.Failed++
	masked := ""
	if nik != "" {
		masked = validator.MaskNIK(nik)
	}
	e := ImportError{Line: line, NIK: masked, Message: message}
	if len(c.summary.Errors) < maxReportedErrors {
		c.summary.Errors = append(c.summary.Errors, e)
		return
	}
	// Daftar sudah penuh: worker selesai tidak berurutan, jadi yang disimpan adalah 100 baris paling awal.
	c.summary.ErrorsTruncated = true
	latest := 0
	for i, existing := range c.summary.Errors {
		if existing.Line > c.summary.Errors[latest].Line {
			latest = i
		}
	}
	if line < c.summary.Errors[latest].Line {
		c.summary.Errors[latest] = e
	}
}

func (c *collector) imported(n int) {
	c.mu.Lock()
	c.summary.Imported += n
	c.mu.Unlock()
}

// ImportPatientsCSV membaca CSV secara streaming (tidak dimuat sekaligus ke memori), membagikan baris
// ke beberapa worker lewat buffered channel, lalu menyimpan per 500 baris. Semua pasien diikat ke
// tenant dari token. Baris yang salah dicatat di ringkasan tanpa menghentikan baris lainnya.
func (s *Service) ImportPatientsCSV(ctx context.Context, rawTenant string, r io.Reader) (ImportSummary, error) {
	start := time.Now()
	if s.importRepo == nil {
		return ImportSummary{}, ErrImportNotConfigured
	}
	tenantID, err := s.resolveTenantID(ctx, rawTenant)
	if err != nil {
		return ImportSummary{}, err
	}
	// Satu import per Puskesmas pada satu waktu, supaya dua file besar tidak saling berebut NIK.
	if _, busy := s.importing.LoadOrStore(tenantID, struct{}{}); busy {
		return ImportSummary{}, ErrImportInProgress
	}
	defer s.importing.Delete(tenantID)

	reader := csv.NewReader(r)
	reader.ReuseRecord = false
	header, err := reader.Read()
	if errors.Is(err, io.EOF) {
		return ImportSummary{}, ErrImportEmpty
	}
	if err != nil {
		return ImportSummary{}, readError(err)
	}
	index, err := parseHeader(header)
	if err != nil {
		return ImportSummary{}, err
	}
	reader.FieldsPerRecord = len(header)

	ctx, cancel := context.WithCancelCause(ctx)
	defer cancel(nil)
	workers := min(max(runtime.NumCPU(), 2), 8)
	jobs := make(chan importRow, workers*2)
	col := &collector{summary: ImportSummary{Workers: workers, Errors: []ImportError{}}}

	var wg sync.WaitGroup
	for range workers {
		wg.Add(1)
		go func() {
			defer wg.Done()
			s.importWorker(ctx, cancel, tenantID, jobs, col)
		}()
	}

	readErr := s.readRows(ctx, reader, index, jobs, col)
	close(jobs)
	wg.Wait()

	slices.SortFunc(col.summary.Errors, func(a, b ImportError) int { return a.Line - b.Line })
	col.summary.DurationMS = time.Since(start).Milliseconds()
	summary := col.summary
	// Kegagalan database dari worker lebih penting dilaporkan daripada error pembacaan.
	if cause := context.Cause(ctx); cause != nil && !errors.Is(cause, context.Canceled) {
		return summary, cause
	}
	if readErr != nil {
		return summary, readErr
	}
	if summary.TotalRows == 0 {
		return summary, ErrImportEmpty
	}
	// Audit dicatat walau semua baris gagal, supaya percobaan import tetap terlacak.
	if err := s.importRepo.RecordImport(context.WithoutCancel(ctx), tenantID, summary); err != nil {
		return summary, fmt.Errorf("gagal mencatat audit import: %w", err)
	}
	return summary, nil
}

// readRows membaca CSV satu baris demi satu baris. Duplikat di dalam file diperiksa di sini (satu
// goroutine), supaya baris yang menang selalu yang muncul lebih dulu.
func (s *Service) readRows(ctx context.Context, reader *csv.Reader, index map[string]int, jobs chan<- importRow, col *collector) error {
	seenNIK := map[string]int{}
	rows := 0
	count := func() {
		rows++
		col.mu.Lock()
		col.summary.TotalRows = rows
		col.mu.Unlock()
	}
	seenBPJS := map[string]int{}
	get := func(record []string, column string) string {
		if i, ok := index[column]; ok {
			return strings.TrimSpace(record[i])
		}
		return ""
	}

	for {
		record, err := reader.Read()
		if errors.Is(err, io.EOF) {
			return nil
		}
		line, _ := reader.FieldPos(0)
		if rows == MaxImportRows {
			col.fail(line, "", fmt.Sprintf("maksimal %d baris per file, baris ini dan seterusnya tidak diproses", MaxImportRows))
			return nil
		}
		if err != nil {
			var parseErr *csv.ParseError
			if !errors.As(err, &parseErr) {
				return readError(err) // misalnya file melebihi batas ukuran atau koneksi putus
			}
			count()
			if errors.Is(err, csv.ErrFieldCount) {
				col.fail(parseErr.Line, "", fmt.Sprintf("jumlah kolom harus %d", len(index)))
			} else {
				col.fail(parseErr.Line, "", "format CSV rusak (periksa tanda kutip)")
			}
			continue
		}

		count()

		row := importRow{line: line, req: CreatePatientRequest{
			NIK: get(record, "nik"), NoBPJS: get(record, "no_bpjs"), FullName: get(record, "full_name"),
			BirthDate: get(record, "birth_date"), Gender: get(record, "gender"),
			Phone: get(record, "phone"), Address: get(record, "address"),
		}}
		if first, dup := seenNIK[row.req.NIK]; dup && row.req.NIK != "" {
			col.fail(line, row.req.NIK, fmt.Sprintf("NIK sama dengan baris %d", first))
			continue
		}
		if first, dup := seenBPJS[row.req.NoBPJS]; dup && row.req.NoBPJS != "" {
			col.fail(line, row.req.NIK, fmt.Sprintf("nomor BPJS sama dengan baris %d", first))
			continue
		}
		seenNIK[row.req.NIK], seenBPJS[row.req.NoBPJS] = line, line

		select {
		case jobs <- row:
		case <-ctx.Done():
			return nil // dibatalkan: client memutus koneksi atau database gagal
		}
	}
}

// importWorker memvalidasi baris lalu menyimpannya per batch.
func (s *Service) importWorker(ctx context.Context, cancel context.CancelCauseFunc, tenantID uuid.UUID, jobs <-chan importRow, col *collector) {
	batch := make([]Patient, 0, importBatchSize)
	lines := make([]int, 0, importBatchSize)
	flush := func() {
		if len(batch) == 0 || ctx.Err() != nil {
			return
		}
		skipped, err := s.importRepo.ImportBatch(ctx, tenantID, batch)
		if err != nil {
			cancel(fmt.Errorf("gagal menyimpan batch import: %w", err))
			return
		}
		for i, reason := range skipped {
			col.fail(lines[i], batch[i].NIK, reason)
		}
		col.imported(len(batch) - len(skipped))
		batch, lines = batch[:0], lines[:0]
	}

	for row := range jobs {
		if ctx.Err() != nil {
			continue // kosongkan channel supaya pembaca tidak tertahan
		}
		p, err := newPatient(row.req)
		if err != nil {
			col.fail(row.line, row.req.NIK, strings.TrimPrefix(err.Error(), "gagal validasi pasien: "))
			continue
		}
		p.TenantID = tenantID
		batch, lines = append(batch, *p), append(lines, row.line)
		if len(batch) == importBatchSize {
			flush()
		}
	}
	flush()
}

// parseHeader memetakan nama kolom ke posisinya. Huruf besar/kecil dan BOM dari Excel diabaikan.
func parseHeader(header []string) (map[string]int, error) {
	index := make(map[string]int, len(header))
	for i, raw := range header {
		name := strings.ToLower(strings.TrimSpace(strings.TrimPrefix(raw, "\ufeff")))
		if _, known := importColumns[name]; !known {
			return nil, fmt.Errorf("%w; kolom %q tidak dikenal", ErrImportHeader, name)
		}
		if _, dup := index[name]; dup {
			return nil, fmt.Errorf("%w; kolom %q ditulis dua kali", ErrImportHeader, name)
		}
		index[name] = i
	}
	for name, required := range importColumns {
		if _, ok := index[name]; required && !ok {
			return nil, fmt.Errorf("%w; kolom %q tidak ada", ErrImportHeader, name)
		}
	}
	return index, nil
}

// ErrImportRead membungkus kegagalan membaca file, misalnya file melebihi batas ukuran.
var ErrImportRead = errors.New("file CSV tidak bisa dibaca")

func readError(err error) error {
	var parseErr *csv.ParseError
	if errors.As(err, &parseErr) {
		return fmt.Errorf("%w; baris %d: %v", ErrImportHeader, parseErr.Line, parseErr.Err)
	}
	return fmt.Errorf("%w: %w", ErrImportRead, err)
}
