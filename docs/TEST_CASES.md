# Test Case API Puskesmas

Kerjakan **berurutan dari atas ke bawah**, karena data dari satu bagian dipakai di bagian berikutnya. Centang dengan mengubah `[ ]` menjadi `[x]`.

- ✅ = positive case: input benar, harus berhasil.
- ❌ = negative case: input salah, harus **ditolak**. Kalau ditolak dengan kode yang tertulis, berarti tesnya **lulus**.

---

## 0. Persiapan

### 0.1 Nyalakan 3 service

Hentikan service lama dengan `Ctrl + C`, lalu jalankan masing-masing di terminal sendiri, dari folder proyek:

```powershell
go run ./cmd/master-svc    # terminal 1
go run ./cmd/visit-svc     # terminal 2
go run ./cmd/medical-svc   # terminal 3
```

| Service | Port | Isinya |
|---|---|---|
| master | 8081 | login, pasien, poli, dokter, audit |
| visit | 8082 | pendaftaran, TTV |
| medical | 8083 | diagnosis, resep |

### 0.2 Login dan simpan token otomatis

Buat request di Postman:

- `POST http://localhost:8081/api/v1/auth/login`
- Body → raw → JSON:

```json
{
  "username": "loket_menteng",
  "password": "Puskesmas123!"
}
```

- Tab **Scripts → Post-response**:

```javascript
if (pm.response.code === 200) {
  const username = JSON.parse(pm.request.body.raw).username;
  pm.globals.set("token_" + username, pm.response.json().data.access_token);
}
```

Klik Send **6 kali**, setiap kali ganti `username`:

| Username | Role | Nama variabel token |
|---|---|---|
| `admin_menteng` | ADMIN | `{{token_admin_menteng}}` |
| `loket_menteng` | PETUGAS | `{{token_loket_menteng}}` |
| `perawat_menteng` | PERAWAT | `{{token_perawat_menteng}}` |
| `dokter_menteng` | DOKTER | `{{token_dokter_menteng}}` |
| `apoteker_menteng` | APOTEKER | `{{token_apoteker_menteng}}` |
| `admin_gambir` | ADMIN Gambir | `{{token_admin_gambir}}` |

### 0.3 Cara memakai token

Di request lain: tab **Authorization → Bearer Token**, isi dengan variabelnya, misalnya `{{token_loket_menteng}}`. Kolom **Login sebagai** di tabel menunjukkan token yang harus dipakai.

Token berlaku 2 jam. Kalau tiba-tiba semua hasilnya 401, login ulang.

---

## 1. Login

Request: `POST http://localhost:8081/api/v1/auth/login` (tanpa token).

| | ID | Jenis | Yang dilakukan | Harus keluar |
|---|---|---|---|---|
| [ ] | L-01 | ✅ | `admin_menteng` + password benar | **200** `login berhasil`, ada `access_token` |
| [ ] | L-02 | ❌ | Ganti password jadi `salah` | **401** `username atau password salah` |
| [ ] | L-03 | ❌ | Ganti username jadi `tidak_ada` | **401** `username atau password salah` |
| [ ] | L-04 | ❌ | Kosongkan password (`""`) | **400** `username dan password wajib diisi` |
| [ ] | L-05 | ❌ | Login akun nonaktif (langkah di bawah) | **401** `username atau password salah` |
| [ ] | L-06 | ❌ | `GET http://localhost:8081/api/v1/patients`, Authorization: No Auth | **401** `autentikasi diperlukan` |
| [ ] | L-07 | ❌ | Sama seperti L-06, tapi Bearer Token diisi `abc` | **401** `autentikasi diperlukan` |

L-02, L-03, dan L-05 pesannya sengaja sama, supaya orang iseng tidak bisa menebak username mana yang ada.

**Langkah L-05**, lewat Query Tool di pgAdmin:

```sql
UPDATE users SET is_active = false WHERE username = 'apoteker_gambir';
```

Login sebagai `apoteker_gambir`, pastikan 401, lalu **aktifkan lagi**:

```sql
UPDATE users SET is_active = true WHERE username = 'apoteker_gambir';
```

---

## 2. Pasien

Login sebagai: **loket_menteng** untuk semua kasus.

Request dasar: `POST http://localhost:8081/api/v1/patients`

```json
{
  "nik": "3171012501950077",
  "full_name": "Pasien Uji",
  "birth_date": "1995-01-25",
  "gender": "L",
  "no_bpjs": "0001234567877"
}
```

Pasang script Post-response ini supaya `patient_id` tersimpan:

```javascript
if (pm.response.code === 201) pm.globals.set("patient_id", pm.response.json().data.id);
```

| | ID | Jenis | Yang dilakukan | Harus keluar |
|---|---|---|---|---|
| [ ] | P-01 | ✅ | Kirim body dasar | **201** `registrasi pasien berhasil`, NIK tampil `3171********0077` |
| [ ] | P-02 | ❌ | `nik` jadi 15 digit: `317101250195007` | **400** `NIK harus terdiri dari tepat 16 digit angka` |
| [ ] | P-03 | ❌ | `nik` berisi huruf: `317101250195007A` | **400** pesan sama dengan P-02 |
| [ ] | P-04 | ❌ | `nik` tetap, `no_bpjs` jadi `0001234567878` | **409** `pasien dengan NIK tersebut sudah terdaftar` |
| [ ] | P-05 | ❌ | `nik` `3171012501950078`, `no_bpjs` `0001234567878`, `birth_date` `2099-01-01` | **400** `tanggal lahir harus berformat YYYY-MM-DD dan valid` |
| [ ] | P-06 | ❌ | Sama seperti P-05, tapi `birth_date` `1995-01-25` dan `gender` `X` | **400** `gender harus salah satu dari: L, P` |

