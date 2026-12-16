-- Migrasi alur kunjungan dan pemeriksaan medis (Hari ke-3 puskesmas-api)
-- Status kunjungan: REGISTERED -> TTV_DONE -> EXAMINED -> COMPLETED

-- 1. Tabel Kunjungan Pasien
CREATE TABLE IF NOT EXISTS visits (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id UUID NOT NULL REFERENCES tenants(id) ON DELETE RESTRICT,
    patient_id UUID NOT NULL REFERENCES patients(id) ON DELETE RESTRICT,
    clinic_id UUID NOT NULL REFERENCES clinics(id) ON DELETE RESTRICT,
    doctor_id UUID NOT NULL REFERENCES doctors(id) ON DELETE RESTRICT,
    visit_date DATE NOT NULL,
    status VARCHAR(20) NOT NULL DEFAULT 'REGISTERED'
        CHECK (status IN ('REGISTERED', 'TTV_DONE', 'EXAMINED', 'COMPLETED')),
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    -- Mencegah pasien terdaftar dua kali di poli yang sama pada hari yang sama
    CONSTRAINT uq_visits_patient_clinic_date UNIQUE (patient_id, clinic_id, visit_date)
);

CREATE INDEX IF NOT EXISTS idx_visits_tenant_date ON visits(tenant_id, visit_date);
CREATE INDEX IF NOT EXISTS idx_visits_doctor_id ON visits(doctor_id);

-- 2. Tabel Antrean (satu nomor per kunjungan)
CREATE TABLE IF NOT EXISTS queues (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id UUID NOT NULL REFERENCES tenants(id) ON DELETE RESTRICT,
    visit_id UUID NOT NULL REFERENCES visits(id) ON DELETE RESTRICT,
    clinic_id UUID NOT NULL REFERENCES clinics(id) ON DELETE RESTRICT,
    queue_date DATE NOT NULL,
    queue_number INTEGER NOT NULL CHECK (queue_number > 0),
    queue_code VARCHAR(20) NOT NULL,
    status VARCHAR(20) NOT NULL DEFAULT 'WAITING',
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT uq_queues_visit UNIQUE (visit_id),
    -- Jaring pengaman terakhir terhadap nomor antrean kembar
    CONSTRAINT uq_queues_clinic_date_number UNIQUE (clinic_id, queue_date, queue_number)
);

CREATE INDEX IF NOT EXISTS idx_queues_tenant_id ON queues(tenant_id);

-- 3. Tabel Tanda-Tanda Vital (TTV), diisi perawat satu kali per kunjungan
CREATE TABLE IF NOT EXISTS vital_signs (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id UUID NOT NULL REFERENCES tenants(id) ON DELETE RESTRICT,
    visit_id UUID NOT NULL REFERENCES visits(id) ON DELETE RESTRICT,
    chief_complaint TEXT NOT NULL,
    systolic_bp INTEGER NOT NULL CHECK (systolic_bp BETWEEN 40 AND 300),
    diastolic_bp INTEGER NOT NULL CHECK (diastolic_bp BETWEEN 20 AND 200),
    temperature_c NUMERIC(4,1) NOT NULL CHECK (temperature_c BETWEEN 30.0 AND 45.0),
    weight_kg NUMERIC(5,2) NOT NULL CHECK (weight_kg > 0 AND weight_kg <= 500),
    height_cm NUMERIC(5,2) NOT NULL CHECK (height_cm > 0 AND height_cm <= 300),
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT uq_vital_signs_visit UNIQUE (visit_id)
);

CREATE INDEX IF NOT EXISTS idx_vital_signs_tenant_id ON vital_signs(tenant_id);

-- 4. Tabel Diagnosis Dokter, satu kali per kunjungan
CREATE TABLE IF NOT EXISTS diagnoses (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id UUID NOT NULL REFERENCES tenants(id) ON DELETE RESTRICT,
    visit_id UUID NOT NULL REFERENCES visits(id) ON DELETE RESTRICT,
    doctor_id UUID NOT NULL REFERENCES doctors(id) ON DELETE RESTRICT,
    anamnesis TEXT NOT NULL,
    icd10_code VARCHAR(10) NOT NULL,
    diagnosis_notes TEXT NOT NULL,
    treatment_plan TEXT,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT uq_diagnoses_visit UNIQUE (visit_id)
);

CREATE INDEX IF NOT EXISTS idx_diagnoses_tenant_id ON diagnoses(tenant_id);
CREATE INDEX IF NOT EXISTS idx_diagnoses_doctor_id ON diagnoses(doctor_id);

-- 5. Tabel Resep Obat (header), satu resep per kunjungan
CREATE TABLE IF NOT EXISTS prescriptions (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id UUID NOT NULL REFERENCES tenants(id) ON DELETE RESTRICT,
    visit_id UUID NOT NULL REFERENCES visits(id) ON DELETE RESTRICT,
    doctor_id UUID NOT NULL REFERENCES doctors(id) ON DELETE RESTRICT,
    status VARCHAR(20) NOT NULL DEFAULT 'ISSUED' CHECK (status IN ('ISSUED', 'DISPENSED')),
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    -- Mencegah resep ganda pada kunjungan yang sama
    CONSTRAINT uq_prescriptions_visit UNIQUE (visit_id)
);

CREATE INDEX IF NOT EXISTS idx_prescriptions_tenant_id ON prescriptions(tenant_id);
CREATE INDEX IF NOT EXISTS idx_prescriptions_doctor_id ON prescriptions(doctor_id);

-- 6. Tabel Item Resep (satu resep berisi satu atau lebih obat)
CREATE TABLE IF NOT EXISTS prescription_items (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id UUID NOT NULL REFERENCES tenants(id) ON DELETE RESTRICT,
    prescription_id UUID NOT NULL REFERENCES prescriptions(id) ON DELETE RESTRICT,
    medicine_name VARCHAR(150) NOT NULL,
    dosage VARCHAR(100) NOT NULL,
    frequency VARCHAR(100) NOT NULL,
    quantity INTEGER NOT NULL CHECK (quantity > 0),
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_prescription_items_tenant_id ON prescription_items(tenant_id);
CREATE INDEX IF NOT EXISTS idx_prescription_items_prescription_id ON prescription_items(prescription_id);
