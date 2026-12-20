package master

import (
	"GoLang/internal/audit"
	"context"
	"errors"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgconn"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

var (
	// ErrDuplicateNIK menandakan NIK sudah terdaftar pada tenant yang sama.
	ErrDuplicateNIK = errors.New("pasien dengan NIK tersebut sudah terdaftar")
	// ErrDuplicateBPJS menandakan nomor BPJS sudah terdaftar pada tenant yang sama.
	ErrDuplicateBPJS = errors.New("pasien dengan nomor BPJS tersebut sudah terdaftar")
	// ErrDuplicateClinicCode menandakan kode poli sudah terdaftar pada tenant yang sama.
	ErrDuplicateClinicCode = errors.New("kode poli sudah terdaftar pada tenant ini")
	// ErrDuplicateSIP menandakan nomor SIP dokter sudah terdaftar pada tenant yang sama.
	ErrDuplicateSIP = errors.New("nomor SIP dokter sudah terdaftar pada tenant ini")
	// ErrPatientNotFound menandakan pasien tidak ditemukan pada tenant aktif.
	ErrPatientNotFound = errors.New("pasien tidak ditemukan")
	// ErrClinicNotFound menandakan poli tidak ditemukan pada tenant aktif.
	ErrClinicNotFound = errors.New("poli tidak ditemukan pada tenant ini")
	// ErrDoctorNotFound menandakan dokter tidak ditemukan pada tenant aktif.
	ErrDoctorNotFound = errors.New("dokter tidak ditemukan pada tenant ini")
	// ErrTenantNotFound menandakan tenant Puskesmas tidak ditemukan atau tidak aktif.
	ErrTenantNotFound = errors.New("tenant puskesmas tidak ditemukan atau tidak aktif")
)

// TenantRepository mendefinisikan kontrak pencarian tenant aktif.
type TenantRepository interface {
	FindByIDOrCode(ctx context.Context, identifier string) (*Tenant, error)
}

// PatientRepository mendefinisikan kontrak akses data pasien yang terisolasi per tenant_id.
type PatientRepository interface {
	Create(ctx context.Context, patient *Patient) error
	FindByID(ctx context.Context, tenantID, id uuid.UUID) (*Patient, error)
	FindByNIK(ctx context.Context, tenantID uuid.UUID, nik string) (*Patient, error)
	FindByBPJS(ctx context.Context, tenantID uuid.UUID, noBPJS string) (*Patient, error)
	List(ctx context.Context, tenantID uuid.UUID, page, limit int, keyword string) ([]Patient, int64, error)
	Update(ctx context.Context, patient *Patient) error
}

// ClinicRepository mendefinisikan kontrak akses data poli yang terisolasi per tenant_id.
type ClinicRepository interface {
	Create(ctx context.Context, clinic *Clinic) error
	FindByID(ctx context.Context, tenantID, id uuid.UUID) (*Clinic, error)
	FindByCode(ctx context.Context, tenantID uuid.UUID, code string) (*Clinic, error)
	List(ctx context.Context, tenantID uuid.UUID, page, limit int) ([]Clinic, int64, error)
}

// DoctorRepository mendefinisikan kontrak akses data dokter yang terisolasi per tenant_id.
type DoctorRepository interface {
	Create(ctx context.Context, doctor *Doctor) error
	FindBySIP(ctx context.Context, tenantID uuid.UUID, sipNumber string) (*Doctor, error)
	FindByID(ctx context.Context, tenantID, id uuid.UUID) (*Doctor, error)
	ExistsActiveInClinic(ctx context.Context, tenantID, doctorID, clinicID uuid.UUID) (bool, error)
	List(ctx context.Context, tenantID uuid.UUID, page, limit int) ([]Doctor, int64, error)
}

// GormTenantRepository adalah implementasi GORM PostgreSQL untuk TenantRepository.
type GormTenantRepository struct {
	db *gorm.DB
}

// NewGormTenantRepository membuat instance GormTenantRepository.
func NewGormTenantRepository(db *gorm.DB) *GormTenantRepository {
	return &GormTenantRepository{db: db}
}

// FindByIDOrCode mencari tenant aktif berdasarkan UUID atau kode uniknya.
func (r *GormTenantRepository) FindByIDOrCode(ctx context.Context, identifier string) (*Tenant, error) {
	var tenant Tenant
	trimmed := strings.TrimSpace(identifier)

	query := r.db.WithContext(ctx).Where("is_active = ?", true)
	if parsedID, err := uuid.Parse(trimmed); err == nil {
		query = query.Where("id = ?", parsedID)
	} else {
		query = query.Where("code = ?", trimmed)
	}

	if err := query.First(&tenant).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, ErrTenantNotFound
		}
		return nil, err
	}
	return &tenant, nil
}