Cari, ubah, dan lihat pasien:

| | ID | Jenis | Request | Body | Harus keluar |
|---|---|---|---|---|---|
| [ ] | P-07 | ✅ | `POST http://localhost:8081/api/v1/patients/search` | `{"nik": "3171012501950077"}` | **200** `data pasien ditemukan` |
| [ ] | P-08 | ✅ | `POST http://localhost:8081/api/v1/patients/search-bpjs` | `{"no_bpjs": "0001234567877"}` | **200** `data pasien ditemukan` |
| [ ] | P-09 | ❌ | `POST http://localhost:8081/api/v1/patients/search` | `{"nik": "9999999999999999"}` | **404** `pasien tidak ditemukan` |
| [ ] | P-10 | ✅ | `PUT http://localhost:8081/api/v1/patients/{{patient_id}}` | Body di bawah | **200** `data pasien berhasil diperbarui` |
| [ ] | P-11 | ❌ | `GET http://localhost:8081/api/v1/patients/123` | – | **400** `format UUID tidak valid` |

Body P-10:

```json
{
  "full_name": "Pasien Uji",
  "birth_date": "1995-01-25",
  "gender": "L",
  "phone": "081200001111"
}
```

---

## 3. Pendaftaran kunjungan

Login sebagai: **loket_menteng**, kecuali R-07.

Request dasar: `POST http://localhost:8082/api/v1/visits`

```json
{
  "patient_id": "{{patient_id}}",
  "clinic_id": "44c13339-718a-4dc8-9da6-2d2e41959610",
  "doctor_id": "d1000001-0000-4000-8000-000000000001"
}
```

Script Post-response. `visit_id` hanya disimpan sekali, supaya tidak tertimpa kunjungan lain:

```javascript
if (pm.response.code === 201 && !pm.globals.get("visit_id")) {
  pm.globals.set("visit_id", pm.response.json().data.id);
}
```

ID dokter dan poli Menteng yang dipakai:

| Dokter | `doctor_id` | `clinic_id` |
|---|---|---|
| dr. Hendra Pratama | `d1000001-0000-4000-8000-000000000001` | `44c13339-718a-4dc8-9da6-2d2e41959610` |
| drg. Ratna Sari (Poli Gigi) | `d1000001-0000-4000-8000-000000000002` | `c1000001-0000-4000-8000-000000000002` |

| | ID | Jenis | Yang dilakukan | Harus keluar |
|---|---|---|---|---|
| [ ] | R-01 | ✅ | Kirim body dasar | **201** `pendaftaran kunjungan berhasil`, status `REGISTERED` |
| [ ] | R-02 | ❌ | Kirim body yang sama sekali lagi | **409** `pasien sudah terdaftar di poli ini hari ini` |
| [ ] | R-03 | ❌ | `patient_id` jadi `00000000-0000-4000-8000-000000000001` | **404** `pasien tidak ditemukan` |
| [ ] | R-04 | ❌ | `clinic_id` jadi Poli Gigi, dokter tetap dr. Hendra | **400** `dokter tidak terdaftar pada poli yang dipilih` |
| [ ] | R-05 | ❌ | Daftar dengan BPJS nonaktif (langkah di bawah) | **400** `status BPJS pasien tidak aktif` |
| [ ] | R-06 | ✅ | `GET http://localhost:8082/api/v1/visits` | **200** `daftar kunjungan berhasil diambil` |
| [ ] | R-07 | ❌ | Login sebagai **perawat_menteng**, kirim body dasar | **403** `role anda tidak memiliki izin untuk aksi ini` |

**Langkah R-05:**

1. Ulangi P-10 dengan tambahan `"bpjs_active": false` → 200.
2. Daftarkan pasien ke drg. Ratna di Poli Gigi → harus **400**.
3. Ulangi P-10 dengan `"bpjs_active": true` → 200. **Jangan lupa**, kalau terlewat S-03 akan gagal.

---

## 4. TTV (tanda-tanda vital)

Request dasar: `POST http://localhost:8082/api/v1/visits/{{visit_id}}/vital-signs`

```json
{
  "chief_complaint": "Batuk dan demam",
  "systolic_bp": 120,
  "diastolic_bp": 80,
  "temperature_c": 38.2,
  "weight_kg": 65,
  "height_cm": 170
}
```

| | ID | Jenis | Login sebagai | Yang dilakukan | Harus keluar |
|---|---|---|---|---|---|
| [ ] | T-01 | ❌ | dokter_menteng | Kirim **diagnosis** dulu (request D-05) sebelum TTV diisi | **409** `pemeriksaan TTV belum dilakukan` |
| [ ] | T-02 | ❌ | loket_menteng | Kirim body dasar | **403** `role anda tidak memiliki izin untuk aksi ini` |
| [ ] | T-03 | ❌ | perawat_menteng | `temperature_c` jadi `65` | **400** `temperature_c harus 30 sampai 45 derajat Celsius` |
| [ ] | T-04 | ✅ | perawat_menteng | Kirim body dasar | **201** `TTV berhasil dicatat`, status `TTV_DONE` |
| [ ] | T-05 | ❌ | perawat_menteng | Kirim body dasar sekali lagi | **409** `TTV hanya bisa diisi satu kali` |

