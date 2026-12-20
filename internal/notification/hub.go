// Package notification menyalurkan event dari service lain ke petugas yang sedang membuka
// stream notifikasi (Server-Sent Events), dipisah per Puskesmas.
package notification

import (
	"errors"
	"sync"
	"time"

	"github.com/google/uuid"
)

const (
	// bufferSize adalah jumlah event yang boleh menunggu per koneksi. Koneksi yang lambat
	// membaca tidak boleh menahan koneksi lain: event untuknya dibuang jika buffer penuh.
	bufferSize = 16
	// MaxSubscribersPerTenant membatasi koneksi terbuka per Puskesmas (OWASP API4:2023).
	MaxSubscribersPerTenant = 50
)

// ErrTooManySubscribers menandakan batas koneksi per Puskesmas sudah tercapai.
var ErrTooManySubscribers = errors.New("terlalu banyak koneksi notifikasi terbuka, coba lagi nanti")

// Event adalah notifikasi yang dikirim ke petugas.
type Event struct {
	Event     string `json:"event"`
	Message   string `json:"message"`
	VisitID   string `json:"visit_id,omitempty"`
	QueueCode string `json:"queue_code,omitempty"`
	CreatedAt string `json:"created_at"`
}

// Hub menyimpan daftar koneksi per tenant. Aman dipakai banyak goroutine sekaligus.
type Hub struct {
	mu   sync.RWMutex
	subs map[uuid.UUID]map[chan Event]struct{}
}

// NewHub membuat Hub kosong.
func NewHub() *Hub {
	return &Hub{subs: map[uuid.UUID]map[chan Event]struct{}{}}
}

// Subscribe mendaftarkan satu koneksi. Panggil unsubscribe saat koneksi ditutup, supaya
// channel dan goroutine-nya tidak tertinggal (goroutine leak).
func (h *Hub) Subscribe(tenantID uuid.UUID) (events <-chan Event, unsubscribe func(), err error) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if len(h.subs[tenantID]) >= MaxSubscribersPerTenant {
		return nil, nil, ErrTooManySubscribers
	}
	ch := make(chan Event, bufferSize)
	if h.subs[tenantID] == nil {
		h.subs[tenantID] = map[chan Event]struct{}{}
	}
	h.subs[tenantID][ch] = struct{}{}

	var once sync.Once
	return ch, func() {
		once.Do(func() {
			h.mu.Lock()
			defer h.mu.Unlock()
			delete(h.subs[tenantID], ch)
			if len(h.subs[tenantID]) == 0 {
				delete(h.subs, tenantID)
			}
			close(ch)
		})
	}, nil
}

// Publish mengirim event ke semua koneksi milik tenant tersebut, tanpa pernah menunggu.
// Hasilnya jumlah koneksi yang menerima.
func (h *Hub) Publish(tenantID uuid.UUID, e Event) int {
	if e.CreatedAt == "" {
		e.CreatedAt = time.Now().UTC().Format(time.RFC3339)
	}
	h.mu.RLock()
	defer h.mu.RUnlock()
	delivered := 0
	for ch := range h.subs[tenantID] {
		select {
		case ch <- e:
			delivered++
		default: // buffer penuh: koneksi ini terlalu lambat, event untuknya dibuang
		}
	}
	return delivered
}

// Count mengembalikan jumlah koneksi yang sedang terbuka di semua tenant.
func (h *Hub) Count() int {
	h.mu.RLock()
	defer h.mu.RUnlock()
	n := 0
	for _, subs := range h.subs {
		n += len(subs)
	}
	return n
}
