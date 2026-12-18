package app

import (
	"bytes"
	"errors"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestUserAccounts(t *testing.T) {
	s := startServices(t)
	admin, loket, gambir := s.login("admin_menteng"), s.login("loket_menteng"), s.login("admin_gambir")
	users := s.master.URL + "/api/v1/users"
	body := func(username, email, password, role string) string {
		return `{"username":"` + username + `","email":"` + email + `","password":"` + password + `","role":"` + role + `"}`
	}
	// Password sama dengan akun contoh, supaya helper s.login bisa dipakai untuk akun baru ini.
	good := body("bidan_menteng", "bidan@puskesmas.local", "Puskesmas123!", "PERAWAT")

	u := s.want("buat akun", 201, http.MethodPost, users, good, admin)
	if u["tenant_id"] != tenantMenteng || u["role"] != "PERAWAT" || u["photo_url"] != nil {
		t.Fatalf("akun = %v", u)
	}
	for name, tc := range map[string]struct {
		body    string
		want    int
		headers map[string]string
	}{
		"username ganda":       {good, 409, admin},
		"email ganda":          {body("bidan_lain", "bidan@puskesmas.local", "Puskesmas123!", "PERAWAT"), 409, admin},
		"role tidak dikenal":   {body("satpam", "satpam@puskesmas.local", "Puskesmas123!", "SATPAM"), 400, admin},
		"password pendek":      {body("bidan_dua", "bidan2@puskesmas.local", "pendek", "PERAWAT"), 400, admin},
		"username pakai spasi": {body("Bidan Dua", "bidan2@puskesmas.local", "Puskesmas123!", "PERAWAT"), 400, admin},
		"email tidak valid":    {body("bidan_dua", "bukan-email", "Puskesmas123!", "PERAWAT"), 400, admin},
		"bukan ADMIN":          {body("bidan_dua", "bidan2@puskesmas.local", "Puskesmas123!", "PERAWAT"), 403, loket},
		"tanpa login":          {body("bidan_dua", "bidan2@puskesmas.local", "Puskesmas123!", "PERAWAT"), 401, nil},
	} {
		t.Run(name, func(t *testing.T) {
			if status, _ := s.call(http.MethodPost, users, tc.body, tc.headers); status != tc.want {
				t.Errorf("status = %d, want %d", status, tc.want)
			}
		})
	}

	// Akun baru langsung bisa login dan melihat profilnya sendiri.
	me := s.want("profil", 200, http.MethodGet, users+"/me", "", s.login("bidan_menteng"))
	if me["username"] != "bidan_menteng" {
		t.Fatalf("profil = %v", me)
	}
	_, menteng := s.call(http.MethodGet, users+"?limit=100", "", admin)
	_, other := s.call(http.MethodGet, users+"?limit=100", "", gambir)
	if !strings.Contains(string(menteng), "bidan_menteng") || strings.Contains(string(other), "bidan_menteng") {
		t.Fatal("akun baru harus terlihat di Menteng dan tidak di Gambir")
	}
	for _, leaked := range []string{"password", "Puskesmas123!", "$2a$"} {
		if strings.Contains(string(menteng), leaked) {
			t.Errorf("daftar akun memuat %q", leaked)
		}
	}

	var detail string
	s.db.Raw("SELECT detail::text FROM audit_logs WHERE action = 'CREATE_USER'").Scan(&detail)
	if !strings.Contains(detail, "bidan_menteng") || strings.Contains(detail, "Puskesmas123") {
		t.Fatalf("audit CREATE_USER = %q", detail)
	}
}

func TestUserPhoto(t *testing.T) {
	s := startServices(t)
	admin, loket, perawat := s.login("admin_menteng"), s.login("loket_menteng"), s.login("perawat_menteng")
	users := s.master.URL + "/api/v1/users/"
	id := func(h map[string]string) string {
		return s.want("profil", 200, http.MethodGet, users+"me", "", h)["id"].(string)
	}
	perawatID, loketID := id(perawat), id(loket)
	upload := func(name string, want int, owner string, h map[string]string, filename string, data []byte) map[string]any {
		t.Helper()
		body, contentType := photoForm(filename, data)
		headers := map[string]string{"Content-Type": contentType}
		for k, v := range h {
			headers[k] = v
		}
		return s.want(name, want, http.MethodPut, users+owner+"/photo", body, headers)
	}

	s.want("belum ada foto", 404, http.MethodGet, users+perawatID+"/photo", "", loket)
	p := upload("foto sendiri", 200, perawatID, perawat, "saya.png", testImage(t, "png", 40, 30, nil))
	if p["photo_url"] != "/api/v1/users/"+perawatID+"/photo" {
		t.Fatalf("photo_url = %v", p["photo_url"])
	}
	if got, ct := s.fetch(users+perawatID+"/photo", loket); ct != "image/png" || !isImage(got, 40, 30) {
		t.Fatalf("foto yang dibaca petugas lain: content-type = %s", ct)
	}
	s.want("puskesmas lain", 404, http.MethodGet, users+perawatID+"/photo", "", s.login("admin_gambir"))
	upload("foto orang lain", 403, loketID, perawat, "saya.png", testImage(t, "png", 10, 10, nil))

	// ADMIN mengganti dengan JPG yang membawa metadata GPS: metadata harus terbuang dan file lama terhapus.
	gps := []byte("Exif\x00\x00lokasi-rumah-rahasia")
	upload("ADMIN ganti foto", 200, perawatID, admin, "baru.jpg", testImage(t, "jpeg", 20, 20, gps))
	got, ct := s.fetch(users+perawatID+"/photo", perawat)
	if ct != "image/jpeg" || !isImage(got, 20, 20) || bytes.Contains(got, []byte("lokasi-rumah-rahasia")) {
		t.Fatalf("foto baru: content-type = %s, metadata ikut = %v", ct, bytes.Contains(got, []byte("lokasi-rumah-rahasia")))
	}
	if keys := s.store.Keys(); len(keys) != 1 || !strings.HasPrefix(keys[0], "tenants/"+tenantMenteng+"/users/"+perawatID+"/") || !strings.HasSuffix(keys[0], ".jpg") {
		t.Fatalf("file di penyimpanan = %v", keys)
	}

	tooBig := append(testImage(t, "png", 1, 1, nil), make([]byte, 2<<20)...)
	for name, tc := range map[string]struct {
		filename string
		data     []byte
		want     int
	}{
		"teks berekstensi jpg": {"foto.jpg", []byte("ini bukan gambar, hanya teks biasa"), 400},
		"gambar terlalu lebar": {"lebar.png", testImage(t, "png", 3000, 2, nil), 400},
		"file lebih dari 2 MB": {"besar.png", tooBig, 413},
	} {
		t.Run(name, func(t *testing.T) { upload(name, tc.want, perawatID, perawat, tc.filename, tc.data) })
	}
	s.want("tanpa file", 400, http.MethodPut, users+perawatID+"/photo", `{"photo":"abc"}`, perawat)

	// MinIO mati: upload ditolak 503 dan foto lama di database tidak berubah.
	s.store.Err = errors.New("minio mati")
	upload("penyimpanan mati", 503, perawatID, perawat, "saya.png", testImage(t, "png", 5, 5, nil))
	s.want("baca saat mati", 503, http.MethodGet, users+perawatID+"/photo", "", perawat)
	s.store.Err = nil
	if _, ct := s.fetch(users+perawatID+"/photo", perawat); ct != "image/jpeg" {
		t.Fatalf("foto lama harus tetap, content-type = %s", ct)
	}

	var count int64
	s.db.Table("audit_logs").Where("action = 'UPLOAD_USER_PHOTO'").Count(&count)
	if count != 2 {
		t.Fatalf("audit UPLOAD_USER_PHOTO = %d, want 2", count)
	}

	// MinIO belum dikonfigurasi sama sekali.
	cfg := s.cfg
	cfg.Storage = nil
	router, err := MasterRouter(cfg)
	if err != nil {
		t.Fatal(err)
	}
	body, contentType := photoForm("saya.png", testImage(t, "png", 5, 5, nil))
	req := httptest.NewRequest(http.MethodPut, "/api/v1/users/"+perawatID+"/photo", strings.NewReader(body))
	req.Header.Set("Content-Type", contentType)
	req.Header.Set("Authorization", perawat["Authorization"])
	w := httptest.NewRecorder()
	router.ServeHTTP(w, req)
	if w.Code != http.StatusServiceUnavailable {
		t.Fatalf("tanpa MinIO: status = %d, want 503", w.Code)
	}
}

// fetch mengambil file mentah beserta Content-Type-nya.
func (s *services) fetch(url string, headers map[string]string) ([]byte, string) {
	s.t.Helper()
	req, _ := http.NewRequest(http.MethodGet, url, nil)
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		s.t.Fatal(err)
	}
	defer resp.Body.Close()
	data, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != http.StatusOK || resp.Header.Get("X-Content-Type-Options") != "nosniff" {
		s.t.Fatalf("GET %s: status = %d", url, resp.StatusCode)
	}
	return data, resp.Header.Get("Content-Type")
}

