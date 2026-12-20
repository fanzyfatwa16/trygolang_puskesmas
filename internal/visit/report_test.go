package visit

import (
	"bytes"
	"compress/zlib"
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strings"
	"testing"
	"time"

	"GoLang/internal/contract"
	"GoLang/pkg/middleware"
	"GoLang/pkg/validator"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
)

// GetReportNames pada fakeMaster hanya mengenal pasien, dokter, dan poli test. NIK sudah tersamar,
// sama seperti jawaban master-svc.
func (fakeMaster) GetReportNames(_ context.Context, tenantID uuid.UUID, _, _, _ []uuid.UUID) (contract.ReportNames, error) {
	if tenantID == masterDownID {
		return contract.ReportNames{}, fmt.Errorf("%w: rahasia alamat service", contract.ErrUnavailable)
	}
	return contract.ReportNames{
		PuskesmasName: "Puskesmas Uji Coba",
		Patients:      map[uuid.UUID]contract.ReportPatient{testPatient: {FullName: "Budi Santoso", NIKMasked: "3171********0001"}},
		Doctors:       map[uuid.UUID]string{testDoctor: "dr. Rina"},
		Clinics:       map[uuid.UUID]string{testClinic: "Poli Umum"},
	}, nil
}

// fakeReportRepo mengembalikan baris yang disiapkan dan mencatat audit yang ditulis.
type fakeReportRepo struct {
	Repository
	rows    []ReportRow
	calls   int
	audits  []map[string]any
	limitOK int
}

func (f *fakeReportRepo) ListForReport(_ context.Context, _ uuid.UUID, _, _ time.Time, limit int) ([]ReportRow, error) {
	f.calls++
	f.limitOK = limit
	if len(f.rows) > limit {
		return f.rows[:limit], nil
	}
	return f.rows, nil
}

func (f *fakeReportRepo) RecordReportExport(_ context.Context, _ uuid.UUID, detail map[string]any) error {
	f.audits = append(f.audits, detail)
	return nil
}

func reportRows(n int) []ReportRow {
	rows := make([]ReportRow, n)
	for i := range rows {
		rows[i] = ReportRow{
			VisitDate: time.Date(2026, 12, 1+i%20, 0, 0, 0, 0, time.UTC), QueueCode: fmt.Sprintf("A-%03d", i%999+1),
			PatientID: testPatient, DoctorID: testDoctor, ClinicID: testClinic, Status: StatusCompleted,
		}
	}
	return rows
}

// pdfText membuka semua stream terkompresi di PDF dan menggabungkan isinya, agar teks yang
// tergambar bisa diperiksa.
func pdfText(t *testing.T, pdf []byte) string {
	t.Helper()
	var out strings.Builder
	streams := regexp.MustCompile(`(?s)stream\r?\n(.*?)\r?\nendstream`).FindAllSubmatch(pdf, -1)
	for _, s := range streams {
		r, err := zlib.NewReader(bytes.NewReader(s[1]))
		if err != nil {
			out.Write(s[1]) // stream tidak terkompresi
			continue
		}
		data, _ := io.ReadAll(r)
		out.Write(data)
	}
	return out.String()
}

func reportRequest(svc *Service, role, query string) *httptest.ResponseRecorder {
	gin.SetMode(gin.TestMode)
	r := gin.New()
	r.Use(func(c *gin.Context) {
		c.Set(middleware.ContextTenantID, testTenant.String())
		c.Set(middleware.ContextRole, role)
	})
	NewHandler(svc).RegisterRoutes(r.Group("/api/v1"))
	w := httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/api/v1/reports/visits/pdf"+query, nil))
	return w
}

func TestVisitReportPDF(t *testing.T) {
	repo := &fakeReportRepo{rows: append(reportRows(3), ReportRow{
		// Pasien yang tidak dikenal master tetap tampil, dengan tanda "-".
		VisitDate: time.Date(2026, 12, 2, 0, 0, 0, 0, time.UTC), PatientID: uuid.New(), DoctorID: testDoctor, ClinicID: testClinic, Status: StatusRegistered,
	})}
	svc := NewService(repo, fakeMaster{})
	svc.now = func() time.Time { return time.Date(2026, 12, 20, 3, 30, 0, 0, time.UTC) }

	w := reportRequest(svc, middleware.RoleAdmin, "?start_date=2026-12-01&end_date=2026-12-20")
	if w.Code != http.StatusOK {
		t.Fatalf("status = %d, body = %s", w.Code, w.Body.String())
	}
	if ct := w.Header().Get("Content-Type"); ct != "application/pdf" {
		t.Errorf("Content-Type = %q", ct)
	}
	if cd := w.Header().Get("Content-Disposition"); cd != `attachment; filename="laporan-kunjungan_2026-12-01_2026-12-20.pdf"` {
		t.Errorf("Content-Disposition = %q", cd)
	}
	if w.Header().Get("Cache-Control") != "no-store" {
		t.Error("laporan berisi data pasien, tidak boleh di-cache")
	}
	body := w.Body.Bytes()
	if !bytes.HasPrefix(body, []byte("%PDF-")) || !bytes.Contains(body[len(body)-10:], []byte("%%EOF")) {
		t.Fatal("bukan file PDF yang utuh")
	}

	// Di dalam PDF, tanda kurung pada teks ditulis dengan garis miring terbalik: \( dan \).
	text := pdfText(t, body)
	for _, want := range []string{
		"LAPORAN KUNJUNGAN PASIEN", "Puskesmas Uji Coba", `1 Desember 2026 s.d. 20 Desember 2026 \(20 hari\)`,
		"Dicetak: 20 Desember 2026 10:30 WIB", "Budi Santoso", "3171********0001", "Poli Umum", "dr. Rina",
		"Selesai", "Terdaftar", "Rekap per Poli", "RAHASIA",
	} {
		if !strings.Contains(text, want) {
			t.Errorf("PDF tidak memuat %q", want)
		}
	}
	if len(repo.audits) != 1 || repo.audits[0]["rows"] != 4 || repo.audits[0]["start_date"] != "2026-12-01" {
		t.Errorf("audit = %v", repo.audits)
	}
	if repo.limitOK != MaxReportRows+1 {
		t.Errorf("limit query = %d, mau %d", repo.limitOK, MaxReportRows+1)
	}
}

