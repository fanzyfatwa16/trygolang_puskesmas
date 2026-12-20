package app

import (
	"GoLang/internal/contract"
	"GoLang/pkg/middleware"
	"bufio"
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
)

// stream membuka koneksi SSE dan mengirim setiap event "notification" ke channel.
func (s *services) stream(ctx context.Context, headers map[string]string) (status int, events <-chan map[string]any) {
	s.t.Helper()
	req, _ := http.NewRequestWithContext(ctx, http.MethodGet, s.notif.URL+"/api/v1/notifications/stream", nil)
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		s.t.Fatal(err)
	}
	if resp.StatusCode != http.StatusOK {
		resp.Body.Close()
		return resp.StatusCode, nil
	}
	if ct := resp.Header.Get("Content-Type"); !strings.HasPrefix(ct, "text/event-stream") {
		s.t.Fatalf("content-type = %s", ct)
	}
	out := make(chan map[string]any, 16)
	go func() {
		defer resp.Body.Close()
		defer close(out)
		scanner := bufio.NewScanner(resp.Body)
		name := ""
		for scanner.Scan() {
			line := scanner.Text()
			switch {
			case strings.HasPrefix(line, "event:"):
				name = strings.TrimSpace(strings.TrimPrefix(line, "event:"))
			case strings.HasPrefix(line, "data:") && name == "notification":
				var e map[string]any
				_ = json.Unmarshal([]byte(strings.TrimPrefix(line, "data:")), &e)
				out <- e
			}
		}
	}()
	return resp.StatusCode, out
}

func next(t *testing.T, events <-chan map[string]any) map[string]any {
	t.Helper()
	select {
	case e := <-events:
		return e
	case <-time.After(3 * time.Second):
		t.Fatal("event tidak datang dalam 3 detik")
		return nil
	}
}

// Alur satu pasien menghasilkan empat notifikasi berurutan, hanya untuk Puskesmas yang sama.
func TestNotificationFlow(t *testing.T) {
	s := startServices(t)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	loket, perawat, dokter := s.login("loket_menteng"), s.login("perawat_menteng"), s.login("dokter_menteng")

	if status, _ := s.stream(ctx, nil); status != http.StatusUnauthorized {
		t.Fatalf("tanpa token: status = %d, want 401", status)
	}
	if status, _ := s.stream(ctx, s.as(tenantMenteng, "ROLE_LAIN")); status != http.StatusForbidden {
		t.Fatalf("role tidak dikenal: status = %d, want 403", status)
	}
	// Header tenant yang berbeda dengan token tidak boleh dipakai untuk menyadap Puskesmas lain.
	sadap := s.login("perawat_menteng")
	sadap["X-Tenant-ID"] = tenantGambir
	if status, _ := s.stream(ctx, sadap); status != http.StatusForbidden {
		t.Fatalf("X-Tenant-ID beda: status = %d, want 403", status)
	}
	_, menteng := s.stream(ctx, s.login("apoteker_menteng"))
	_, gambir := s.stream(ctx, s.login("admin_gambir"))
	waitSubscribers(t, s, 2)

	doctor, patient := s.list("/api/v1/doctors", loket)[0], s.list("/api/v1/patients", loket)[0]
	v := s.want("daftar", 201, http.MethodPost, s.visit.URL+"/api/v1/visits", registerBody(patient, doctor), loket)
	id := v["id"].(string)
	s.want("TTV", 201, http.MethodPost, s.visit.URL+"/api/v1/visits/"+id+"/vital-signs", ttvBody, perawat)
	medical := s.medical.URL + "/api/v1/visits/" + id
	s.want("diagnosis", 201, http.MethodPost, medical+"/diagnoses", diagnosisBody(doctor.ID), dokter)
	s.want("resep", 201, http.MethodPost, medical+"/prescriptions", prescriptionBody(doctor.ID, goodItems), dokter)

	// Event dikirim di goroutine terpisah, jadi urutan kedatangan diperiksa per jenis, bukan per waktu.
	got := map[string]map[string]any{}
	for range 4 {
		e := next(t, menteng)
		got[e["event"].(string)] = e
	}
	for _, name := range []string{contract.EventVisitRegistered, contract.EventTTVDone, contract.EventVisitExamined, contract.EventMedicalRecordFinalized} {
		if got[name] == nil || got[name]["visit_id"] != id {
			t.Errorf("event %s = %v", name, got[name])
		}
	}
	if got[contract.EventVisitRegistered]["queue_code"] != "A-001" {
		t.Errorf("queue_code = %v, want A-001", got[contract.EventVisitRegistered]["queue_code"])
	}
	raw, _ := json.Marshal(got)
	for _, secret := range []string{patient.ID, "demam", "Paracetamol", "j00"} {
		if strings.Contains(string(raw), secret) {
			t.Errorf("notifikasi memuat data pasien %q", secret)
		}
	}
	select {
	case e := <-gambir:
		t.Fatalf("Puskesmas lain menerima notifikasi: %v", e)
	case <-time.After(300 * time.Millisecond):
	}

	// Koneksi yang ditutup client harus dilepas, tidak meninggalkan goroutine.
	cancel()
	waitSubscribers(t, s, 0)
}

