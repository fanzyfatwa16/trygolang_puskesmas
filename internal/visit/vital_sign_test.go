package visit

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
)

func validTTV() CreateVitalSignRequest {
	return CreateVitalSignRequest{ChiefComplaint: "demam 3 hari", SystolicBP: 120, DiastolicBP: 80, TemperatureC: 36.5, WeightKg: 60.25, HeightCm: 165}
}

func TestNewVitalSignLimits(t *testing.T) {
	tests := []struct {
		name string
		edit func(*CreateVitalSignRequest)
		want error
	}{
		{"normal", func(*CreateVitalSignRequest) {}, nil},
		{"batas bawah", func(r *CreateVitalSignRequest) {
			r.SystolicBP, r.DiastolicBP, r.TemperatureC, r.WeightKg, r.HeightCm = 40, 20, 30, 0.01, 0.01
		}, nil},
		{"batas atas", func(r *CreateVitalSignRequest) {
			r.SystolicBP, r.DiastolicBP, r.TemperatureC, r.WeightKg, r.HeightCm = 300, 200, 45, 500, 300
		}, nil},
		{"keluhan spasi", func(r *CreateVitalSignRequest) { r.ChiefComplaint = "   " }, ErrEmptyChiefComplaint},
		{"suhu 65", func(r *CreateVitalSignRequest) { r.TemperatureC = 65 }, ErrVitalSignOutOfRange},
		{"suhu 29.9", func(r *CreateVitalSignRequest) { r.TemperatureC = 29.9 }, ErrVitalSignOutOfRange},
		{"sistolik -10", func(r *CreateVitalSignRequest) { r.SystolicBP = -10 }, ErrVitalSignOutOfRange},
		{"sistolik 301", func(r *CreateVitalSignRequest) { r.SystolicBP = 301 }, ErrVitalSignOutOfRange},
		{"diastolik 19", func(r *CreateVitalSignRequest) { r.DiastolicBP = 19 }, ErrVitalSignOutOfRange},
		{"berat dibulatkan jadi 0", func(r *CreateVitalSignRequest) { r.WeightKg = 0.001 }, ErrVitalSignOutOfRange},
		{"berat 501", func(r *CreateVitalSignRequest) { r.WeightKg = 501 }, ErrVitalSignOutOfRange},
		{"tinggi -1", func(r *CreateVitalSignRequest) { r.HeightCm = -1 }, ErrVitalSignOutOfRange},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			req := validTTV()
			tc.edit(&req)
			if _, err := newVitalSign(req); !errors.Is(err, tc.want) {
				t.Fatalf("error = %v, want %v", err, tc.want)
			}
		})
	}
}

// Alur lengkap lewat HTTP dengan PostgreSQL sungguhan pada schema sementara.
func TestVitalSignFlow(t *testing.T) {
	db := openTestDB(t)
	repo := NewGormRepository(db)
	v := seedVisits(t, db, 1)[0]
	if _, err := repo.RegisterVisitWithQueue(context.Background(), v); err != nil {
		t.Fatal(err)
	}
	svc := NewService(repo, fakeMaster{})
	path := "/api/v1/visits/" + v.ID.String()
	marshal := func(r CreateVitalSignRequest) string { b, _ := json.Marshal(r); return string(b) }
	tooHot := validTTV()
	tooHot.TemperatureC = 65

	steps := []struct {
		name, method, path, body string
		tenant                   uuid.UUID
		want                     int
		wantStatus               string
		wantTTV                  bool
	}{
		{"detail sebelum TTV", http.MethodGet, path, "", v.TenantID, http.StatusOK, StatusRegistered, false},
		{"ID bukan UUID", http.MethodGet, "/api/v1/visits/123", "", v.TenantID, http.StatusBadRequest, "", false},
		{"detail tenant lain", http.MethodGet, path, "", uuid.New(), http.StatusNotFound, "", false},
		{"TTV tenant lain", http.MethodPost, path + "/vital-signs", marshal(validTTV()), uuid.New(), http.StatusNotFound, "", false},
		{"kunjungan tidak ada", http.MethodPost, "/api/v1/visits/" + uuid.NewString() + "/vital-signs", marshal(validTTV()), v.TenantID, http.StatusNotFound, "", false},
		{"suhu 65", http.MethodPost, path + "/vital-signs", marshal(tooHot), v.TenantID, http.StatusBadRequest, "", false},
		{"field kosong", http.MethodPost, path + "/vital-signs", `{}`, v.TenantID, http.StatusBadRequest, "", false},
		{"masih REGISTERED", http.MethodGet, path, "", v.TenantID, http.StatusOK, StatusRegistered, false},
		{"TTV valid", http.MethodPost, path + "/vital-signs", marshal(validTTV()), v.TenantID, http.StatusCreated, StatusTTVDone, true},
		{"TTV kedua", http.MethodPost, path + "/vital-signs", marshal(validTTV()), v.TenantID, http.StatusConflict, "", false},
		{"detail sesudah TTV", http.MethodGet, path, "", v.TenantID, http.StatusOK, StatusTTVDone, true},
	}
	for _, s := range steps {
		w := sendTo(svc, s.tenant, s.method, s.path, s.body)
		if w.Code != s.want {
			t.Fatalf("%s: status = %d, want %d, body = %s", s.name, w.Code, s.want, w.Body.String())
		}
		if s.wantStatus == "" {
			continue
		}
		var got struct {
			Data VisitDetailResponse `json:"data"`
		}
		if err := json.Unmarshal(w.Body.Bytes(), &got); err != nil {
			t.Fatal(err)
		}
		if got.Data.Status != s.wantStatus || got.Data.QueueCode != "A-001" || (got.Data.VitalSigns != nil) != s.wantTTV {
			t.Fatalf("%s: data = %+v", s.name, got.Data)
		}
		if s.wantTTV && (got.Data.VitalSigns.TemperatureC != 36.5 || got.Data.VitalSigns.WeightKg != 60.25) {
			t.Fatalf("%s: nilai TTV berubah: %+v", s.name, got.Data.VitalSigns)
		}
	}
}

// Dua perawat menyimpan TTV bersamaan: hanya satu yang boleh berhasil.
func TestConcurrentVitalSign(t *testing.T) {
	db := openTestDB(t)
	repo := NewGormRepository(db)
	v := seedVisits(t, db, 1)[0]
	if _, err := repo.RegisterVisitWithQueue(context.Background(), v); err != nil {
		t.Fatal(err)
	}
	errs := make([]error, 10)
	var wg sync.WaitGroup
	for i := range errs {
		wg.Add(1)
		go func() {
			defer wg.Done()
			ttv, _ := newVitalSign(validTTV())
			ttv.ID, ttv.TenantID, ttv.VisitID, ttv.CreatedAt = uuid.New(), v.TenantID, v.ID, time.Now()
			_, errs[i] = repo.RecordVitalSign(context.Background(), ttv)
		}()
	}
	wg.Wait()
	success := 0
	for _, err := range errs {
		if err == nil {
			success++
		} else if !errors.Is(err, ErrVitalSignNotAllowed) {
			t.Errorf("error = %v, want ErrVitalSignNotAllowed", err)
		}
	}
	if success != 1 {
		t.Fatalf("TTV berhasil %d kali, want 1", success)
	}
}
