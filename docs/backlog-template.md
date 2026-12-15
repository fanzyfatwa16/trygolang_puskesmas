# Product Backlog puskesmas-api

> Draf. Prioritas dan Story Point (SP) perlu disepakati bersama tim dan Product Owner.

## Product Backlog

| ID | Fitur | Modul | SP | Sprint | Status |
|---|---|---|---|---|---|
| PB-01 | Fondasi proyek, health check, dan standar response | pkg | 3 | 0 | Selesai |
| PB-02 | Registrasi, pencarian, dan perubahan data pasien | master | 8 | 1 | Selesai |
| PB-03 | Master poli dan dokter | master | 5 | 1 | Selesai |
| PB-04 | Pendaftaran kunjungan dan nomor antrean | visit | 8 | 2 | Belum |
| PB-05 | Pemeriksaan awal (TTV) | visit | 5 | 2 | Belum |
| PB-06 | Pemeriksaan dokter dan resep obat | medical | 8 | 2 | Belum |
| PB-07 | Login JWT dan hak akses per role | auth | 8 | 3 | Sebagian: login selesai, hak akses belum |
| PB-08 | Riwayat, dashboard, audit trail, dan simulasi FHIR | visit, medical | 8 | 4 | Belum |

## Sprint 0 Backlog (Hari ke-1)

- [x] Struktur proyek `cmd`, `internal`, dan `pkg`
- [x] Health check, recovery, correlation ID, dan request logger
- [x] Validasi NIK, BPJS, gender, dan pagination beserta unit test
- [x] Endpoint `POST /api/v1/patients/validate-bpjs`
- [x] Git dengan branch `main` dan `develop`
- [ ] Latihan Delve: temukan dua bug di `patient/debug_sim.go`

## Sprint 1 Backlog (Hari ke-2)

- [x] Migrasi 5 tabel multi-tenant dan ERD
- [x] Handler, service, dan repository GORM
- [x] Endpoint pasien, poli, dan dokter
- [x] Test negative case dan isolasi tenant
- [ ] `go test -race ./...` lulus (membutuhkan gcc di Windows)

## User Story

### US-01: Cari pasien berdasarkan NIK (PB-02)

Sebagai **petugas pendaftaran**, saya ingin **mencari pasien berdasarkan NIK lewat JSON body**, sehingga **identitas cepat diverifikasi dan NIK tidak bocor di URL**.

- Positif: NIK 16 digit yang terdaftar menghasilkan `200` dengan `nik_masked`.
- Negatif: NIK kurang dari 16 digit atau mengandung huruf menghasilkan `400`.
- Negatif: NIK yang tidak terdaftar di puskesmas tersebut menghasilkan `404`.

### US-02: Registrasi pasien (PB-02)

Sebagai **petugas pendaftaran**, saya ingin **mendaftarkan pasien baru**, sehingga **data pasien tunggal dan akurat**.

- Positif: data valid menghasilkan `201` dengan ID berupa UUID dari server.
- Negatif: NIK atau nomor BPJS yang sudah terdaftar di puskesmas yang sama menghasilkan `409`.
- Negatif: field `id` atau `deleted_at` kiriman client diabaikan.

### US-03: Kelola dokter per poli (PB-03)

Sebagai **admin puskesmas**, saya ingin **menambahkan dokter ke poli**, sehingga **pasien bisa memilih dokter yang tepat**.

- Positif: poli yang ada dan SIP yang unik menghasilkan `201`.
- Negatif: `clinic_id` yang tidak ada menghasilkan `404`.
- Negatif: SIP yang sudah terdaftar menghasilkan `409`.
- Negatif: `page=0` atau `limit=500` pada daftar dokter menghasilkan `400`.

## Definition of Done

- Kode lulus `go build ./...`, `go vet ./...`, dan `go test -race ./...`.
- Negative case diuji dan tidak ada data sensitif di URL maupun log.
- Commit mengikuti Conventional Commits (`feat:`, `fix:`, `docs:`, `chore:`).
