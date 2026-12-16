package visit

import (
	"errors"
	"fmt"
	"math"
	"strings"
)

var (
	// ErrVitalSignOutOfRange menandakan nilai TTV di luar batas fisiologis, biasanya karena salah ketik.
	ErrVitalSignOutOfRange = errors.New("nilai TTV di luar batas fisiologis")
	// ErrEmptyChiefComplaint menandakan keluhan utama kosong atau hanya spasi.
	ErrEmptyChiefComplaint = errors.New("chief_complaint wajib diisi")
)

// newVitalSign membentuk VitalSign dari input perawat. Batasnya harus sama dengan CHECK pada
// migrations/003_init_visit_medical.sql, dan angka dibulatkan dulu sesuai presisi kolom database.
func newVitalSign(req CreateVitalSignRequest) (*VitalSign, error) {
	ttv := &VitalSign{
		ChiefComplaint: strings.TrimSpace(req.ChiefComplaint),
		SystolicBP:     req.SystolicBP,
		DiastolicBP:    req.DiastolicBP,
		TemperatureC:   math.Round(req.TemperatureC*10) / 10,
		WeightKg:       math.Round(req.WeightKg*100) / 100,
		HeightCm:       math.Round(req.HeightCm*100) / 100,
	}

	switch {
	case ttv.ChiefComplaint == "":
		return nil, ErrEmptyChiefComplaint
	case ttv.SystolicBP < 40 || ttv.SystolicBP > 300:
		return nil, fmt.Errorf("%w: systolic_bp harus 40 sampai 300 mmHg", ErrVitalSignOutOfRange)
	case ttv.DiastolicBP < 20 || ttv.DiastolicBP > 200:
		return nil, fmt.Errorf("%w: diastolic_bp harus 20 sampai 200 mmHg", ErrVitalSignOutOfRange)
	case ttv.TemperatureC < 30 || ttv.TemperatureC > 45:
		return nil, fmt.Errorf("%w: temperature_c harus 30 sampai 45 derajat Celsius", ErrVitalSignOutOfRange)
	case ttv.WeightKg <= 0 || ttv.WeightKg > 500:
		return nil, fmt.Errorf("%w: weight_kg harus lebih dari 0 sampai 500 kg", ErrVitalSignOutOfRange)
	case ttv.HeightCm <= 0 || ttv.HeightCm > 300:
		return nil, fmt.Errorf("%w: height_cm harus lebih dari 0 sampai 300 cm", ErrVitalSignOutOfRange)
	}
	return ttv, nil
}
