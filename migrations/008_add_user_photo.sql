-- Foto profil pengguna (Hari ke-5). File-nya disimpan di MinIO, database hanya menyimpan lokasi file-nya.
ALTER TABLE users ADD COLUMN IF NOT EXISTS photo_key VARCHAR(255);
