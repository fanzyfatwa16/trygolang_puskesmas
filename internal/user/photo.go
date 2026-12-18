package user

import (
	"bytes"
	"image"
	"image/jpeg"
	"image/png"
	"net/http"
)

const (
	// MaxPhotoBytes adalah ukuran file foto terbesar yang diterima (OWASP API4:2023).
	MaxPhotoBytes = 2 << 20 // 2 MB
	// maxPhotoSide membatasi lebar dan tinggi foto agar file kecil berisi gambar raksasa tidak menghabiskan memori.
	maxPhotoSide = 2048
)

// processPhoto memeriksa isi file, bukan nama atau header yang dikirim client, lalu menyimpan ulang gambarnya.
// Penyimpanan ulang membuang metadata seperti lokasi GPS kamera dan isi tersembunyi selain gambar.
func processPhoto(data []byte) (out []byte, contentType, ext string, err error) {
	contentType = http.DetectContentType(data)
	if contentType != "image/jpeg" && contentType != "image/png" {
		return nil, "", "", ErrInvalidPhoto
	}
	cfg, _, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil {
		return nil, "", "", ErrInvalidPhoto
	}
	if cfg.Width > maxPhotoSide || cfg.Height > maxPhotoSide {
		return nil, "", "", ErrPhotoDimension
	}
	img, _, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		return nil, "", "", ErrInvalidPhoto
	}

	var buf bytes.Buffer
	if contentType == "image/png" {
		err, ext = png.Encode(&buf, img), "png"
	} else {
		err, ext = jpeg.Encode(&buf, img, &jpeg.Options{Quality: 90}), "jpg"
	}
	if err != nil {
		return nil, "", "", err
	}
	return buf.Bytes(), contentType, ext, nil
}
