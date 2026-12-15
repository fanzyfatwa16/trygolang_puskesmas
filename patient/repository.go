package patient

import (
	"errors"
	"sync"
)

// PatientRepository defines persistence operations for Patient entities.
type PatientRepository interface {
	FindByNIK(nik string) (*Patient, error)
	Save(p *Patient) error
	FindAll() ([]*Patient, error)
}

// InMemoryRepository is a thread-safe in-memory implementation of PatientRepository.
type InMemoryRepository struct {
	mu       sync.RWMutex
	patients map[string]*Patient
	order    []string
	nextID   uint
}

// NewInMemoryRepository constructs an empty InMemoryRepository.
func NewInMemoryRepository() *InMemoryRepository {
	return &InMemoryRepository{
		patients: make(map[string]*Patient),
		nextID:   1,
	}
}

// FindByNIK retrieves a patient pointer by NIK or returns ErrPatientNotFound.
func (r *InMemoryRepository) FindByNIK(nik string) (*Patient, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()

	p, ok := r.patients[nik]
	if !ok {
		return nil, ErrPatientNotFound
	}
	return p, nil
}

// Save stores a new or existing patient in memory and assigns an ID if unset.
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

// FindAll returns all registered patients in registration order.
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