func photoForm(filename string, data []byte) (body, contentType string) {
	var buf bytes.Buffer
	w := multipart.NewWriter(&buf)
	part, _ := w.CreateFormFile("photo", filename)
	_, _ = part.Write(data)
	_ = w.Close()
	return buf.String(), w.FormDataContentType()
}

// testImage membuat gambar polos; exif disisipkan sebagai segmen APP1 pada JPG.
func testImage(t *testing.T, format string, width, height int, exif []byte) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, width, height))
	for x := range width {
		for y := range height {
			img.Set(x, y, color.RGBA{R: 200, G: 80, B: 40, A: 255})
		}
	}
	var buf bytes.Buffer
	var err error
	if format == "png" {
		err = png.Encode(&buf, img)
	} else {
		err = jpeg.Encode(&buf, img, nil)
	}
	if err != nil {
		t.Fatal(err)
	}
	out := buf.Bytes()
	if exif != nil {
		size := len(exif) + 2
		segment := append([]byte{0xFF, 0xE1, byte(size >> 8), byte(size)}, exif...)
		out = append(append(append([]byte{}, out[:2]...), segment...), out[2:]...)
	}
	return out
}

func isImage(data []byte, width, height int) bool {
	cfg, _, err := image.DecodeConfig(bytes.NewReader(data))
	return err == nil && cfg.Width == width && cfg.Height == height
}
