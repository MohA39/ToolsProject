package auth

import (
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
)

func TestParse(t *testing.T) {
	secret := "test-secret-with-at-least-32-characters"
	now := time.Now()
	claims := func(subject, issuer, role string, exp, nbf *jwt.NumericDate) tokenClaims {
		return tokenClaims{Role: role, RegisteredClaims: jwt.RegisteredClaims{Subject: subject, Issuer: issuer, ExpiresAt: exp, NotBefore: nbf}}
	}
	hour := jwt.NewNumericDate(now.Add(time.Hour))
	tests := []struct {
		name   string
		method jwt.SigningMethod
		claims tokenClaims
		key    string
		ok     bool
	}{
		{"valid", jwt.SigningMethodHS256, claims("2", "tracker", "courier", hour, nil), secret, true},
		{"expired", jwt.SigningMethodHS256, claims("2", "tracker", "courier", jwt.NewNumericDate(now.Add(-time.Hour)), nil), secret, false},
		{"missing expiry", jwt.SigningMethodHS256, claims("2", "tracker", "courier", nil, nil), secret, false},
		{"wrong issuer", jwt.SigningMethodHS256, claims("2", "other", "courier", hour, nil), secret, false},
		{"wrong key", jwt.SigningMethodHS256, claims("2", "tracker", "courier", hour, nil), "another-secret", false},
		{"wrong algorithm", jwt.SigningMethodHS512, claims("2", "tracker", "courier", hour, nil), secret, false},
		{"invalid subject", jwt.SigningMethodHS256, claims("courier", "tracker", "courier", hour, nil), secret, false},
		{"negative subject", jwt.SigningMethodHS256, claims("-2", "tracker", "courier", hour, nil), secret, false},
		{"not yet valid", jwt.SigningMethodHS256, claims("2", "tracker", "courier", hour, hour), secret, false},
		{"missing role", jwt.SigningMethodHS256, claims("2", "tracker", "", hour, nil), secret, false},
		{"unknown role", jwt.SigningMethodHS256, claims("2", "tracker", "superuser", hour, nil), secret, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			token, err := jwt.NewWithClaims(tt.method, tt.claims).SignedString([]byte(tt.key))
			if err != nil {
				t.Fatal(err)
			}
			got, err := Parse(token, secret, "tracker")
			if tt.ok && (err != nil || got.UserID != 2 || got.Role != "courier") {
				t.Fatalf("claims=%+v err=%v", got, err)
			}
			if !tt.ok && err == nil {
				t.Fatal("accepted invalid token")
			}
		})
	}
	if _, err := Parse("not-a-token", secret, "tracker"); err == nil {
		t.Fatal("accepted malformed token")
	}
}

func TestNewToken(t *testing.T) {
	secret := "test-secret-with-at-least-32-characters"
	token, err := NewToken(3, "admin", secret, "tracker", time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	got, err := Parse(token, secret, "tracker")
	if err != nil || got.UserID != 3 || got.Role != "admin" {
		t.Fatalf("claims=%+v err=%v", got, err)
	}
	if _, err := NewToken(3, "boss", secret, "tracker", time.Hour); err == nil {
		t.Fatal("made a token with an unknown role")
	}
	if _, err := NewToken(0, "user", secret, "tracker", time.Hour); err == nil {
		t.Fatal("made a token without a user ID")
	}
}
