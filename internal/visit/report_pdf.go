package visit

import (
	"bytes"
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/go-pdf/fpdf"
)

// reportColumn adalah satu kolom tabel detail; lebar dalam milimeter (total 277 = A4 landscape).
type reportColumn struct {
	title string
	width float64
	align string
	value func(i int, l ReportLine) string
}

var reportColumns = []reportColumn{
	{"No", 10, "R", func(i int, _ ReportLine) string { return fmt.Sprint(i + 1) }},
	{"Tanggal", 22, "C", func(_ int, l ReportLine) string { return l.VisitDate.Format("02/01/2006") }},
	{"Antrean", 18, "C", func(_ int, l ReportLine) string { return l.QueueCode }},
	{"Nama Pasien", 62, "L", func(_ int, l ReportLine) string { return l.PatientName }},
	{"NIK", 36, "C", func(_ int, l ReportLine) string { return l.NIKMasked }},
	{"Poli", 42, "L", func(_ int, l ReportLine) string { return l.ClinicName }},
	{"Dokter", 59, "L", func(_ int, l ReportLine) string { return l.DoctorName }},
	{"Status", 28, "C", func(_ int, l ReportLine) string { return statusLabel(l.Status) }},
}

// reportStatuses menentukan urutan dan label status di ringkasan.
var reportStatuses = []struct{ code, label string }{
	{StatusRegistered, "Terdaftar"},
	{StatusTTVDone, "TTV selesai"},
	{StatusExamined, "Diperiksa"},
	{StatusCompleted, "Selesai"},
}

var monthNames = [...]string{"Januari", "Februari", "Maret", "April", "Mei", "Juni", "Juli",
	"Agustus", "September", "Oktober", "November", "Desember"}

const (
	reportRowHeight = 6.5
	reportMargin    = 10.0
)

func statusLabel(code string) string {
	for _, s := range reportStatuses {
		if s.code == code {
			return s.label
		}
	}
	return code
}

func indonesianDate(t time.Time) string {
	return fmt.Sprintf("%d %s %d", t.Day(), monthNames[t.Month()-1], t.Year())
}