---

## 5. Diagnosis

Request dasar (dipakai juga di T-01): `POST http://localhost:8083/api/v1/visits/{{visit_id}}/diagnoses`

```json
{
  "doctor_id": "d1000001-0000-4000-8000-000000000001",
  "anamnesis": "Batuk dan demam 2 hari",
  "icd10_code": "J00",
  "diagnosis_notes": "Batuk pilek biasa"
}
```

| | ID | Jenis | Login sebagai | Yang dilakukan | Harus keluar |
|---|---|---|---|---|---|
| [ ] | D-01 | ❌ | dokter_menteng | Kirim **resep** dulu (request O-04) sebelum ada diagnosis | **409** `diagnosis belum diisi` |
| [ ] | D-02 | ❌ | perawat_menteng | Kirim body dasar | **403** `role anda tidak memiliki izin untuk aksi ini` |
| [ ] | D-03 | ❌ | dokter_menteng | `doctor_id` jadi drg. Ratna (`...000000000002`) | **403** `dokter bukan pemeriksa kunjungan ini` |
| [ ] | D-04 | ❌ | dokter_menteng | `icd10_code` jadi `flu` | **400** `format icd10_code tidak valid, contoh: J00 atau A09.9` |
| [ ] | D-05 | ✅ | dokter_menteng | Kirim body dasar | **201** `diagnosis berhasil dicatat`, status `EXAMINED` |
| [ ] | D-06 | ❌ | dokter_menteng | Kirim body dasar sekali lagi | **409** `diagnosis untuk kunjungan ini sudah diisi` |

---

## 6. Resep

Request dasar (dipakai juga di D-01): `POST http://localhost:8083/api/v1/visits/{{visit_id}}/prescriptions`

```json
{
  "doctor_id": "d1000001-0000-4000-8000-000000000001",
  "items": [
    {
      "medicine_name": "Paracetamol",
      "dosage": "500 mg",
      "frequency": "3x sehari",
      "quantity": 10
    }
  ]
}
```

| | ID | Jenis | Login sebagai | Yang dilakukan | Harus keluar |
|---|---|---|---|---|---|
| [ ] | O-01 | ❌ | apoteker_menteng | Ganti method jadi **GET** di URL yang sama, resep belum ada | **404** `resep tidak ditemukan` |
| [ ] | O-02 | ❌ | dokter_menteng | `items` jadi `[]` | **400** `resep wajib memiliki minimal 1 obat dengan quantity 1 sampai 10000` |
| [ ] | O-03 | ❌ | dokter_menteng | `quantity` jadi `0` | **400** pesan sama dengan O-02 |
| [ ] | O-04 | ✅ | dokter_menteng | Kirim body dasar | **201** `resep berhasil diterbitkan`, status kunjungan `COMPLETED` |
| [ ] | O-05 | ❌ | dokter_menteng | Kirim body dasar sekali lagi | **409** `resep untuk kunjungan ini sudah diterbitkan` |
| [ ] | O-06 | ✅ | apoteker_menteng | **GET** di URL yang sama | **200** `data resep ditemukan` |
| [ ] | O-07 | ✅ | loket_menteng | `GET http://localhost:8082/api/v1/visits/{{visit_id}}` | **200** status `COMPLETED` |

---

## 7. Hak akses dan audit

| | ID | Jenis | Login sebagai | Yang dilakukan | Harus keluar |
|---|---|---|---|---|---|
| [ ] | A-01 | ✅ | admin_menteng | `GET http://localhost:8081/api/v1/audit-logs` | **200**, aksi dari bagian 1–6 tercatat |
| [ ] | A-02 | ❌ | loket_menteng | Sama seperti A-01 | **403** `role anda tidak memiliki izin untuk aksi ini` |
| [ ] | A-03 | ❌ | apoteker_menteng | `GET http://localhost:8081/api/v1/patients` | **403** pesan sama |
| [ ] | A-04 | ❌ | loket_menteng | `POST http://localhost:8081/api/v1/clinics`, body `{"code": "POLI-UJI", "name": "Poli Uji"}` | **403** pesan sama |
| [ ] | A-05 | ❌ | admin_menteng | `GET http://localhost:8081/api/v1/clinics` + header `X-Tenant-ID: 22222222-2222-2222-2222-222222222222` | **403** `akses lintas Puskesmas ditolak` |
| [ ] | A-06 | ❌ | admin_gambir | `GET http://localhost:8082/api/v1/visits/{{visit_id}}` | **404** `kunjungan tidak ditemukan` |
| [ ] | A-07 | ❌ | – (pgAdmin) | `DELETE FROM audit_logs;` | Error `audit_logs tidak boleh diubah atau dihapus` |

A-06 sengaja 404, bukan 403: Gambir bahkan tidak diberi tahu bahwa kunjungan itu ada di Menteng.

---

## 8. gRPC

Di Postman: **New → gRPC**, URL `localhost:9082`, method `visit.v1.VisitService/GetVisitState`. Kalau daftar method kosong, import `proto/visit/v1/visit.proto`.

Message:

```json
{ "visit_id": "{{visit_id}}" }
```

Tab **Metadata**:

| Key | Value |
|---|---|
| `x-internal-service-key` | nilai `INTERNAL_SERVICE_KEY` di file `.env` |
| `x-tenant-id` | `11111111-1111-1111-1111-111111111111` |
| `x-user-role` | `DOKTER` |