// GormPatientRepository adalah implementasi GORM PostgreSQL untuk PatientRepository.
type GormPatientRepository struct {
	db *gorm.DB
}

// NewGormPatientRepository membuat instance GormPatientRepository.
func NewGormPatientRepository(db *gorm.DB) *GormPatientRepository {
	return &GormPatientRepository{db: db}
}

// Create menyimpan pasien baru ke PostgreSQL dan memetakan pelanggaran constraint unik.
func (r *GormPatientRepository) Create(ctx context.Context, patient *Patient) error {
	err := r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := tx.Create(patient).Error; err != nil {
			return err
		}
		return audit.Record(ctx, tx, audit.Entry{
			TenantID: patient.TenantID, Action: audit.ActionCreatePatient, EntityType: "patient", EntityID: patient.ID,
			Detail: map[string]any{"nik": patient.NIK, "no_bpjs": patient.NoBPJS},
		})
	})
	if err != nil {
		if mapped := mapPatientUniqueError(err); mapped != nil {
			return mapped
		}
		return err
	}
	return nil
}

// FindByID mengambil pasien berdasarkan UUID dalam ruang lingkup tenantID.
func (r *GormPatientRepository) FindByID(ctx context.Context, tenantID, id uuid.UUID) (*Patient, error) {
	var p Patient
	err := r.db.WithContext(ctx).
		Where("tenant_id = ? AND id = ?", tenantID, id).
		First(&p).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, ErrPatientNotFound
		}
		return nil, err
	}
	return &p, nil
}

// FindByNIK mengambil pasien berdasarkan NIK dalam ruang lingkup tenantID.
func (r *GormPatientRepository) FindByNIK(ctx context.Context, tenantID uuid.UUID, nik string) (*Patient, error) {
	var p Patient
	err := r.db.WithContext(ctx).
		Where("tenant_id = ? AND nik = ?", tenantID, nik).
		First(&p).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, ErrPatientNotFound
		}
		return nil, err
	}
	return &p, nil
}

// FindByBPJS mengambil pasien berdasarkan nomor BPJS dalam ruang lingkup tenantID.
func (r *GormPatientRepository) FindByBPJS(ctx context.Context, tenantID uuid.UUID, noBPJS string) (*Patient, error) {
	var p Patient
	err := r.db.WithContext(ctx).
		Where("tenant_id = ? AND no_bpjs = ?", tenantID, noBPJS).
		First(&p).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, ErrPatientNotFound
		}
		return nil, err
	}
	return &p, nil
}

// List mengembalikan daftar pasien terpaginasi pada tenantID beserta total data.
func (r *GormPatientRepository) List(ctx context.Context, tenantID uuid.UUID, page, limit int, keyword string) ([]Patient, int64, error) {
	var (
		patients []Patient
		total    int64
	)

	query := r.db.WithContext(ctx).Model(&Patient{}).Where("tenant_id = ?", tenantID)
	if kw := strings.TrimSpace(keyword); kw != "" {
		query = query.Where("full_name ILIKE ?", "%"+kw+"%")
	}

	if err := query.Count(&total).Error; err != nil {
		return nil, 0, err
	}

	offset := (page - 1) * limit
	if err := query.Order("created_at DESC").Offset(offset).Limit(limit).Find(&patients).Error; err != nil {
		return nil, 0, err
	}

	return patients, total, nil
}