// notification-svc mati: pendaftaran tetap berhasil dan tidak ikut lambat.
func TestNotificationServiceDown(t *testing.T) {
	s := startServices(t)
	loket := s.login("loket_menteng")
	doctor, patient := s.list("/api/v1/doctors", loket)[0], s.list("/api/v1/patients", loket)[0]
	s.stopNotifGRPC()

	start := time.Now()
	s.want("daftar saat notifikasi mati", 201, http.MethodPost, s.visit.URL+"/api/v1/visits", registerBody(patient, doctor), loket)
	if elapsed := time.Since(start); elapsed > time.Second {
		t.Fatalf("pendaftaran menunggu notification-svc selama %s", elapsed)
	}
}

// Hanya service internal dengan kunci yang benar dan event yang dikenal yang boleh mengirim notifikasi.
func TestNotificationGRPCRejectsBadEvents(t *testing.T) {
	s := startServices(t)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	_, events := s.stream(ctx, s.login("admin_menteng"))
	waitSubscribers(t, s, 1)

	notifier, err := newNotifier(s.cfg)
	if err != nil {
		t.Fatal(err)
	}
	asRole := func(role string) context.Context {
		return middleware.WithIdentity(context.Background(), middleware.Identity{UserID: "u", Role: role})
	}
	tenant := mustUUID(t, tenantMenteng)
	visitID := mustUUID(t, "00000000-0000-4000-8000-000000000009")
	notifier.Notify(asRole(middleware.RolePetugas), contract.Event{TenantID: tenant, Type: "HAPUS_SEMUA", Message: "x", VisitID: visitID})
	notifier.Notify(asRole(middleware.RoleApoteker), contract.Event{TenantID: tenant, Type: contract.EventTTVDone, Message: "x", VisitID: visitID})
	notifier.Notify(asRole(middleware.RolePetugas), contract.Event{TenantID: tenant, Type: contract.EventTTVDone, Message: strings.Repeat("x", 201), VisitID: visitID})
	cfg := s.cfg
	cfg.InternalKey = "kunci-salah-kunci-salah-kunci-salah-123"
	wrongKey, _ := newNotifier(cfg)
	wrongKey.Notify(asRole(middleware.RolePetugas), contract.Event{TenantID: tenant, Type: contract.EventTTVDone, Message: "x", VisitID: visitID})
	// Satu event sah sebagai penanda: hanya ini yang boleh sampai.
	notifier.Notify(asRole(middleware.RolePetugas), contract.Event{TenantID: tenant, Type: contract.EventTTVDone, Message: "sah", VisitID: visitID})

	if e := next(t, events); e["message"] != "sah" {
		t.Fatalf("event yang lolos = %v", e)
	}
	select {
	case e := <-events:
		t.Fatalf("event tidak sah ikut terkirim: %v", e)
	case <-time.After(300 * time.Millisecond):
	}
}

func waitSubscribers(t *testing.T, s *services, want int) {
	t.Helper()
	for range 100 {
		if s.hub.Count() == want {
			return
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatalf("koneksi terbuka = %d, want %d", s.hub.Count(), want)
}

func mustUUID(t *testing.T, raw string) uuid.UUID {
	t.Helper()
	id, err := uuid.Parse(raw)
	if err != nil {
		t.Fatal(err)
	}
	return id
}