| | ID | Jenis | Yang dilakukan | Harus keluar |
|---|---|---|---|---|
| [ ] | G-01 | ✅ | Metadata lengkap | **OK**, status `COMPLETED` |
| [ ] | G-02 | ❌ | Hapus centang `x-internal-service-key` | **UNAUTHENTICATED** `akses internal ditolak` |
| [ ] | G-03 | ❌ | `x-user-role` jadi `PERAWAT` | **PERMISSION_DENIED** `role tidak memiliki izin untuk aksi ini` |
| [ ] | G-04 | ❌ | `x-tenant-id` jadi `22222222-2222-2222-2222-222222222222` | **NOT_FOUND** `kunjungan tidak ditemukan` |

Jangan ikutkan nilai kuncinya saat screenshot.

---

## 9. Satu service mati

Pakai request pendaftaran di bagian 3, login sebagai **loket_menteng**, dengan drg. Ratna dan Poli Gigi:

```json
{
  "patient_id": "{{patient_id}}",
  "clinic_id": "c1000001-0000-4000-8000-000000000002",
  "doctor_id": "d1000001-0000-4000-8000-000000000002"
}
```

| | ID | Jenis | Yang dilakukan | Harus keluar |
|---|---|---|---|---|
| [ ] | S-01 | ❌ | Matikan **master-svc** (`Ctrl + C` di terminal 1), kirim body di atas | **503** `layanan pendukung sedang tidak tersedia, coba lagi` |
| [ ] | S-02 | ✅ | `GET http://localhost:8082/api/v1/health` | **200** `service healthy`: visit-svc tidak ikut mati |
| [ ] | S-03 | ✅ | Nyalakan lagi master-svc, tunggu beberapa detik, kirim ulang body S-01 | **201** `pendaftaran kunjungan berhasil` |

---

## 10. Banyak request bersamaan (concurrency)

Postman mengirim satu per satu, jadi bagian ini lewat terminal. PostgreSQL harus menyala. Tes memakai schema sementara yang dihapus lagi, jadi data kamu tidak tersentuh.

```powershell
go test -count=1 -v -run Concurrent ./internal/visit
```

| | ID | Yang diuji | Harus keluar |
|---|---|---|---|
| [ ] | C-01 | Banyak pendaftaran bersamaan, nomor antrean tidak kembar | `PASS: TestConcurrentQueueGeneration` |
| [ ] | C-02 | Pendaftaran yang sama dikirim bersamaan | `PASS: TestConcurrentDoubleSubmit` |
| [ ] | C-03 | TTV yang sama dikirim bersamaan | `PASS: TestConcurrentVitalSign` |

Kalau muncul `SKIP`, biasanya PostgreSQL belum menyala.

---

## 11. Akun dan foto (MinIO)

**Persiapan:** jalankan MinIO di terminal ke-4, lalu restart master-svc supaya tersambung ke MinIO:

```powershell
powershell -ExecutionPolicy Bypass -File scripts\start-minio.ps1
```

Isi lemari MinIO bisa dilihat di http://localhost:9001. Login dengan `MINIO_ACCESS_KEY` dan `MINIO_SECRET_KEY` dari `.env`.

### 11.1 Akun

Request dasar: `POST http://localhost:8081/api/v1/users`

```json
{
  "username": "bidan_menteng",
  "email": "bidan.menteng@puskesmas.local",
  "password": "Bidan12345!",
  "role": "PERAWAT"
}
```

| | ID | Jenis | Login sebagai | Yang dilakukan | Harus keluar |
|---|---|---|---|---|---|
| [ ] | U-01 | ✅ | admin_menteng | Kirim body dasar | **201** `akun berhasil dibuat`, tanpa password di respons |
| [ ] | U-02 | ❌ | admin_menteng | Kirim body dasar sekali lagi | **409** `username atau email sudah dipakai` |
| [ ] | U-03 | ❌ | admin_menteng | `username` jadi `satpam_menteng`, `email` baru, `role` jadi `SATPAM` | **400** `role harus salah satu dari: ...` |
| [ ] | U-04 | ❌ | admin_menteng | `username` dan `email` baru, `password` jadi `pendek` | **400** `password minimal 8 karakter` |
| [ ] | U-05 | ❌ | loket_menteng | `username` dan `email` baru | **403** `role anda tidak memiliki izin untuk aksi ini` |
| [ ] | U-06 | ✅ | admin_menteng | `GET http://localhost:8081/api/v1/users` | **200** daftar akun Menteng saja |
| [ ] | U-07 | ✅ | – | Login sebagai `bidan_menteng` / `Bidan12345!` (simpan token-nya) | **200** `login berhasil` |
| [ ] | U-08 | ✅ | bidan_menteng | `GET http://localhost:8081/api/v1/users/me`, simpan `id` sebagai `bidan_id` | **200** `profil berhasil diambil` |

### 11.2 Foto

Request dasar: `PUT http://localhost:8081/api/v1/users/{{bidan_id}}/photo`

Di Postman: tab **Body → form-data**, isi Key `photo`, ubah jenisnya dari Text ke **File**, lalu pilih file JPG atau PNG di Value.

