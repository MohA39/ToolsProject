package auth

import (
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
)

func TestUserID(t *testing.T) {
	secret := "test-secret-with-at-least-32-characters"
	now := time.Now()
	tests := []struct {
		name   string
		method jwt.SigningMethod
		claims jwt.RegisteredClaims
		key    string
		ok     bool
	}{
		{"valid", jwt.SigningMethodHS256, jwt.RegisteredClaims{Subject: "2", Issuer: "tracker", ExpiresAt: jwt.NewNumericDate(now.Add(time.Hour))}, secret, true},
		{"expired", jwt.SigningMethodHS256, jwt.RegisteredClaims{Subject: "2", Issuer: "tracker", ExpiresAt: jwt.NewNumericDate(now.Add(-time.Hour))}, secret, false},
		{"missing expiry", jwt.SigningMethodHS256, jwt.RegisteredClaims{Subject: "2", Issuer: "tracker"}, secret, false},
		{"wrong issuer", jwt.SigningMethodHS256, jwt.RegisteredClaims{Subject: "2", Issuer: "other", ExpiresAt: jwt.NewNumericDate(now.Add(time.Hour))}, secret, false},
		{"wrong key", jwt.SigningMethodHS256, jwt.RegisteredClaims{Subject: "2", Issuer: "tracker", ExpiresAt: jwt.NewNumericDate(now.Add(time.Hour))}, "another-secret", false},
		{"wrong algorithm", jwt.SigningMethodHS512, jwt.RegisteredClaims{Subject: "2", Issuer: "tracker", ExpiresAt: jwt.NewNumericDate(now.Add(time.Hour))}, secret, false},
		{"invalid subject", jwt.SigningMethodHS256, jwt.RegisteredClaims{Subject: "courier", Issuer: "tracker", ExpiresAt: jwt.NewNumericDate(now.Add(time.Hour))}, secret, false},
		{"negative subject", jwt.SigningMethodHS256, jwt.RegisteredClaims{Subject: "-2", Issuer: "tracker", ExpiresAt: jwt.NewNumericDate(now.Add(time.Hour))}, secret, false},
		{"not yet valid", jwt.SigningMethodHS256, jwt.RegisteredClaims{Subject: "2", Issuer: "tracker", ExpiresAt: jwt.NewNumericDate(now.Add(time.Hour)), NotBefore: jwt.NewNumericDate(now.Add(time.Hour))}, secret, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			token, err := jwt.NewWithClaims(tt.method, tt.claims).SignedString([]byte(tt.key))
			if err != nil {
				t.Fatal(err)
			}
			id, err := UserID(token, secret, "tracker")
			if tt.ok && (err != nil || id != 2) {
				t.Fatalf("id=%d err=%v", id, err)
			}
			if !tt.ok && err == nil {
				t.Fatal("accepted invalid token")
			}
		})
	}
	if _, err := UserID("not-a-token", secret, "tracker"); err == nil {
		t.Fatal("accepted malformed token")
	}
}

func TestNewToken(t *testing.T) {
	secret := "test-secret-with-at-least-32-characters"
	token, err := NewToken(3, secret, "tracker", time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	id, err := UserID(token, secret, "tracker")
	if err != nil || id != 3 {
		t.Fatalf("id=%d err=%v", id, err)
	}
}