// RenderVisitReportPDF membuat PDF A4 landscape: judul, ringkasan per status dan per poli, lalu
// tabel detail kunjungan. Fungsi ini murni (tanpa database), sehingga mudah diuji.
func RenderVisitReportPDF(r *VisitReport) ([]byte, error) {
	pdf := fpdf.New("L", "mm", "A4", "")
	pdf.SetMargins(reportMargin, reportMargin, reportMargin)
	pdf.SetAutoPageBreak(true, 15)
	pdf.AliasNbPages("{nb}")
	pdf.SetTitle("Laporan Kunjungan Pasien - "+r.PuskesmasName, true)
	pdf.SetCreator("puskesmas-api visit-svc", false)
	pdf.SetCreationDate(r.GeneratedAt)
	// Font bawaan PDF memakai cp1252; huruf di luar itu diganti agar teks tidak rusak.
	tr := pdf.UnicodeTranslatorFromDescriptor("")

	tableStarted := false
	pdf.SetHeaderFunc(func() {
		if pdf.PageNo() == 1 {
			return
		}
		pdf.SetFont("Helvetica", "", 8)
		pdf.SetTextColor(100, 100, 100)
		pdf.CellFormat(0, 5, tr(fmt.Sprintf("Laporan Kunjungan Pasien - %s - %s s.d. %s",
			r.PuskesmasName, indonesianDate(r.Start), indonesianDate(r.End))), "", 1, "L", false, 0, "")
		pdf.Ln(1)
		if tableStarted {
			drawTableHeader(pdf, tr)
		}
	})
	pdf.SetFooterFunc(func() {
		pdf.SetY(-12)
		pdf.SetFont("Helvetica", "I", 7.5)
		pdf.SetTextColor(120, 120, 120)
		pdf.CellFormat(200, 5, tr("RAHASIA: berisi data pribadi pasien, NIK disamarkan. Jangan disebarluaskan."), "", 0, "L", false, 0, "")
		pdf.CellFormat(0, 5, fmt.Sprintf("Halaman %d dari {nb}", pdf.PageNo()), "", 0, "R", false, 0, "")
	})

	pdf.AddPage()
	drawTitle(pdf, tr, r)
	drawSummary(pdf, tr, r)

	pdf.Ln(4)
	pdf.SetFont("Helvetica", "B", 10)
	pdf.SetTextColor(0, 0, 0)
	pdf.CellFormat(0, 7, "Detail Kunjungan", "", 1, "L", false, 0, "")
	if len(r.Lines) == 0 {
		pdf.SetFont("Helvetica", "I", 9)
		pdf.CellFormat(0, 8, "Tidak ada kunjungan pada periode ini.", "1", 1, "C", false, 0, "")
	} else {
		drawTableHeader(pdf, tr)
		tableStarted = true
		_, pageHeight := pdf.GetPageSize()
		pdf.SetFont("Helvetica", "", 8.5)
		for i, line := range r.Lines {
			// Pindah halaman sebelum baris terpotong; header tabel digambar ulang oleh SetHeaderFunc.
			if pdf.GetY()+reportRowHeight > pageHeight-15 {
				pdf.AddPage()
				pdf.SetFont("Helvetica", "", 8.5)
			}
			fill := i%2 == 1
			pdf.SetFillColor(244, 247, 250)
			pdf.SetTextColor(0, 0, 0)
			for _, col := range reportColumns {
				text := fit(pdf, tr(col.value(i, line)), col.width-2)
				pdf.CellFormat(col.width, reportRowHeight, text, "1", 0, col.align, fill, 0, "")
			}
			pdf.Ln(-1)
		}
	}

	var buf bytes.Buffer
	if err := pdf.Output(&buf); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

func drawTitle(pdf *fpdf.Fpdf, tr func(string) string, r *VisitReport) {
	pdf.SetTextColor(0, 0, 0)
	pdf.SetFont("Helvetica", "B", 15)
	pdf.CellFormat(0, 8, "LAPORAN KUNJUNGAN PASIEN", "", 1, "L", false, 0, "")
	pdf.SetFont("Helvetica", "B", 11)
	pdf.CellFormat(0, 6, tr(r.PuskesmasName), "", 1, "L", false, 0, "")
	pdf.SetFont("Helvetica", "", 9)
	days := int(r.End.Sub(r.Start).Hours()/24) + 1
	pdf.CellFormat(0, 5, tr(fmt.Sprintf("Periode: %s s.d. %s (%d hari)", indonesianDate(r.Start), indonesianDate(r.End), days)), "", 1, "L", false, 0, "")
	pdf.CellFormat(0, 5, tr(fmt.Sprintf("Dicetak: %s %s WIB", indonesianDate(r.GeneratedAt), r.GeneratedAt.Format("15:04"))), "", 1, "L", false, 0, "")
	pdf.SetDrawColor(30, 90, 140)
	pdf.SetLineWidth(0.6)
	pdf.Line(reportMargin, pdf.GetY()+2, 297-reportMargin, pdf.GetY()+2)
	pdf.SetLineWidth(0.2)
	pdf.SetDrawColor(160, 160, 160)
	pdf.Ln(5)
}

// drawSummary menggambar kotak total per status dan tabel jumlah kunjungan per poli.
func drawSummary(pdf *fpdf.Fpdf, tr func(string) string, r *VisitReport) {
	counts := map[string]int{}
	perClinic := map[string]int{}
	for _, l := range r.Lines {
		counts[l.Status]++
		perClinic[l.ClinicName]++
	}

	boxes := []struct {
		label string
		value int
	}{{"Total kunjungan", len(r.Lines)}}
	for _, s := range reportStatuses {
		boxes = append(boxes, struct {
			label string
			value int
		}{s.label, counts[s.code]})
	}
	width := (297 - 2*reportMargin) / float64(len(boxes))
	y := pdf.GetY()
	for i, b := range boxes {
		x := reportMargin + float64(i)*width
		if i == 0 {
			pdf.SetFillColor(30, 90, 140)
			pdf.SetTextColor(255, 255, 255)
		} else {
			pdf.SetFillColor(234, 241, 248)
			pdf.SetTextColor(0, 0, 0)
		}
		pdf.Rect(x, y, width-2, 16, "F")
		pdf.SetXY(x, y+1.5)
		pdf.SetFont("Helvetica", "", 8)
		pdf.CellFormat(width-2, 5, b.label, "", 0, "C", false, 0, "")
		pdf.SetXY(x, y+6.5)
		pdf.SetFont("Helvetica", "B", 14)
		pdf.CellFormat(width-2, 8, fmt.Sprint(b.value), "", 0, "C", false, 0, "")
	}
	pdf.SetXY(reportMargin, y+20)
	pdf.SetTextColor(0, 0, 0)

	if len(perClinic) == 0 {
		return
	}
	type clinicCount struct {
		name  string
		count int
	}
	list := make([]clinicCount, 0, len(perClinic))
	for name, n := range perClinic {
		list = append(list, clinicCount{name, n})
	}
	sort.Slice(list, func(i, j int) bool {
		if list[i].count != list[j].count {
			return list[i].count > list[j].count
		}
		return list[i].name < list[j].name
	})
	pdf.SetFont("Helvetica", "B", 10)
	pdf.CellFormat(0, 7, "Rekap per Poli", "", 1, "L", false, 0, "")
	pdf.SetFont("Helvetica", "B", 8.5)
	pdf.SetFillColor(30, 90, 140)
	pdf.SetTextColor(255, 255, 255)
	pdf.CellFormat(80, reportRowHeight, "Poli", "1", 0, "L", true, 0, "")
	pdf.CellFormat(30, reportRowHeight, "Jumlah", "1", 1, "C", true, 0, "")
	pdf.SetFont("Helvetica", "", 8.5)
	pdf.SetTextColor(0, 0, 0)
	for _, c := range list {
		pdf.CellFormat(80, reportRowHeight, fit(pdf, tr(c.name), 78), "1", 0, "L", false, 0, "")
		pdf.CellFormat(30, reportRowHeight, fmt.Sprint(c.count), "1", 1, "C", false, 0, "")
	}
}

func drawTableHeader(pdf *fpdf.Fpdf, tr func(string) string) {
	pdf.SetFont("Helvetica", "B", 8.5)
	pdf.SetFillColor(30, 90, 140)
	pdf.SetTextColor(255, 255, 255)
	for _, col := range reportColumns {
		pdf.CellFormat(col.width, reportRowHeight, tr(col.title), "1", 0, "C", true, 0, "")
	}
	pdf.Ln(-1)
	pdf.SetFont("Helvetica", "", 8.5)
	pdf.SetTextColor(0, 0, 0)
}

// fit memotong teks yang lebih lebar dari kolom dan menambahkan "..." agar tidak menimpa kolom lain.
// Teks sudah diterjemahkan ke cp1252 (satu byte per huruf), jadi dipotong per byte.
func fit(pdf *fpdf.Fpdf, text string, width float64) string {
	if pdf.GetStringWidth(text) <= width {
		return text
	}
	for len(text) > 0 && pdf.GetStringWidth(text+"...") > width {
		text = text[:len(text)-1]
	}
	return strings.TrimSpace(text) + "..."
}