| | ID | Jenis | Login sebagai | Yang dilakukan | Harus keluar |
|---|---|---|---|---|---|
| [ ] | F-01 | ❌ | loket_menteng | **GET** di URL yang sama, sebelum ada foto | **404** `pengguna belum mengunggah foto` |
| [ ] | F-02 | ✅ | bidan_menteng | Kirim foto PNG/JPG (di bawah 2 MB) | **200** `foto berhasil diunggah`, ada `photo_url` |
| [ ] | F-03 | ✅ | loket_menteng | **GET** di URL yang sama | **200**, foto tampil di tab Body Postman |
| [ ] | F-04 | ❌ | bidan_menteng | Ganti `{{bidan_id}}` di URL dengan `id` akun loket_menteng | **403** `hanya ADMIN atau pemilik akun yang boleh mengganti foto` |
| [ ] | F-05 | ✅ | admin_menteng | Sama seperti F-04: ADMIN boleh | **200** `foto berhasil diunggah` |
| [ ] | F-06 | ❌ | bidan_menteng | Kirim file teks yang di-rename jadi `palsu.jpg` | **400** `foto harus berupa gambar JPG atau PNG yang valid` |
| [ ] | F-07 | ❌ | bidan_menteng | Kirim file lebih dari 2 MB | **413** `ukuran foto maksimal 2 MB` |
| [ ] | F-08 | ❌ | bidan_menteng | Key form-data ditulis `foto`, bukan `photo` | **400** `kirim foto sebagai form-data dengan key "photo" bertipe File` |
| [ ] | F-09 | ❌ | admin_gambir | **GET** foto bidan Menteng | **404** `pengguna tidak ditemukan` |
| [ ] | F-10 | ❌ | bidan_menteng | Matikan MinIO (`Ctrl + C`), lalu kirim foto lagi | **503** `penyimpanan foto sedang tidak tersedia, coba lagi` |
| [ ] | A-08 | ✅ | admin_menteng | `GET http://localhost:8081/api/v1/audit-logs?action=UPLOAD_USER_PHOTO` | **200**, upload F-02 dan F-05 tercatat |

Cara membuat file palsu untuk F-06: buat file teks berisi apa saja di Notepad, simpan sebagai `palsu.jpg` dengan "Save as type: All Files".

Kalau F-01 sudah 404 dengan pesan `pengguna tidak ditemukan`, berarti `{{bidan_id}}` belum benar.

---

## 12. Swagger

Buka di browser: **http://localhost:8081/swagger** (port 8082 dan 8083 juga bisa).

| | ID | Jenis | Yang dilakukan | Harus keluar |
|---|---|---|---|---|
| [ ] | SW-01 | ✅ | Buka http://localhost:8081/swagger | Halaman Swagger dengan semua endpoint per kelompok |
| [ ] | SW-02 | ✅ | `POST /auth/login` → **Try it out** → **Execute** | **200**, salin `access_token` |
| [ ] | SW-03 | ✅ | Klik **Authorize**, tempel token, lalu jalankan `GET /visits` | **200**, request otomatis dikirim ke port 8082 |
| [ ] | SW-04 | ❌ | Klik **Logout** di Authorize, jalankan `GET /visits` lagi | **401** `autentikasi diperlukan` |
| [ ] | SW-05 | ✅ | Di Postman: **Import** → pilih file `docs/openapi.yaml` | Muncul collection berisi semua endpoint |

Token yang ditempel di Swagger hilang saat halaman di-refresh. Ini disengaja, supaya token nggak tersimpan di browser.

---

## 13. Notifikasi real-time (notification-svc)

**Persiapan:** jalankan notification-svc di terminal sendiri, lalu **restart visit-svc dan medical-svc** supaya mereka tahu alamat notification-svc:

```powershell
go run ./cmd/notification-svc   # port 8084 (HTTP) dan 9084 (gRPC)
```

**Cara berlangganan di Postman:** buat tab baru `GET http://localhost:8084/api/v1/notifications/stream`, Bearer Token sesuai kolom **Berlangganan sebagai**, lalu Send. Request-nya **tidak selesai-selesai**, itu memang benar: Postman menampilkan event satu per satu di bagian Response. Biarkan tab itu terbuka, lalu kirim request lain dari tab lain.

Alternatif di PowerShell (pakai `curl.exe`, bukan `curl`):

```powershell
curl.exe -N -H "Authorization: Bearer TOKEN_DI_SINI" http://localhost:8084/api/v1/notifications/stream
```

| | ID | Jenis | Berlangganan sebagai | Yang dilakukan | Harus keluar di stream |
|---|---|---|---|---|---|
| [ ] | N-01 | ✅ | perawat_menteng | Buka stream | Event `connected` `terhubung ke notifikasi Puskesmas` |
| [ ] | N-02 | ✅ | perawat_menteng | Dari tab lain, daftarkan kunjungan baru (bagian 3) | Event `VISIT_REGISTERED` dengan nomor antrean, mis. `A-001` |
| [ ] | N-03 | ✅ | perawat_menteng | Isi TTV kunjungan itu (bagian 4) | Event `TTV_DONE` |
| [ ] | N-04 | ✅ | perawat_menteng | Isi diagnosis (bagian 5) | Event `VISIT_EXAMINED` |
| [ ] | N-05 | ✅ | perawat_menteng | Terbitkan resep (bagian 6) | Event `MEDICAL_RECORD_FINALIZED` `Resep terbit, pasien dapat menuju apotek` |
| [ ] | N-06 | ✅ | perawat_menteng | Perhatikan isi semua event N-02 s.d. N-05 | Tidak ada nama, NIK, atau diagnosis pasien, hanya nomor antrean dan `visit_id` |
| [ ] | N-07 | ❌ | admin_gambir | Buka stream di tab lain, lalu ulangi N-02 dengan akun Menteng | Stream Gambir hanya berisi `connected`, notifikasi Menteng **tidak** masuk |
| [ ] | N-08 | ❌ | – | Buka stream tanpa token (Authorization: No Auth) | **401** `autentikasi diperlukan` |
| [ ] | N-09 | ❌ | perawat_menteng | Tambah header `X-Tenant-ID: 22222222-2222-2222-2222-222222222222` | **403** |
| [ ] | N-10 | ✅ | – | Matikan notification-svc (`Ctrl + C`), lalu daftarkan kunjungan baru | Pendaftaran tetap **201** dan cepat, hanya notifikasinya yang hilang |
| [ ] | N-11 | ✅ | – | `GET http://localhost:8084/api/v1/health` (nyalakan lagi dulu) | **200**, `database` berisi `NOT_USED` |

