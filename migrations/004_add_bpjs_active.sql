-- Status keaktifan BPJS pasien (latihan Hari ke-3). Pasien lama dianggap aktif.
ALTER TABLE patients ADD COLUMN IF NOT EXISTS bpjs_active BOOLEAN NOT NULL DEFAULT TRUE;
