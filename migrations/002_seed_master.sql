-- Seed data dummy multi-tenant untuk pengujian modul master (Hari ke-2 puskesmas-api)
-- Aman dijalankan berulang kali (idempotent) pada PostgreSQL 16.

BEGIN;

-- 1. Pastikan seed tenants tersedia
INSERT INTO tenants (id, code, name, is_active)
VALUES
    ('11111111-1111-1111-1111-111111111111', 'puskesmas-01', 'Puskesmas Kecamatan Menteng', TRUE),
    ('22222222-2222-2222-2222-222222222222', 'puskesmas-02', 'Puskesmas Kecamatan Gambir', TRUE)
ON CONFLICT (code) DO NOTHING;

-- 2. Seed Users (role sesuai CHECK constraint: ADMIN, PETUGAS, PERAWAT, DOKTER)
-- KHUSUS DEVELOPMENT: password semua user contoh adalah Puskesmas123! (bcrypt). Jangan dimuat ke production.
INSERT INTO users (id, tenant_id, username, email, password_hash, role, is_active)
VALUES
    ('a1000001-0000-4000-8000-000000000001', '11111111-1111-1111-1111-111111111111', 'admin_menteng', 'admin.menteng@puskesmas.local', '$2a$10$dI0qbogMN37LMR/itQGvTuIop7V0fm5qc5cBhcq4qREdIVOah70ri', 'ADMIN', TRUE),
    ('a1000001-0000-4000-8000-000000000002', '11111111-1111-1111-1111-111111111111', 'loket_menteng', 'loket.menteng@puskesmas.local', '$2a$10$qYUiKymEYG0BhNe8pvl7e.aBfphCy49tIccqMjoYx5sp1G0bwuxOW', 'PETUGAS', TRUE),
    ('a1000001-0000-4000-8000-000000000003', '11111111-1111-1111-1111-111111111111', 'perawat_menteng', 'perawat.menteng@puskesmas.local', '$2a$10$raeZrYmQH3JtVnsspSR8Nuromhc6VVSJFSHos/lsrCRIQwap5SnIC', 'PERAWAT', TRUE),
    ('a2000001-0000-4000-8000-000000000001', '22222222-2222-2222-2222-222222222222', 'admin_gambir', 'admin.gambir@puskesmas.local', '$2a$10$VZenDzBrSzkGHgPy3QPo7OOFballi.qwpa47fM/ZXCmHvw/ABbH16', 'ADMIN', TRUE)
ON CONFLICT (username) DO UPDATE
    SET password_hash = EXCLUDED.password_hash, updated_at = NOW()
    -- Hanya mengganti hash placeholder dari versi seed lama, bukan password yang sudah diubah.
    WHERE users.password_hash LIKE '$2a$10$placeholder%';


-- 3. Seed Clinics (Poli) per Tenant
INSERT INTO clinics (id, tenant_id, code, name, description, is_active)
VALUES
    ('c1000001-0000-4000-8000-000000000001', '11111111-1111-1111-1111-111111111111', 'POLI-UMUM', 'Poli Umum', 'Pelayanan pemeriksaan kesehatan umum rawat jalan', TRUE),
    ('c1000001-0000-4000-8000-000000000002', '11111111-1111-1111-1111-111111111111', 'POLI-GIGI', 'Poli Gigi & Mulut', 'Pelayanan pemeriksaan dan tindakan kesehatan gigi', TRUE),
    ('c1000001-0000-4000-8000-000000000003', '11111111-1111-1111-1111-111111111111', 'POLI-KIA', 'Poli KIA & KB', 'Pelayanan kesehatan ibu, anak, dan keluarga berencana', TRUE),
    ('c2000001-0000-4000-8000-000000000001', '22222222-2222-2222-2222-222222222222', 'POLI-UMUM', 'Poli Umum Gambir', 'Pelayanan pemeriksaan kesehatan umum rawat jalan', TRUE),
    ('c2000001-0000-4000-8000-000000000002', '22222222-2222-2222-2222-222222222222', 'POLI-ANAK', 'Poli Kesehatan Anak', 'Pelayanan pemeriksaan tumbuh kembang dan imunisasi anak', TRUE)
ON CONFLICT (tenant_id, code) DO NOTHING;

-- 4. Seed Doctors per Tenant (mengambil clinic_id berdasarkan kode poli agar aman jika poli sudah ada sebelumnya)
INSERT INTO doctors (id, tenant_id, clinic_id, sip_number, full_name, specialization, is_active)
SELECT
    'd1000001-0000-4000-8000-000000000001',
    c.tenant_id,
    c.id,
    'SIP-MTG-001/2026',
    'dr. Hendra Pratama',
    'Dokter Umum',
    TRUE
