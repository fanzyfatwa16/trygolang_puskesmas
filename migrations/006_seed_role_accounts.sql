-- Akun contoh untuk role yang belum punya akun (Hari ke-4).
-- KHUSUS DEVELOPMENT: password semua akun ini adalah Puskesmas123! (bcrypt). Jangan dimuat ke production.
INSERT INTO users (id, tenant_id, username, email, password_hash, role, is_active)
VALUES
    ('a1000001-0000-4000-8000-000000000004', '11111111-1111-1111-1111-111111111111', 'dokter_menteng', 'dokter.menteng@puskesmas.local', '$2a$10$H7A8Za7FCQB82MWE5aapIO5pl8gmFAwR3MOw.pcKAYU7N5HV/sXRe', 'DOKTER', TRUE),
    ('a1000001-0000-4000-8000-000000000005', '11111111-1111-1111-1111-111111111111', 'apoteker_menteng', 'apoteker.menteng@puskesmas.local', '$2a$10$LetBcCWc2ZGwu1s4bQc5cu11.RK7oezaSdLfJM7QI/RUjqftIJyU2', 'APOTEKER', TRUE),
    ('a2000001-0000-4000-8000-000000000002', '22222222-2222-2222-2222-222222222222', 'loket_gambir', 'loket.gambir@puskesmas.local', '$2a$10$8.e7b9P0VvgWFBq.BSW1..pyL6jkf3v2sfiSXT3WF5dd4wGCilhqS', 'PETUGAS', TRUE),
    ('a2000001-0000-4000-8000-000000000003', '22222222-2222-2222-2222-222222222222', 'perawat_gambir', 'perawat.gambir@puskesmas.local', '$2a$10$FL7SO5NkEJiGrur8nM4sO.warcUiS3hiaHya1maE0lYVLg0k3TJzC', 'PERAWAT', TRUE),
    ('a2000001-0000-4000-8000-000000000004', '22222222-2222-2222-2222-222222222222', 'dokter_gambir', 'dokter.gambir@puskesmas.local', '$2a$10$5nVJVmsQNkpnXJLhcZeIu.f7rwptOB4L2DoE92UAvZqnxdADjb2Ny', 'DOKTER', TRUE),
    ('a2000001-0000-4000-8000-000000000005', '22222222-2222-2222-2222-222222222222', 'apoteker_gambir', 'apoteker.gambir@puskesmas.local', '$2a$10$riIC049BjPtnIx075i0MmuDqAm0nlPgxWkB.tdpoTbf3ix4MsHLAO', 'APOTEKER', TRUE)
ON CONFLICT DO NOTHING;
