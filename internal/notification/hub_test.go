package notification

import (
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
)

func TestHubTenantIsolationAndUnsubscribe(t *testing.T) {
	h := NewHub()
	menteng, gambir := uuid.New(), uuid.New()
	a, unsubA, _ := h.Subscribe(menteng)
	b, unsubB, _ := h.Subscribe(gambir)

	if got := h.Publish(menteng, Event{Event: "VISIT_REGISTERED", Message: "antrean A-001"}); got != 1 {
		t.Fatalf("delivered = %d, want 1", got)
	}
	if e := <-a; e.Message != "antrean A-001" || e.CreatedAt == "" {
		t.Fatalf("event = %+v", e)
	}
	select {
	case e := <-b:
		t.Fatalf("Puskesmas lain menerima event %+v", e)
	default:
	}

	unsubA()
	unsubA() // aman dipanggil dua kali
	unsubB()
	if _, ok := <-a; ok {
		t.Fatal("channel harus tertutup setelah unsubscribe")
	}
	if h.Count() != 0 {
		t.Fatalf("Count = %d, want 0", h.Count())
	}
}

// Koneksi yang tidak pernah membaca tidak boleh membuat Publish menunggu.
func TestHubSlowSubscriberDoesNotBlock(t *testing.T) {
	h := NewHub()
	tenant := uuid.New()
	_, unsubSlow, _ := h.Subscribe(tenant)
	defer unsubSlow()
	fast, unsubFast, _ := h.Subscribe(tenant)
	defer unsubFast()

	done := make(chan struct{})
	go func() {
		for range bufferSize * 10 {
			h.Publish(tenant, Event{Event: "TTV_DONE"})
			<-fast
		}
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("Publish tertahan oleh koneksi yang lambat")
	}
}

func TestHubLimitPerTenant(t *testing.T) {
	h := NewHub()
	tenant := uuid.New()
	var unsubs []func()
	for range MaxSubscribersPerTenant {
		_, unsub, err := h.Subscribe(tenant)
		if err != nil {
			t.Fatal(err)
		}
		unsubs = append(unsubs, unsub)
	}
	if _, _, err := h.Subscribe(tenant); err != ErrTooManySubscribers {
		t.Fatalf("err = %v, want ErrTooManySubscribers", err)
	}
	if _, unsub, err := h.Subscribe(uuid.New()); err != nil {
		t.Fatalf("Puskesmas lain ikut terkena batas: %v", err)
	} else {
		unsub()
	}
	for _, unsub := range unsubs {
		unsub()
	}
}

// Banyak goroutine berlangganan, mengirim, dan berhenti bersamaan. Jalankan dengan -race.
func TestHubConcurrent(t *testing.T) {
	h := NewHub()
	tenant := uuid.New()
	var wg sync.WaitGroup
	for range 20 {
		wg.Add(2)
		go func() {
			defer wg.Done()
			events, unsub, err := h.Subscribe(tenant)
			if err != nil {
				return
			}
			for range 5 {
				select {
				case <-events:
				case <-time.After(10 * time.Millisecond):
				}
			}
			unsub()
		}()
		go func() {
			defer wg.Done()
			for range 50 {
				h.Publish(tenant, Event{Event: "VISIT_REGISTERED"})
			}
		}()
	}
	wg.Wait()
	if h.Count() != 0 {
		t.Fatalf("Count = %d, want 0", h.Count())
	}
}
