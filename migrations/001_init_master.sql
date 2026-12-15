-- Migrasi awal modul master multi-tenant (Hari ke-2 puskesmas-api)
CREATE EXTENSION IF NOT EXISTS "pgcrypto";

-- 1. Tabel Master Puskesmas (Tenants)
CREATE TABLE IF NOT EXISTS tenants (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    code VARCHAR(50) NOT NULL UNIQUE,
    name VARCHAR(150) NOT NULL,
    is_active BOOLEAN NOT NULL DEFAULT TRUE,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

-- 2. Tabel Pengguna per Tenant
CREATE TABLE IF NOT EXISTS users (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id UUID NOT NULL REFERENCES tenants(id) ON DELETE RESTRICT,
    username VARCHAR(80) NOT NULL UNIQUE,
    email VARCHAR(150) NOT NULL UNIQUE,
    password_hash TEXT NOT NULL,
    role VARCHAR(30) NOT NULL CHECK (role IN ('ADMIN', 'PETUGAS', 'PERAWAT', 'DOKTER')),
    is_active BOOLEAN NOT NULL DEFAULT TRUE,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_users_tenant_id ON users(tenant_id);

-- 3. Tabel Master Pasien Multi-Tenant (termasuk no_bpjs, gender, dan soft delete)
CREATE TABLE IF NOT EXISTS patients (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id UUID NOT NULL REFERENCES tenants(id) ON DELETE RESTRICT,
    nik CHAR(16) NOT NULL CHECK (nik ~ '^[0-9]{16}$'),
    no_bpjs VARCHAR(13) NOT NULL CHECK (no_bpjs ~ '^[0-9]{13}$'),
    gender VARCHAR(1) NOT NULL CHECK (gender IN ('L', 'P')),
    full_name VARCHAR(150) NOT NULL,
    birth_date DATE NOT NULL,
    phone VARCHAR(20),
    address TEXT,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    deleted_at TIMESTAMPTZ,
    CONSTRAINT uq_patients_tenant_nik UNIQUE (tenant_id, nik),
    CONSTRAINT uq_patients_tenant_bpjs UNIQUE (tenant_id, no_bpjs)
);

CREATE INDEX IF NOT EXISTS idx_patients_tenant_id ON patients(tenant_id);
CREATE INDEX IF NOT EXISTS idx_patients_full_name ON patients(full_name);
CREATE INDEX IF NOT EXISTS idx_patients_deleted_at ON patients(deleted_at);

-- 4. Tabel Master Poli Multi-Tenant
CREATE TABLE IF NOT EXISTS clinics (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id UUID NOT NULL REFERENCES tenants(id) ON DELETE RESTRICT,
    code VARCHAR(20) NOT NULL,
    name VARCHAR(100) NOT NULL,
    description TEXT,
    is_active BOOLEAN NOT NULL DEFAULT TRUE,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT uq_clinics_tenant_code UNIQUE (tenant_id, code)
);

CREATE INDEX IF NOT EXISTS idx_clinics_tenant_id ON clinics(tenant_id);

-- 5. Tabel Master Dokter Multi-Tenant (relasi ke clinics dengan ON DELETE RESTRICT)
CREATE TABLE IF NOT EXISTS doctors (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id UUID NOT NULL REFERENCES tenants(id) ON DELETE RESTRICT,
    clinic_id UUID NOT NULL REFERENCES clinics(id) ON DELETE RESTRICT,
    sip_number VARCHAR(50) NOT NULL,
    full_name VARCHAR(150) NOT NULL,
    specialization VARCHAR(100) NOT NULL,
    is_active BOOLEAN NOT NULL DEFAULT TRUE,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT uq_doctors_tenant_sip UNIQUE (tenant_id, sip_number)
);

CREATE INDEX IF NOT EXISTS idx_doctors_tenant_id ON doctors(tenant_id);
CREATE INDEX IF NOT EXISTS idx_doctors_clinic_id ON doctors(clinic_id);

-- Seed data awal tenants untuk pengujian Multi-Puskesmas
INSERT INTO tenants (id, code, name, is_active)
VALUES
    ('11111111-1111-1111-1111-111111111111', 'puskesmas-01', 'Puskesmas Kecamatan Menteng', TRUE),
    ('22222222-2222-2222-2222-222222222222', 'puskesmas-02', 'Puskesmas Kecamatan Gambir', TRUE)
ON CONFLICT (code) DO NOTHING;
