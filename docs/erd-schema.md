# ERD Master Data Multi-Tenant

DDL lengkap: [001_init_master.sql](../migrations/001_init_master.sql). Semua primary key memakai UUID.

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
        varchar role "ADMIN, PETUGAS, PERAWAT, DOKTER"
        boolean is_active
    }
    patients {
        uuid id PK
        uuid tenant_id FK
        char nik "16 digit"
        varchar no_bpjs "13 digit"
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