Kenapa N-10 penting: notifikasi itu pelengkap. Kalau notification-svc mati, pelayanan pasien tidak boleh ikut berhenti.

Di stream juga akan muncul baris `: ping` tiap 15 detik. Itu tanda koneksi masih hidup, bukan error.

---

## 14. FHIR dan SATUSEHAT (simulasi)

Data kunjungan disusun jadi format **HL7 FHIR** (bahasa standar rekam medis yang dipakai SATUSEHAT Kemenkes), lalu dikirim ke SATUSEHAT. Karena kita tidak punya akun SATUSEHAT asli, di laptop dipakai **simulator** di port 8085 yang meniru alamat dan jawaban SATUSEHAT.

**Persiapan:**

1. Pastikan `.env` sudah berisi `SATUSEHAT_BASE_URL`, `SATUSEHAT_CLIENT_ID`, dan `SATUSEHAT_CLIENT_SECRET` (contohnya ada di `.env.example`).
2. Jalankan simulator di terminal baru:

   ```powershell
   go run ./cmd/satusehat-sim   # port 8085
   ```

3. **Restart master-svc, visit-svc, dan medical-svc**, karena ketiganya punya kode baru.

Siapkan satu kunjungan yang sudah **COMPLETED**: daftar → TTV → diagnosis → resep (bagian 3 sampai 6), lalu simpan `visit_id`-nya.

| | ID | Jenis | Login sebagai | Request | Harus keluar |
|---|---|---|---|---|---|
| [ ] | FH-01 | ✅ | dokter_menteng | `GET http://localhost:8083/api/v1/visits/{{visit_id}}/fhir` | **200** `Bundle FHIR berhasil disusun` |
| [ ] | FH-02 | ✅ | dokter_menteng | Lihat isi FH-01, cari resource `Patient` | Ada 2 `identifier`: NIK (`https://fhir.kemkes.go.id/id/nik`) dan no BPJS (`http://fhir.kemkes.go.id/id/bpjs`) |
| [ ] | FH-03 | ✅ | dokter_menteng | Lihat isi FH-01 | Ada `Encounter` status `finished`, 5 `Observation` (TTV), `Condition` kode `J00`, dan `MedicationRequest` |
| [ ] | FH-04 | ✅ | admin_menteng | Sama seperti FH-01 | **200** |
| [ ] | FH-05 | ❌ | perawat_menteng | Sama seperti FH-01 | **403**: data lengkap berisi NIK dan diagnosis, hanya untuk ADMIN dan DOKTER |
| [ ] | FH-06 | ❌ | admin_gambir | Sama seperti FH-01 | **404** `kunjungan tidak ditemukan` |
| [ ] | SS-01 | ❌ | dokter_menteng | `POST http://localhost:8083/api/v1/visits/{id}/satusehat` dengan `{id}` kunjungan yang **belum** ada resepnya | **409** `hanya kunjungan berstatus COMPLETED ...` |
| [ ] | SS-02 | ✅ | dokter_menteng | `POST http://localhost:8083/api/v1/visits/{{visit_id}}/satusehat` (tanpa body) | **201** `kunjungan berhasil dikirim ke SATUSEHAT`, ada `patient_ihs` dan `encounter_id`. Simpan `encounter_id` |
| [ ] | SS-03 | ❌ | admin_menteng | Kirim SS-02 sekali lagi | **409** `kunjungan ini sudah dikirim ke SATUSEHAT (encounter_id ...)` |
| [ ] | SS-04 | ❌ | apoteker_menteng | Sama seperti SS-02 | **403** |
| [ ] | SS-05 | ✅ | admin_menteng | `GET http://localhost:8081/api/v1/audit-logs?action=SEND_SATUSEHAT` | **200**, pengiriman SS-02 tercatat |
| [ ] | SS-06 | ❌ | dokter_menteng | Buat pasien baru dengan NIK berawalan **99** (mis. `9971010101900001`), selesaikan kunjungannya, lalu kirim | **422** `pasien belum terdaftar di SATUSEHAT` |
| [ ] | SS-07 | ❌ | dokter_menteng | Matikan simulator (`Ctrl + C`), selesaikan kunjungan lain, lalu kirim | **503** `SATUSEHAT sedang tidak dapat dihubungi, coba lagi` |
| [ ] | SS-08 | ✅ | dokter_menteng | Nyalakan lagi simulator, kirim ulang kunjungan SS-07 | **201**: kiriman yang gagal boleh diulang |

### 14.1 Mengintip isi simulator (opsional)