// Update memperbarui data pasien dalam ruang lingkup tenant_id pasien tersebut.
// Sengaja tidak memakai Save karena Save melakukan INSERT ketika tidak ada baris yang cocok.
func (r *GormPatientRepository) Update(ctx context.Context, patient *Patient) error {
	err := r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		// Data lama dikunci dan dibaca untuk mencatat field apa saja yang berubah.
		var old Patient
		err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).
			Where("tenant_id = ? AND id = ?", patient.TenantID, patient.ID).
			First(&old).Error
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return ErrPatientNotFound
		}
		if err != nil {
			return err
		}
		if err := tx.Model(&Patient{}).
			Where("tenant_id = ? AND id = ?", patient.TenantID, patient.ID).
			Select("NIK", "NoBPJS", "BPJSActive", "Gender", "FullName", "BirthDate", "Phone", "Address", "UpdatedAt").
			Updates(patient).Error; err != nil {
			return err
		}
		return audit.Record(ctx, tx, audit.Entry{
			TenantID: patient.TenantID, Action: audit.ActionUpdatePatient, EntityType: "patient", EntityID: patient.ID,
			Detail: map[string]any{"nik": patient.NIK, "changed_fields": changedFields(&old, patient)},
		})
	})
	if mapped := mapPatientUniqueError(err); mapped != nil {
		return mapped
	}
	return err
}

// changedFields mengembalikan nama field yang berubah, tanpa isinya agar data pribadi tidak masuk audit.
func changedFields(old, updated *Patient) []string {
	changed := []string{}
	for _, f := range []struct {
		name    string
		differs bool
	}{
		{"nik", old.NIK != updated.NIK},
		{"no_bpjs", old.NoBPJS != updated.NoBPJS},
		{"bpjs_active", old.BPJSActive != updated.BPJSActive},
		{"gender", old.Gender != updated.Gender},
		{"full_name", old.FullName != updated.FullName},
		{"birth_date", !old.BirthDate.Equal(updated.BirthDate)},
		{"phone", old.Phone != updated.Phone},
		{"address", old.Address != updated.Address},
	} {
		if f.differs {
			changed = append(changed, f.name)
		}
	}
	return changed
}

// GormClinicRepository adalah implementasi GORM PostgreSQL untuk ClinicRepository.
type GormClinicRepository struct {
	db *gorm.DB
}

// NewGormClinicRepository membuat instance GormClinicRepository.
func NewGormClinicRepository(db *gorm.DB) *GormClinicRepository {
	return &GormClinicRepository{db: db}
}

// Create menyimpan poli baru dan memetakan pelanggaran unik kode poli per tenant.
func (r *GormClinicRepository) Create(ctx context.Context, clinic *Clinic) error {
	if err := r.db.WithContext(ctx).Create(clinic).Error; err != nil {
		if isUniqueViolation(err) {
			return ErrDuplicateClinicCode
		}
		return err
	}
	return nil
}

// FindByID mengambil poli berdasarkan UUID dalam ruang lingkup tenantID.
func (r *GormClinicRepository) FindByID(ctx context.Context, tenantID, id uuid.UUID) (*Clinic, error) {
	var clinic Clinic
	err := r.db.WithContext(ctx).
		Where("tenant_id = ? AND id = ?", tenantID, id).
		First(&clinic).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, ErrClinicNotFound
		}
		return nil, err
	}
	return &clinic, nil
}

