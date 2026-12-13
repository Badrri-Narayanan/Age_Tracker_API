package auth

import (
	"encoding/base64"
	"strings"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
)

const testSecret = "0123456789abcdef0123456789abcdef"

func TestHashPasswordIsOneWayAndVerifies(t *testing.T) {
	hash, err := HashPassword("correct horse")
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(hash, "correct horse") || !strings.HasPrefix(hash, "$2a$12$") {
		t.Fatalf("unexpected hash %q", hash)
	}
	if !CheckPassword(hash, "correct horse") || CheckPassword(hash, "wrong horse") {
		t.Fatal("password check gave the wrong answer")
	}
}

func TestHashPasswordRejectsBadLengths(t *testing.T) {
	for _, pw := range []string{"short", strings.Repeat("a", 73)} {
		if _, err := HashPassword(pw); err != ErrPasswordLength {
			t.Errorf("len %d: got %v", len(pw), err)
		}
	}
}

func TestNewCANIsTenDigits(t *testing.T) {
	seen := map[string]bool{}
	for i := 0; i < 1000; i++ {
		can, err := NewCAN()
		if err != nil || !IsValidCAN(can) {
			t.Fatalf("bad CAN %q (%v)", can, err)
		}
		seen[can] = true
	}
	if len(seen) < 999 {
		t.Fatalf("too many repeats: %d unique of 1000", len(seen))
	}
}

func TestTokenRoundTrip(t *testing.T) {
	m, _ := NewTokenManager(testSecret, time.Hour)
	token, _ := m.Issue("1234567890", "alice")
	can, err := m.Verify(token)
	if err != nil || can != "1234567890" {
		t.Fatalf("got %q, %v", can, err)
	}
}

func TestTokenRejections(t *testing.T) {
	m, _ := NewTokenManager(testSecret, time.Hour)
	other, _ := NewTokenManager("ffffffffffffffffffffffffffffffff", time.Hour)
	foreign, _ := other.Issue("1234567890", "alice")

	expired, _ := NewTokenManager(testSecret, time.Hour)
	expired.now = func() time.Time { return time.Now().Add(-2 * time.Hour) }
	stale, _ := expired.Issue("1234567890", "alice")

	unsigned, _ := jwt.NewWithClaims(jwt.SigningMethodNone, jwt.MapClaims{
		"sub": "1234567890", "iss": issuer, "exp": time.Now().Add(time.Hour).Unix(),
	}).SignedString(jwt.UnsafeAllowNoneSignatureType)

	good, _ := m.Issue("1234567890", "alice")
	parts := strings.Split(good, ".")
	tampered := parts[0] + "." + base64.RawURLEncoding.EncodeToString([]byte(`{"sub":"9999999999","iss":"age-tracker-api","exp":9999999999}`)) + "." + parts[2]

	cases := map[string]string{
		"other secret": foreign, "expired": stale, "alg none": unsigned, "tampered payload": tampered, "garbage": "abc",
	}
	for name, tok := range cases {
		if _, err := m.Verify(tok); err == nil {
			t.Errorf("%s: token accepted", name)
		}
	}
}

func TestShortSecretRefused(t *testing.T) {
	if _, err := NewTokenManager("too-short", time.Hour); err == nil {
		t.Fatal("short secret accepted")
	}
}