FROM clinics c
WHERE c.tenant_id = '11111111-1111-1111-1111-111111111111' AND c.code = 'POLI-UMUM'
ON CONFLICT (tenant_id, sip_number) DO NOTHING;

INSERT INTO doctors (id, tenant_id, clinic_id, sip_number, full_name, specialization, is_active)
SELECT
    'd1000001-0000-4000-8000-000000000002',
    c.tenant_id,
    c.id,
    'SIP-MTG-002/2026',
    'drg. Ratna Sari',
    'Dokter Gigi',
    TRUE
FROM clinics c
WHERE c.tenant_id = '11111111-1111-1111-1111-111111111111' AND c.code = 'POLI-GIGI'
ON CONFLICT (tenant_id, sip_number) DO NOTHING;

INSERT INTO doctors (id, tenant_id, clinic_id, sip_number, full_name, specialization, is_active)
SELECT
    'd1000001-0000-4000-8000-000000000003',
    c.tenant_id,
    c.id,
    'SIP-MTG-003/2026',
    'dr. Maya Putri, Sp.OG',
    'Obstetri & Ginekologi',
    TRUE
FROM clinics c
WHERE c.tenant_id = '11111111-1111-1111-1111-111111111111' AND c.code = 'POLI-KIA'
ON CONFLICT (tenant_id, sip_number) DO NOTHING;

INSERT INTO doctors (id, tenant_id, clinic_id, sip_number, full_name, specialization, is_active)
SELECT
    'd2000001-0000-4000-8000-000000000001',
    c.tenant_id,
    c.id,
    'SIP-GMB-001/2026',
    'dr. Dimas Kusuma',
    'Dokter Umum',
    TRUE
FROM clinics c
WHERE c.tenant_id = '22222222-2222-2222-2222-222222222222' AND c.code = 'POLI-UMUM'
ON CONFLICT (tenant_id, sip_number) DO NOTHING;

INSERT INTO doctors (id, tenant_id, clinic_id, sip_number, full_name, specialization, is_active)
SELECT
    'd2000001-0000-4000-8000-000000000002',
    c.tenant_id,
    c.id,
    'SIP-GMB-002/2026',
    'dr. Nadia Larasati, Sp.A',
    'Spesialis Anak',
    TRUE
FROM clinics c
WHERE c.tenant_id = '22222222-2222-2222-2222-222222222222' AND c.code = 'POLI-ANAK'
ON CONFLICT (tenant_id, sip_number) DO NOTHING;

-- 5. Seed Patients per Tenant (NIK 16 digit, No BPJS 13 digit, Gender L/P)
INSERT INTO patients (id, tenant_id, nik, no_bpjs, gender, full_name, birth_date, phone, address)
VALUES
    ('e1000001-0000-4000-8000-000000000001', '11111111-1111-1111-1111-111111111111', '3171011505900001', '0001234567801', 'L', 'Ahmad Fauzi', '1990-05-15', '081210001001', 'Jl. Cikini Raya No. 12, Menteng'),
    ('e1000001-0000-4000-8000-000000000002', '11111111-1111-1111-1111-111111111111', '3171015208920002', '0001234567802', 'P', 'Siti Nurhaliza', '1992-08-12', '081210001002', 'Jl. Gondangdia Lama No. 8, Menteng'),
    ('e1000001-0000-4000-8000-000000000003', '11111111-1111-1111-1111-111111111111', '3171010403600003', '0001234567803', 'L', 'Slamet Riyadi', '1960-03-04', '081210001003', 'Jl. Pegangsaan Timur No. 25, Menteng'),
    ('e1000001-0000-4000-8000-000000000004', '11111111-1111-1111-1111-111111111111', '3171016511980004', '0001234567804', 'P', 'Dewi Anggraini', '1998-11-25', '081210001004', 'Jl. Surabaya No. 4, Menteng'),
    ('e1000001-0000-4000-8000-000000000005', '11111111-1111-1111-1111-111111111111', '3171012107850005', '0001234567805', 'L', 'Rizky Ramadhan', '1985-07-21', '081210001005', 'Jl. Teuku Umar No. 19, Menteng'),
    ('e2000001-0000-4000-8000-000000000001', '22222222-2222-2222-2222-222222222222', '3171021204910001', '0002234567801', 'L', 'Bagus Setiawan', '1991-04-12', '081220002001', 'Jl. Medan Merdeka Barat No. 7, Gambir'),
    ('e2000001-0000-4000-8000-000000000002', '22222222-2222-2222-2222-222222222222', '3171024809950002', '0002234567802', 'P', 'Putri Maharani', '1995-09-08', '081220002002', 'Jl. Abdul Muis No. 30, Gambir')
ON CONFLICT DO NOTHING;

COMMIT;
