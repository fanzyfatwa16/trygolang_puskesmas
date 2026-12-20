package audit

import (
	"context"
	"errors"
	"testing"
)

func TestSanitize(t *testing.T) {
	got := sanitize(map[string]any{
		"password": "x", "access_token": "x", "Secret": "x", "anamnesis": "demam",
		"nik": "3201010101900001", "no_bpjs": "0001234567890", "queue_code": "A-001",
	})
	want := map[string]any{"nik_masked": "3201********0001", "no_bpjs_masked": "0001*****7890", "queue_code": "A-001"}
	if len(got) != len(want) {
		t.Fatalf("sanitize = %v, want %v", got, want)
	}
	for k, v := range want {
		if got[k] != v {
			t.Errorf("%s = %v, want %v", k, got[k], v)
		}
	}
}

func TestRecordRequiresActor(t *testing.T) {
	if err := Record(context.Background(), nil, Entry{Action: ActionLogin}); !errors.Is(err, ErrNoActor) {
		t.Fatalf("error = %v, want ErrNoActor", err)
	}
}