// FindByCode mengambil poli berdasarkan kode dalam ruang lingkup tenantID.
func (r *GormClinicRepository) FindByCode(ctx context.Context, tenantID uuid.UUID, code string) (*Clinic, error) {
	var clinic Clinic
	err := r.db.WithContext(ctx).
		Where("tenant_id = ? AND code = ?", tenantID, code).
		First(&clinic).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, ErrClinicNotFound
		}
		return nil, err
	}
	return &clinic, nil
}

// List mengembalikan daftar poli terpaginasi untuk tenantID.
func (r *GormClinicRepository) List(ctx context.Context, tenantID uuid.UUID, page, limit int) ([]Clinic, int64, error) {
	var (
		clinics []Clinic
		total   int64
	)

	query := r.db.WithContext(ctx).Model(&Clinic{}).Where("tenant_id = ?", tenantID)
	if err := query.Count(&total).Error; err != nil {
		return nil, 0, err
	}

	offset := (page - 1) * limit
	if err := query.Order("code ASC").Offset(offset).Limit(limit).Find(&clinics).Error; err != nil {
		return nil, 0, err
	}

	return clinics, total, nil
}

// GormDoctorRepository adalah implementasi GORM PostgreSQL untuk DoctorRepository.
type GormDoctorRepository struct {
	db *gorm.DB
}

// NewGormDoctorRepository membuat instance GormDoctorRepository.
func NewGormDoctorRepository(db *gorm.DB) *GormDoctorRepository {
	return &GormDoctorRepository{db: db}
}

// Create menyimpan dokter baru dan memetakan pelanggaran constraint unik atau FK.
func (r *GormDoctorRepository) Create(ctx context.Context, doctor *Doctor) error {
	if err := r.db.WithContext(ctx).Omit("Clinic").Create(doctor).Error; err != nil {
		if isUniqueViolation(err) {
			return ErrDuplicateSIP
		}
		if isForeignKeyViolation(err) {
			return ErrClinicNotFound
		}
		return err
	}
	return nil
}

// FindBySIP mengambil dokter berdasarkan nomor SIP dalam ruang lingkup tenantID.
func (r *GormDoctorRepository) FindBySIP(ctx context.Context, tenantID uuid.UUID, sipNumber string) (*Doctor, error) {
	var doctor Doctor
	err := r.db.WithContext(ctx).
		Where("tenant_id = ? AND sip_number = ?", tenantID, sipNumber).
		First(&doctor).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, gorm.ErrRecordNotFound
		}
		return nil, err
	}
	return &doctor, nil
}

// FindByID mengambil dokter berdasarkan ID dalam ruang lingkup tenantID.
func (r *GormDoctorRepository) FindByID(ctx context.Context, tenantID, id uuid.UUID) (*Doctor, error) {
	var doctor Doctor
	err := r.db.WithContext(ctx).Where("tenant_id = ? AND id = ?", tenantID, id).First(&doctor).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, ErrDoctorNotFound
	}
	if err != nil {
		return nil, err
	}
	return &doctor, nil
}

// ExistsActiveInClinic memeriksa apakah dokter aktif dan terdaftar pada poli aktif di tenantID.
func (r *GormDoctorRepository) ExistsActiveInClinic(ctx context.Context, tenantID, doctorID, clinicID uuid.UUID) (bool, error) {
	var total int64
	err := r.db.WithContext(ctx).Model(&Doctor{}).
		Joins("JOIN clinics ON clinics.id = doctors.clinic_id AND clinics.tenant_id = doctors.tenant_id").
		Where("doctors.tenant_id = ? AND doctors.id = ? AND doctors.clinic_id = ?", tenantID, doctorID, clinicID).
		Where("doctors.is_active AND clinics.is_active").
		Count(&total).Error
	return total > 0, err
}

