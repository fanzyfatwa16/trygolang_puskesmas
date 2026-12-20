-- Riwayat pengiriman kunjungan ke SATUSEHAT (Hari ke-5).
-- Satu kunjungan hanya boleh terkirim sekali: baris PENDING dibuat sebelum mengirim, sehingga
-- dua klik bersamaan tidak menghasilkan dua Encounter di SATUSEHAT.
CREATE TABLE IF NOT EXISTS satusehat_submissions (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id UUID NOT NULL REFERENCES tenants(id) ON DELETE RESTRICT,
    visit_id UUID NOT NULL REFERENCES visits(id) ON DELETE RESTRICT,
    status VARCHAR(20) NOT NULL CHECK (status IN ('PENDING', 'SENT')),
    patient_ihs VARCHAR(20),
    encounter_id VARCHAR(64),
    resource_count INTEGER,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT uq_satusehat_submissions_visit UNIQUE (tenant_id, visit_id)
);
