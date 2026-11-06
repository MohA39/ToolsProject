package auth

import (
	"encoding/base64"
	"encoding/json"
	"errors"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"

	"package-tracker/auth-customer-service/internal/identity"
)

const (
	testSecret = "unit-test-secret-at-least-32-characters-long"
	testIssuer = "package-tracker"
)

func newManager(ttl time.Duration) *TokenManager { return NewTokenManager(testSecret, testIssuer, ttl) }

func TestTokenRoundTrip(t *testing.T) {
	m := newManager(time.Hour)
	token, expiresAt, err := m.Issue(42, "courier")
	if err != nil {
		t.Fatal(err)
	}
	if !expiresAt.After(time.Now()) {
		t.Errorf("expiresAt = %v, should be in the future", expiresAt)
	}
	id, err := m.Parse(token)
	if err != nil {
		t.Fatal(err)
	}
	if id.UserID != 42 || id.Role != "courier" {
		t.Errorf("identity = %+v", id)
	}
}

func TestExpiredToken(t *testing.T) {
	m := newManager(-time.Minute) // already expired when issued
	token, _, err := m.Issue(1, "user")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := m.Parse(token); !errors.Is(err, identity.ErrExpiredToken) {
		t.Errorf("err = %v, want ErrExpiredToken", err)
	}
}

func TestTamperedAndForeignTokensAreRejected(t *testing.T) {
	m := newManager(time.Hour)
	token, _, _ := m.Issue(1, "user")

	// Re-sign check: a token signed with a different secret.
	other, _, _ := NewTokenManager("a-completely-different-secret-of-32-chars", testIssuer, time.Hour).Issue(1, "admin")

	// A token from a different issuer, even with the right secret.
	foreignIssuer, _, _ := NewTokenManager(testSecret, "someone-else", time.Hour).Issue(1, "admin")

	// Swap the payload (user 1 -> admin 99) but keep the old signature.
	parts := strings.Split(token, ".")
	forgedPayload := `{"sub":"99","iss":"` + testIssuer + `","role":"admin","exp":4102444800}`
	forged := base64.RawURLEncoding.EncodeToString([]byte(forgedPayload))
	tampered := parts[0] + "." + forged + "." + parts[2]

	// "alg: none" token with no signature at all.
	header := base64.RawURLEncoding.EncodeToString([]byte(`{"alg":"none","typ":"JWT"}`))
	none := header + "." + forged + "."

	for name, tok := range map[string]string{
		"different secret": other,
		"different issuer": foreignIssuer,
		"tampered payload": tampered,
		"alg none":         none,
		"garbage":          "not.a.jwt",
		"empty":            "",
	} {
		if _, err := m.Parse(tok); !errors.Is(err, identity.ErrInvalidToken) {
			t.Errorf("%s: err = %v, want ErrInvalidToken", name, err)
		}
	}
}

// TestTokenFollowsTheTeamContract checks the exact claims the courier/admin
// service needs: sub = numeric user ID as a string, iss = JWT_ISSUER, exp set.
func TestTokenFollowsTheTeamContract(t *testing.T) {
	token, _, err := newManager(time.Hour).Issue(7, "user")
	if err != nil {
		t.Fatal(err)
	}
	parts := strings.Split(token, ".")
	if len(parts) != 3 {
		t.Fatalf("token has %d parts", len(parts))
	}
	raw, err := base64.RawURLEncoding.DecodeString(parts[1])
	if err != nil {
		t.Fatal(err)
	}
	var payload map[string]any
	if err := json.Unmarshal(raw, &payload); err != nil {
		t.Fatal(err)
	}
	if payload["sub"] != "7" {
		t.Errorf(`sub = %v (%T), want the string "7"`, payload["sub"], payload["sub"])
	}
	if payload["iss"] != testIssuer {
		t.Errorf("iss = %v, want %q", payload["iss"], testIssuer)
	}
	if payload["role"] != "user" {
		t.Errorf("role = %v", payload["role"])
	}
	if _, ok := payload["exp"]; !ok {
		t.Error("exp is missing")
	}

	// Same checks as the other service's auth.UserID (ToolsProject/internal/auth/token.go).
	other := &jwt.RegisteredClaims{}
	parsed, err := jwt.ParseWithClaims(token, other,
		func(*jwt.Token) (any, error) { return []byte(testSecret), nil },
		jwt.WithValidMethods([]string{"HS256"}), jwt.WithIssuer(testIssuer), jwt.WithExpirationRequired())
	if err != nil || !parsed.Valid {
		t.Fatalf("the other service would reject our token: %v", err)
	}
	if id, err := strconv.ParseInt(other.Subject, 10, 64); err != nil || id != 7 {
		t.Errorf("subject = %q, want 7", other.Subject)
	}
}

func TestTokensWithoutRequiredClaimsAreRejected(t *testing.T) {
	m := newManager(time.Hour)
	sign := func(c jwt.Claims) string {
		s, err := jwt.NewWithClaims(jwt.SigningMethodHS256, c).SignedString([]byte(testSecret))
		if err != nil {
			t.Fatal(err)
		}
		return s
	}
	exp := jwt.NewNumericDate(time.Now().Add(time.Hour))
	for name, c := range map[string]jwt.Claims{
		"no subject": claims{Role: "user", RegisteredClaims: jwt.RegisteredClaims{Issuer: testIssuer, ExpiresAt: exp}},
		"non-numeric subject": claims{Role: "user", RegisteredClaims: jwt.RegisteredClaims{
			Subject: "abc", Issuer: testIssuer, ExpiresAt: exp}},
		"zero subject": claims{Role: "user", RegisteredClaims: jwt.RegisteredClaims{
			Subject: "0", Issuer: testIssuer, ExpiresAt: exp}},
		"no role": claims{RegisteredClaims: jwt.RegisteredClaims{Subject: "1", Issuer: testIssuer, ExpiresAt: exp}},
		"no expiry": claims{Role: "user", RegisteredClaims: jwt.RegisteredClaims{
			Subject: "1", Issuer: testIssuer}},
	} {
		if _, err := m.Parse(sign(c)); !errors.Is(err, identity.ErrInvalidToken) {
			t.Errorf("%s: err = %v, want ErrInvalidToken", name, err)
		}
	}
}

func TestBcryptHasher(t *testing.T) {
	h := NewBcryptHasher()
	hash, err := h.Hash("Passw0rd123")
	if err != nil {
		t.Fatal(err)
	}
	if hash == "Passw0rd123" || !strings.HasPrefix(hash, "$2") {
		t.Errorf("password does not look bcrypt-hashed: %q", hash)
	}
	if !h.Compare(hash, "Passw0rd123") {
		t.Error("correct password rejected")
	}
	if h.Compare(hash, "passw0rd123") || h.Compare("not-a-hash", "Passw0rd123") {
		t.Error("wrong password or invalid hash accepted")
	}
	if h.Compare("", "Passw0rd123") {
		t.Error("an empty hash (account without a password) must never match")
	}
	again, _ := h.Hash("Passw0rd123")
	if again == hash {
		t.Error("hashes must be salted")
	}
}
