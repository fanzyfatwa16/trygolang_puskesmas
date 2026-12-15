package patient

import (
	"errors"
	"sync"
)

// PatientRepository mendefinisikan kontrak penyimpanan data pasien.
type PatientRepository interface {
	FindByNIK(nik string) (*Patient, error)
	Save(p *Patient) error
	FindAll() ([]*Patient, error)
}

// InMemoryRepository adalah implementasi PatientRepository di memori yang dilindungi mutex.
type InMemoryRepository struct {
	mu       sync.RWMutex
	patients map[string]*Patient
	order    []string
	nextID   uint
}

// NewInMemoryRepository membuat InMemoryRepository kosong.
func NewInMemoryRepository() *InMemoryRepository {
	return &InMemoryRepository{
		patients: make(map[string]*Patient),
		nextID:   1,
	}
}

// FindByNIK mengambil pasien berdasarkan NIK atau mengembalikan ErrPatientNotFound.
func (r *InMemoryRepository) FindByNIK(nik string) (*Patient, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()

	p, ok := r.patients[nik]
	if !ok {
		return nil, ErrPatientNotFound
	}
	return p, nil
}

// Save menyimpan pasien baru atau lama dan memberi ID jika belum ada.
func (r *InMemoryRepository) Save(p *Patient) error {
	if p == nil {
		return errors.New("data pasien tidak boleh nil")
	}

	r.mu.Lock()
	defer r.mu.Unlock()

	if _, exists := r.patients[p.NIK]; !exists {
		if p.ID == 0 {
			p.ID = r.nextID
			r.nextID++
		}
		r.order = append(r.order, p.NIK)
	}
	r.patients[p.NIK] = p
	return nil
}

// FindAll mengembalikan semua pasien sesuai urutan registrasi.
func (r *InMemoryRepository) FindAll() ([]*Patient, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()

	result := make([]*Patient, 0, len(r.order))
	for _, nik := range r.order {
		if p, ok := r.patients[nik]; ok {
			result = append(result, p)
		}
	}
	return result, nil
}