// List mengembalikan daftar dokter terpaginasi beserta relasi Clinic pada tenantID.
func (r *GormDoctorRepository) List(ctx context.Context, tenantID uuid.UUID, page, limit int) ([]Doctor, int64, error) {
	var (
		doctors []Doctor
		total   int64
	)

	query := r.db.WithContext(ctx).Model(&Doctor{}).Where("tenant_id = ?", tenantID)
	if err := query.Count(&total).Error; err != nil {
		return nil, 0, err
	}

	offset := (page - 1) * limit
	if err := r.db.WithContext(ctx).
		Preload("Clinic", "tenant_id = ?", tenantID).
		Where("tenant_id = ?", tenantID).
		Order("full_name ASC").
		Offset(offset).
		Limit(limit).
		Find(&doctors).Error; err != nil {
		return nil, 0, err
	}

	return doctors, total, nil
}

func mapPatientUniqueError(err error) error {
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == "23505" {
		if strings.Contains(pgErr.ConstraintName, "bpjs") {
			return ErrDuplicateBPJS
		}
		return ErrDuplicateNIK
	}
	if errors.Is(err, gorm.ErrDuplicatedKey) {
		return ErrDuplicateNIK
	}
	return nil
}

func isUniqueViolation(err error) bool {
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == "23505" {
		return true
	}
	return errors.Is(err, gorm.ErrDuplicatedKey)
}

func isForeignKeyViolation(err error) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && pgErr.Code == "23503"
}

// ErrImportDuplicate adalah alasan baris import dilewati karena sudah ada di database.
var ErrImportDuplicate = errors.New("NIK atau nomor BPJS sudah terdaftar di Puskesmas ini")

// ImportBatch menyimpan satu batch pasien hasil import CSV dengan satu perintah INSERT.
// ON CONFLICT DO NOTHING membiarkan PostgreSQL memeriksa duplikat langsung lewat index unik
// (tenant_id, nik) dan (tenant_id, no_bpjs), termasuk pasien yang sudah dihapus. RETURNING nik
// memberi tahu baris mana yang benar-benar masuk; sisanya dilaporkan sebagai duplikat.
func (r *GormPatientRepository) ImportBatch(ctx context.Context, tenantID uuid.UUID, patients []Patient) (map[int]string, error) {
	if len(patients) == 0 {
		return nil, nil
	}
	const columns = 12
	var sql strings.Builder
	sql.WriteString(`INSERT INTO patients (id, tenant_id, nik, no_bpjs, bpjs_active, gender, full_name, birth_date, phone, address, created_at, updated_at) VALUES `)
	args := make([]any, 0, len(patients)*columns)
	for i, p := range patients {
		if i > 0 {
			sql.WriteString(",")
		}
		sql.WriteString("(?,?,?,?,?,?,?,?,?,?,?,?)")
		args = append(args, p.ID, tenantID, p.NIK, p.NoBPJS, p.BPJSActive, p.Gender, p.FullName, p.BirthDate,
			p.Phone, p.Address, p.CreatedAt, p.UpdatedAt)
	}
	sql.WriteString(" ON CONFLICT DO NOTHING RETURNING nik")

	var inserted []string
	if err := r.db.WithContext(ctx).Raw(sql.String(), args...).Scan(&inserted).Error; err != nil {
		return nil, err
	}
	saved := make(map[string]bool, len(inserted))
	for _, nik := range inserted {
		saved[nik] = true
	}
	skipped := map[int]string{}
	for i, p := range patients {
		if !saved[p.NIK] {
			skipped[i] = ErrImportDuplicate.Error()
		}
	}
	return skipped, nil
}

// RecordImport mencatat ringkasan import ke audit log, tanpa daftar NIK.
func (r *GormPatientRepository) RecordImport(ctx context.Context, tenantID uuid.UUID, s ImportSummary) error {
	return audit.Record(ctx, r.db, audit.Entry{
		TenantID: tenantID, Action: audit.ActionImportPatients, EntityType: "patient_import", EntityID: uuid.New(),
		Detail: map[string]any{"total_rows": s.TotalRows, "imported": s.Imported, "failed": s.Failed, "duration_ms": s.DurationMS},
	})
}