func TestVisitReportPDFRejected(t *testing.T) {
	cases := []struct {
		name, role, query string
		want              int
	}{
		{"petugas", middleware.RolePetugas, "?start_date=2026-12-01&end_date=2026-12-20", 403},
		{"dokter", middleware.RoleDokter, "?start_date=2026-12-01&end_date=2026-12-20", 403},
		{"tanpa tanggal", middleware.RoleAdmin, "", 400},
		{"tanpa end_date", middleware.RoleAdmin, "?start_date=2026-12-01", 400},
		{"terbalik", middleware.RoleAdmin, "?start_date=2026-12-20&end_date=2026-12-01", 400},
		{"32 hari", middleware.RoleAdmin, "?start_date=2026-12-01&end_date=2027-01-01", 400},
		{"format salah", middleware.RoleAdmin, "?start_date=01-12-2026&end_date=20-12-2026", 400},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			repo := &fakeReportRepo{rows: reportRows(1)}
			w := reportRequest(NewService(repo, fakeMaster{}), tc.role, tc.query)
			if w.Code != tc.want {
				t.Fatalf("status = %d, mau %d, body = %s", w.Code, tc.want, w.Body.String())
			}
			// Request yang ditolak tidak boleh sampai ke database.
			if repo.calls != 0 || len(repo.audits) != 0 {
				t.Fatalf("repo dipanggil %d kali, audit %d", repo.calls, len(repo.audits))
			}
		})
	}
}

func TestVisitReportTooManyRows(t *testing.T) {
	repo := &fakeReportRepo{rows: reportRows(MaxReportRows + 1)}
	w := reportRequest(NewService(repo, fakeMaster{}), middleware.RoleAdmin, "?start_date=2026-12-01&end_date=2026-12-31")
	if w.Code != http.StatusUnprocessableEntity || !strings.Contains(w.Body.String(), "persempit rentang tanggal") {
		t.Fatalf("status = %d, body = %s", w.Code, w.Body.String())
	}
	if len(repo.audits) != 0 {
		t.Fatal("laporan yang gagal tidak boleh tercatat sebagai ekspor")
	}
}

func TestVisitReportMasterDown(t *testing.T) {
	_, _, err := NewService(&fakeReportRepo{rows: reportRows(1)}, fakeMaster{}).
		VisitReportPDF(context.Background(), masterDownID.String(), "2026-12-01", "2026-12-02")
	if !errors.Is(err, contract.ErrUnavailable) {
		t.Fatalf("err = %v", err)
	}
}

func TestVisitReportEmptyAndLarge(t *testing.T) {
	svc := NewService(&fakeReportRepo{}, fakeMaster{})
	pdf, _, err := svc.VisitReportPDF(context.Background(), testTenant.String(), "2026-12-01", "2026-12-01")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(pdfText(t, pdf), "Tidak ada kunjungan pada periode ini.") {
		t.Error("PDF kosong harus memberi keterangan")
	}

	// Batas maksimal harus tetap bisa dibuat dengan cepat, dan header tabel muncul di setiap halaman.
	report := &VisitReport{PuskesmasName: "Puskesmas Uji Coba", Start: time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC),
		End: time.Date(2026, 12, 31, 0, 0, 0, 0, time.UTC), GeneratedAt: time.Now()}
	for i := 0; i < MaxReportRows; i++ {
		report.Lines = append(report.Lines, ReportLine{VisitDate: report.Start, QueueCode: "A-001",
			PatientName: strings.Repeat("Nama Sangat Panjang ", 5), NIKMasked: validator.MaskNIK("3171011505900001"),
			ClinicName: "Poli Umum", DoctorName: "dr. Rina", Status: StatusCompleted})
	}
	begin := time.Now()
	pdf, err = RenderVisitReportPDF(report)
	if err != nil {
		t.Fatal(err)
	}
	text := pdfText(t, pdf)
	pages := strings.Count(text, "Halaman ")
	if headers := strings.Count(text, "(Nama Pasien)"); pages < 100 || headers != pages {
		t.Errorf("halaman = %d, header tabel = %d", pages, headers)
	}
	if strings.Contains(text, strings.Repeat("Nama Sangat Panjang ", 5)) {
		t.Error("nama yang terlalu panjang harus dipotong agar tidak menimpa kolom lain")
	}
	t.Logf("%d baris: %d halaman, %d KB, %v", MaxReportRows, pages, len(pdf)/1024, time.Since(begin).Round(time.Millisecond))
}
