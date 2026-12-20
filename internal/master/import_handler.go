package master

import (
	"GoLang/pkg/middleware"
	"GoLang/pkg/response"
	"bufio"
	"errors"
	"io"
	"mime/multipart"
	"net/http"
	"path/filepath"
	"strings"

	"github.com/gin-gonic/gin"
)

var (
	errImportNoFile   = errors.New(`kirim file sebagai form-data dengan key "file" bertipe File`)
	errImportNotCSV   = errors.New("file harus berekstensi .csv dan berisi teks, bukan Excel (.xlsx) atau file lain")
	errImportTooLarge = errors.New("ukuran file maksimal 20 MB")
)

// ImportPatients menangani POST /api/v1/patients/import (form-data, key "file").
// File tidak disimpan ke disk maupun dimuat utuh ke memori: dibaca bertahap sambil diproses.
func (h *Handler) ImportPatients(c *gin.Context) {
	// Jika ukuran sudah diketahui dari header, file terlalu besar ditolak sebelum satu baris pun disimpan.
	if c.Request.ContentLength > MaxImportBytes+64<<10 {
		response.Error(c, http.StatusRequestEntityTooLarge, "file terlalu besar", errImportTooLarge.Error())
		return
	}
	// Sedikit kelonggaran di atas 20 MB untuk pembungkus multipart (boundary dan header).
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, MaxImportBytes+64<<10)
	mr, err := c.Request.MultipartReader()
	if err != nil {
		response.Error(c, http.StatusBadRequest, "validasi input gagal", errImportNoFile.Error())
		return
	}

	part, err := findFilePart(mr)
	if err != nil {
		importError(c, err)
		return
	}
	defer part.Close()
	if !strings.EqualFold(filepath.Ext(part.FileName()), ".csv") {
		response.Error(c, http.StatusBadRequest, "validasi input gagal", errImportNotCSV.Error())
		return
	}

	// Intip 512 byte pertama: file Excel atau gambar yang diganti namanya menjadi .csv ditolak.
	buf := bufio.NewReaderSize(io.LimitReader(part, MaxImportBytes+1), 64<<10)
	head, err := buf.Peek(512)
	if err != nil && !errors.Is(err, io.EOF) && !errors.Is(err, bufio.ErrBufferFull) {
		importError(c, err)
		return
	}
	if len(head) > 0 && !strings.HasPrefix(http.DetectContentType(head), "text/") {
		response.Error(c, http.StatusBadRequest, "validasi input gagal", errImportNotCSV.Error())
		return
	}

	summary, err := h.svc.ImportPatientsCSV(c.Request.Context(), middleware.GetTenantID(c), &sizeGuard{r: buf})
	if err != nil && summary.Imported > 0 {
		// Batas terlampaui di tengah jalan (ukuran tidak dikirim di header): sampaikan berapa yang sudah tersimpan.
		var maxBytes *http.MaxBytesError
		if errors.As(err, &maxBytes) || errors.Is(err, errImportTooLarge) {
			response.Error(c, http.StatusRequestEntityTooLarge, "file terlalu besar",
				gin.H{"message": errImportTooLarge.Error(), "imported_before_stop": summary.Imported})
			return
		}
	}
	if err != nil {
		importError(c, err)
		return
	}
	message := "import pasien selesai"
	if summary.Failed > 0 {
		message = "import pasien selesai, sebagian baris gagal"
	}
	response.OK(c, message, summary)
}

// findFilePart mencari bagian form-data bernama "file" dan melewati bagian lain.
func findFilePart(mr *multipart.Reader) (*multipart.Part, error) {
	for {
		part, err := mr.NextPart()
		if errors.Is(err, io.EOF) {
			return nil, errImportNoFile
		}
		if err != nil {
			return nil, err
		}
		if part.FormName() == "file" && part.FileName() != "" {
			return part, nil
		}
		part.Close()
	}
}

// sizeGuard menghentikan pembacaan begitu isi file melewati 20 MB.
type sizeGuard struct {
	r    io.Reader
	read int64
}

func (g *sizeGuard) Read(p []byte) (int, error) {
	n, err := g.r.Read(p)
	g.read += int64(n)
	if g.read > MaxImportBytes {
		return n, errImportTooLarge
	}
	return n, err
}

func importError(c *gin.Context, err error) {
	var maxBytes *http.MaxBytesError
	switch {
	case errors.As(err, &maxBytes), errors.Is(err, errImportTooLarge):
		response.Error(c, http.StatusRequestEntityTooLarge, "file terlalu besar", errImportTooLarge.Error())
	case errors.Is(err, errImportNoFile), errors.Is(err, ErrImportHeader), errors.Is(err, ErrImportEmpty):
		response.Error(c, http.StatusBadRequest, "validasi input gagal", err.Error())
	case errors.Is(err, ErrImportInProgress):
		response.Error(c, http.StatusConflict, "konflik data", err.Error())
	case errors.Is(err, ErrImportRead):
		response.Error(c, http.StatusBadRequest, "validasi input gagal", ErrImportRead.Error())
	default:
		handleServiceError(c, err)
	}
}