Ini meniru cara aplikasi kita bicara dengan SATUSEHAT: minta token dulu, baru ambil data.

1. `POST http://localhost:8085/oauth2/v1/accesstoken?grant_type=client_credentials`, Body → **x-www-form-urlencoded**: `client_id` dan `client_secret` sesuai `.env`. Simpan `access_token`.
2. `GET http://localhost:8085/fhir-r4/v1/Encounter/{{encounter_id}}`, Bearer Token = token dari langkah 1. Hasilnya Encounter yang dikirim di SS-02, dengan `subject` berisi `Patient/P...` (nomor IHS).

Kalau `client_secret` salah di langkah 1, hasilnya **401**. Begitu juga di SATUSEHAT asli.

---

## 15. Import pasien dari CSV (bonus)

Banyak pasien bisa didaftarkan sekaligus dari satu file CSV, hanya oleh **ADMIN**. Baris yang salah tidak menggagalkan baris lain: hasilnya berupa ringkasan berapa yang masuk, berapa yang gagal, dan alasannya per baris.

**Persiapan:** restart master-svc (ada kode baru).

**Cara kirim file di Postman:**

1. `POST http://localhost:8081/api/v1/patients/import`, Bearer Token = token **admin_menteng**.
2. Tab **Body** → pilih **form-data**.
3. Isi kolom **Key** dengan `file`, lalu arahkan kursor ke kolom itu dan ubah jenisnya dari **Text** ke **File** (menu kecil di kanan kolom Key).
4. Di kolom **Value** klik **Select Files** → pilih `docs/contoh/import_pasien.csv` dari folder proyek.
5. **Send**.

File contoh berisi 9 pasien, 5 di antaranya sengaja salah:

| Baris | Isi | Hasil |
|---|---|---|
| 2, 3, 4, 10 | Data benar | Masuk |
| 5 | NIK cuma 5 digit | Gagal: NIK harus 16 digit |
| 6 | Tanggal lahir `1990-13-40` | Gagal: format tanggal |
| 7 | Jenis kelamin `X` | Gagal: harus L atau P |
| 8 | NIK sama dengan baris 2 | Gagal: `NIK sama dengan baris 2` |
| 9 | NIK pasien contoh yang sudah ada di database | Gagal: `NIK atau nomor BPJS sudah terdaftar di Puskesmas ini` |

| | ID | Jenis | Login sebagai | Yang dilakukan | Harus keluar |
|---|---|---|---|---|---|
| [ ] | IM-01 | ✅ | admin_menteng | Kirim `import_pasien.csv` | **200** `import pasien selesai, sebagian baris gagal`, `imported` 4, `failed` 5, `errors` urut per baris. NIK di `errors` disamarkan (`3171********0001`) |
| [ ] | IM-02 | ✅ | admin_menteng | `POST http://localhost:8081/api/v1/patients/search`, body `{"nik": "3171990000000009"}` | **200**, pasien Indah Santoso ada |
| [ ] | IM-03 | ❌ | admin_menteng | Kirim file yang sama sekali lagi | **200**, `imported` 0: semua baris sudah terdaftar, tidak ada data ganda |
| [ ] | IM-04 | ❌ | admin_gambir | Cari NIK `3171990000000009` seperti IM-02 | **404**: pasien hasil import hanya milik Puskesmas Menteng |
| [ ] | IM-05 | ✅ | admin_menteng | `GET http://localhost:8081/api/v1/audit-logs?action=IMPORT_PATIENTS` | **200**, tercatat jumlah total/berhasil/gagal (tanpa NIK) |
| [ ] | IM-06 | ❌ | loket_menteng | Kirim `import_pasien.csv` | **403** |
| [ ] | IM-07 | ❌ | admin_menteng | Kirim file `.txt` atau `.xlsx` | **400** `file harus berekstensi .csv ...` |
| [ ] | IM-08 | ❌ | admin_menteng | Kirim dengan Key `berkas` (bukan `file`) | **400** `kirim file sebagai form-data dengan key "file" ...` |
| [ ] | IM-09 | ❌ | admin_menteng | Buat CSV yang baris pertamanya `nama,umur` | **400** `baris pertama CSV harus berisi judul kolom ...` |
| [ ] | IM-10 | ❌ | admin_menteng | Buat CSV yang hanya berisi baris judul | **400** `file CSV tidak berisi data pasien` |
| [ ] | IM-11 | ❌ | admin_menteng | Kirim file lebih dari 20 MB | **413** `file terlalu besar` |

**Aturan file:** baris pertama wajib berisi judul kolom `nik,no_bpjs,full_name,birth_date,gender`, boleh ditambah `phone` dan `address`, urutannya bebas. Tanggal lahir berformat `YYYY-MM-DD`, jenis kelamin `L` atau `P`. Maksimal 20 MB dan 100.000 baris per file. Simpan dari Excel dengan **Save As → CSV UTF-8**.

### 15.1 Uji 100 ribu pasien (opsional)

Buat file berisi 100.000 pasien palsu (sekitar 7,6 MB):

```powershell
go run ./scripts/gencsv -n 100000 -o pasien_100rb.csv -prefix 317290
```

Kirim file itu seperti IM-01. Di laptop ini hasilnya **200** dengan `imported` 100000 dalam sekitar 6 detik; lihat `duration_ms` dan `workers` di respons. Kirim sekali lagi: `imported` 0, `failed` 100000, dan `errors_truncated` true, karena yang ditampilkan hanya 100 kesalahan pertama. Untuk mengulang, ganti `-prefix` dengan 6 angka lain. Hapus `pasien_100rb.csv` setelah selesai, jangan di-commit.

