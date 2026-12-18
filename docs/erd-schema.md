# ERD Puskesmas Multi-Tenant

DDL lengkap: [001_init_master.sql](../migrations/001_init_master.sql) (master), [003_init_visit_medical.sql](../migrations/003_init_visit_medical.sql) (kunjungan dan medis), dan [004_add_bpjs_active.sql](../migrations/004_add_bpjs_active.sql) (status BPJS). Semua primary key memakai UUID.

## Master data

```mermaid
erDiagram
    tenants ||--o{ users : "memiliki"
    tenants ||--o{ patients : "memiliki"
    tenants ||--o{ clinics : "memiliki"
    tenants ||--o{ doctors : "memiliki"
    clinics ||--o{ doctors : "menaungi"

    tenants {
        uuid id PK
        varchar code UK
        varchar name
        boolean is_active
    }
    users {
        uuid id PK
        uuid tenant_id FK
        varchar username UK
        varchar email UK
        text password_hash
        varchar role "ADMIN, PETUGAS, PERAWAT, DOKTER, APOTEKER"
        boolean is_active
    }
    patients {
        uuid id PK
        uuid tenant_id FK
        char nik "16 digit"
        varchar no_bpjs "13 digit"
        boolean bpjs_active
        varchar gender "L atau P"
        varchar full_name
        date birth_date
        varchar phone
        text address
        timestamptz deleted_at "soft delete"
    }
    clinics {
        uuid id PK
        uuid tenant_id FK
        varchar code
        varchar name
        text description
        boolean is_active
    }
    doctors {
        uuid id PK
        uuid tenant_id FK
        uuid clinic_id FK
        varchar sip_number
        varchar full_name
        varchar specialization
        boolean is_active
    }
```

Kolom `created_at` dan `updated_at` ada di semua tabel.

## Constraint dan index

| Tabel | Unik | CHECK | Index tambahan |
|---|---|---|---|
| tenants | `code` | - | - |
| users | `username`, `email` | `role` | `tenant_id` |
| patients | `(tenant_id, nik)`, `(tenant_id, no_bpjs)` | NIK 16 digit, BPJS 13 digit, gender L/P | `tenant_id`, `full_name`, `deleted_at` |
| clinics | `(tenant_id, code)` | - | `tenant_id` |
| doctors | `(tenant_id, sip_number)` | - | `tenant_id`, `clinic_id` |

Semua foreign key memakai `ON DELETE RESTRICT`: puskesmas atau poli yang masih dipakai tidak bisa dihapus.

## Kunjungan dan pemeriksaan medis

Status kunjungan berurutan dan tidak boleh dilompati:
`REGISTERED` → `TTV_DONE` → `EXAMINED` → `COMPLETED`.

```mermaid
erDiagram
    patients ||--o{ visits : "berkunjung"
    clinics ||--o{ visits : "dituju"
    doctors ||--o{ visits : "menangani"
    visits ||--o| queues : "mendapat"
    visits ||--o| vital_signs : "diperiksa awal"
    visits ||--o| diagnoses : "didiagnosis"
    visits ||--o| prescriptions : "diberi"
    prescriptions ||--o{ prescription_items : "berisi"

    visits {
        uuid id PK
        uuid tenant_id FK
        uuid patient_id FK
        uuid clinic_id FK
        uuid doctor_id FK
        date visit_date
        varchar status
    }
    queues {
        uuid id PK
        uuid tenant_id FK
        uuid visit_id FK
        uuid clinic_id FK
        date queue_date
        integer queue_number
        varchar queue_code "contoh A-001"
        varchar status
    }
    vital_signs {
        uuid id PK
        uuid tenant_id FK
        uuid visit_id FK
        text chief_complaint
        integer systolic_bp
        integer diastolic_bp
        numeric temperature_c
        numeric weight_kg
        numeric height_cm
    }
    diagnoses {
        uuid id PK
        uuid tenant_id FK
        uuid visit_id FK
        uuid doctor_id FK
        text anamnesis
        varchar icd10_code
        text diagnosis_notes
        text treatment_plan
    }
    prescriptions {
        uuid id PK
        uuid tenant_id FK
        uuid visit_id FK
        uuid doctor_id FK
        varchar status "ISSUED, DISPENSED"
    }
    prescription_items {
        uuid id PK
        uuid tenant_id FK
        uuid prescription_id FK
        varchar medicine_name
        varchar dosage
        varchar frequency
        integer quantity
    }
```

| Tabel | Unik | CHECK |
|---|---|---|
| visits | `(patient_id, clinic_id, visit_date)` | `status` |
| queues | `visit_id`, `(clinic_id, queue_date, queue_number)` | `queue_number > 0` |
| vital_signs | `visit_id` | sistolik 40–300, diastolik 20–200, suhu 30–45, berat >0–500, tinggi >0–300 |
| diagnoses | `visit_id` | - |
| prescriptions | `visit_id` | `status` |
| prescription_items | - | `quantity > 0` |

## Audit trail

`audit_logs` mencatat enam aksi: `LOGIN`, `CREATE_PATIENT`, `UPDATE_PATIENT`, `CREATE_VISIT`, `CREATE_DIAGNOSIS`, `CREATE_PRESCRIPTION`.

| Kolom | Isi |
|---|---|
| `tenant_id` | Puskesmas tempat aksi terjadi |
| `actor_id`, `actor_role` | Pengguna yang melakukan |
| `action`, `entity_type`, `entity_id` | Aksi dan data yang terkena |
| `detail` | Keterangan tambahan; NIK dan BPJS disamarkan, tanpa isi medis |
| `correlation_id` | Penghubung ke log aplikasi |
| `created_at` | Waktu kejadian |

Tabel ini hanya bisa ditambah: trigger database menolak `UPDATE`, `DELETE`, dan `TRUNCATE`.
