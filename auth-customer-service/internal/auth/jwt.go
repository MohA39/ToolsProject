// JWT tokens and password hashing
package auth

import (
	"errors"
	"strconv"
	"time"

	"github.com/golang-jwt/jwt/v5"

	"package-tracker/auth-customer-service/internal/identity"
)

// token contents: sub = user id, iss = issuer, exp = expiry, role = user/courier/admin
// (the other service only needs sub, iss and exp)
type claims struct {
	Role string `json:"role"`
	jwt.RegisteredClaims
}

type TokenManager struct {
	secret []byte
	issuer string
	ttl    time.Duration
}

func NewTokenManager(secret, issuer string, ttl time.Duration) *TokenManager {
	return &TokenManager{secret: []byte(secret), issuer: issuer, ttl: ttl}
}

// makes a new token
func (m *TokenManager) Issue(userID int64, role string) (string, time.Time, error) {
	now := time.Now().UTC()
	expiresAt := now.Add(m.ttl)
	c := claims{
		Role: role,
		RegisteredClaims: jwt.RegisteredClaims{
			Subject:   strconv.FormatInt(userID, 10),
			Issuer:    m.issuer,
			IssuedAt:  jwt.NewNumericDate(now),
			ExpiresAt: jwt.NewNumericDate(expiresAt),
		},
	}
	signed, err := jwt.NewWithClaims(jwt.SigningMethodHS256, c).SignedString(m.secret)
	if err != nil {
		return "", time.Time{}, err
	}
	return signed, expiresAt, nil
}

// checks the token and returns who it belongs to
func (m *TokenManager) Parse(tokenString string) (identity.Identity, error) {
	c := &claims{}
	token, err := jwt.ParseWithClaims(tokenString, c,
		func(*jwt.Token) (any, error) { return m.secret, nil },
		// only allow HS256
		jwt.WithValidMethods([]string{"HS256"}),
		jwt.WithIssuer(m.issuer),
		jwt.WithExpirationRequired(),
	)
	if err != nil {
		if errors.Is(err, jwt.ErrTokenExpired) {
			return identity.Identity{}, identity.ErrExpiredToken
		}
		return identity.Identity{}, identity.ErrInvalidToken
	}
	if !token.Valid || c.Role == "" {
		return identity.Identity{}, identity.ErrInvalidToken
	}
	id, err := strconv.ParseInt(c.Subject, 10, 64)
	if err != nil || id <= 0 {
		return identity.Identity{}, identity.ErrInvalidToken
	}
	return identity.Identity{UserID: id, Role: c.Role}, nil
}