---

## 16. Laporan kunjungan PDF (bonus)

Rekap kunjungan satu Puskesmas dalam bentuk PDF, hanya untuk **ADMIN**. Isinya: jumlah per status, rekap per poli, dan tabel detail (tanggal, antrean, nama pasien, NIK tersamar, poli, dokter, status). Endpoint ada di **visit-svc (port 8082)**; nama pasien, dokter, dan poli diambil dari master-svc lewat gRPC.

**Persiapan:** restart master-svc dan visit-svc (keduanya punya kode baru). Pastikan sudah ada beberapa kunjungan (bagian 3).

**Cara unduh di Postman:**

1. `GET http://localhost:8082/api/v1/reports/visits/pdf?start_date=2026-12-01&end_date=2026-12-31`, Bearer Token = token **admin_menteng**.
2. Klik panah kecil di samping tombol **Send** → **Send and Download**, lalu simpan file `.pdf`-nya. (Dengan **Send** biasa, Postman langsung menampilkan pratinjau PDF di bagian Body.)

| | ID | Jenis | Login sebagai | Yang dilakukan | Harus keluar |
|---|---|---|---|---|---|
| [ ] | RP-01 | ✅ | admin_menteng | Request di atas | **200**, file PDF berjudul `LAPORAN KUNJUNGAN PASIEN`, nama Puskesmas Kecamatan Menteng, dan kunjungan bulan ini |
| [ ] | RP-02 | ✅ | admin_menteng | Buka PDF RP-01, lihat kolom NIK | NIK tersamar, misalnya `3171********0001`; tidak ada NIK 16 digit utuh |
| [ ] | RP-03 | ✅ | admin_menteng | Lihat tab **Headers** di respons RP-01 | `Content-Type: application/pdf`, `Content-Disposition: attachment; filename="laporan-kunjungan_2026-12-01_2026-12-31.pdf"`, `Cache-Control: no-store` |
| [ ] | RP-04 | ✅ | admin_menteng | `start_date` dan `end_date` = tanggal tanpa kunjungan, misalnya `2026-01-01` | **200**, PDF berisi `Tidak ada kunjungan pada periode ini.` |
| [ ] | RP-05 | ✅ | admin_gambir | Request RP-01 | **200**, hanya kunjungan Puskesmas Gambir, tidak ada pasien Menteng |
| [ ] | RP-06 | ✅ | admin_menteng | `GET http://localhost:8081/api/v1/audit-logs?action=EXPORT_VISIT_REPORT` | **200**, setiap unduhan tercatat dengan rentang tanggal dan jumlah baris (tanpa NIK) |
| [ ] | RP-07 | ❌ | loket_menteng / dokter_menteng | Request RP-01 | **403** |
| [ ] | RP-08 | ❌ | – (No Auth) | Request RP-01 | **401** |
| [ ] | RP-09 | ❌ | admin_menteng | `start_date=2026-12-01&end_date=2027-01-01` | **400** `... maksimal 31 hari, yang diminta 32 hari` |
| [ ] | RP-10 | ❌ | admin_menteng | `start_date=2026-12-20&end_date=2026-12-01` | **400** `... end_date tidak boleh sebelum start_date` |
| [ ] | RP-11 | ❌ | admin_menteng | Tanpa query sama sekali | **400** `... start_date dan end_date wajib diisi` |
| [ ] | RP-12 | ❌ | admin_menteng | `start_date=01-12-2026&end_date=31-12-2026` | **400** `... start_date harus berformat YYYY-MM-DD` |
| [ ] | RP-13 | ❌ | admin_menteng | Matikan master-svc (`Ctrl + C`), kirim RP-01 | **503** `layanan pendukung sedang tidak tersedia, coba lagi` |

Satu laporan dibatasi **10.000 kunjungan**. Kalau lebih, hasilnya **422** `laporan dibatasi 10000 kunjungan, persempit rentang tanggal`.

---

## Mau mengulang dari awal?

1. Ganti `nik` dan `no_bpjs` dengan angka baru (tetap 16 dan 13 digit), juga di P-04, P-07, dan P-08. Data lama sudah tersimpan.
2. Hapus variabel `visit_id` di Globals Postman, supaya script menyimpan kunjungan yang baru.
3. Untuk bagian 11, ganti `username` dan `email` di U-01 (misalnya `bidan2_menteng`), karena akun lama sudah ada.

## Kalau hasilnya beda

| Gejala | Biasanya karena |
|---|---|
| Semua 401 | Token habis (2 jam) atau variabel token belum tersimpan: login ulang |
| 403 padahal harusnya berhasil | Token role lain yang terpasang: cek kolom **Login sebagai** |
| P-01 jadi 409 | NIK atau BPJS itu sudah pernah dipakai: ganti angkanya |
| R-01 jadi 409 | Pasien ini sudah didaftarkan ke poli itu hari ini |
| `format UUID tidak valid` | `patient_id` atau `visit_id` belum tersimpan: cek Globals |
| `Could not send request` / `ECONNREFUSED` | Service di port itu belum menyala |
| 503 | Service lain yang dibutuhkan sedang mati |
| SS-02 jadi 503 `integrasi SATUSEHAT belum dikonfigurasi` | `SATUSEHAT_BASE_URL` di `.env` kosong, atau medical-svc belum di-restart |
