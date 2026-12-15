package token

import (
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"
)

func newManager(t *testing.T, secretChar string, ttl time.Duration) *Manager {
	t.Helper()
	m, err := NewManager(strings.Repeat(secretChar, MinSecretLength), ttl)
	if err != nil {
		t.Fatal(err)
	}
	return m
}

func TestNewManagerRejectsWeakSecret(t *testing.T) {
	for _, secret := range []string{"", strings.Repeat("a", MinSecretLength-1)} {
		if _, err := NewManager(secret, time.Hour); !errors.Is(err, ErrWeakSecret) {
			t.Fatalf("NewManager(%d byte) err = %v, want ErrWeakSecret", len(secret), err)
		}
	}
}

func TestIssueAndVerify(t *testing.T) {
	m := newManager(t, "a", time.Hour)
	userID, tenantID := uuid.New(), uuid.New()
	valid, _, err := m.Issue(userID, tenantID, "ADMIN")
	if err != nil {
		t.Fatal(err)
	}
	claims, err := m.Verify(valid)
	if err != nil {
		t.Fatalf("Verify token valid: %v", err)
	}
	if claims.Subject != userID.String() || claims.TenantID != tenantID.String() || claims.Role != "ADMIN" {
		t.Fatalf("claims tidak sesuai: %+v", claims)
	}

	expired, _, _ := newManager(t, "a", -time.Minute).Issue(userID, tenantID, "ADMIN")
	otherSecret, _, _ := newManager(t, "b", time.Hour).Issue(userID, tenantID, "ADMIN")
	unsigned, err := jwt.NewWithClaims(jwt.SigningMethodNone, claims).SignedString(jwt.UnsafeAllowNoneSignatureType)
	if err != nil {
		t.Fatal(err)
	}
	noExpiry := *claims
	noExpiry.ExpiresAt = nil
	withoutExp, err := jwt.NewWithClaims(jwt.SigningMethodHS256, noExpiry).SignedString(m.secret)
	if err != nil {
		t.Fatal(err)
	}

	for name, raw := range map[string]string{
		"kosong": "", "rusak": "abc.def.ghi", "kedaluwarsa": expired,
		"secret lain": otherSecret, "alg none": unsigned, "tanpa exp": withoutExp,
	} {
		if _, err := m.Verify(raw); !errors.Is(err, ErrInvalidToken) {
			t.Errorf("%s: err = %v, want ErrInvalidToken", name, err)
		}
	}
}
