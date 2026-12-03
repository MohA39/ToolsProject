package auth

import (
	"errors"
	"strconv"
	"time"

	"github.com/golang-jwt/jwt/v5"
)

// Tokens are made by the identity service at login and checked by every service.
// sub is the user's ID and role is user, courier or admin, so the orders
// service knows who is calling without reading the users table.
type Claims struct {
	UserID int64
	Role   string
}

type tokenClaims struct {
	Role string `json:"role"`
	jwt.RegisteredClaims
}

func ValidRole(role string) bool {
	return role == "user" || role == "courier" || role == "admin"
}

func NewToken(userID int64, role, secret, issuer string, lifetime time.Duration) (string, error) {
	if userID <= 0 || !ValidRole(role) {
		return "", errors.New("token needs a user ID and a valid role")
	}
	now := time.Now()
	claims := tokenClaims{
		Role: role,
		RegisteredClaims: jwt.RegisteredClaims{
			Subject:   strconv.FormatInt(userID, 10),
			Issuer:    issuer,
			IssuedAt:  jwt.NewNumericDate(now),
			ExpiresAt: jwt.NewNumericDate(now.Add(lifetime)),
		},
	}
	return jwt.NewWithClaims(jwt.SigningMethodHS256, claims).SignedString([]byte(secret))
}

func Parse(tokenString, secret, issuer string) (Claims, error) {
	claims := &tokenClaims{}
	token, err := jwt.ParseWithClaims(tokenString, claims, func(token *jwt.Token) (any, error) {
		return []byte(secret), nil
	}, jwt.WithValidMethods([]string{"HS256"}), jwt.WithIssuer(issuer), jwt.WithExpirationRequired())
	if err != nil || !token.Valid {
		return Claims{}, errors.New("invalid token")
	}
	id, err := strconv.ParseInt(claims.Subject, 10, 64)
	if err != nil || id <= 0 {
		return Claims{}, errors.New("invalid subject")
	}
	if !ValidRole(claims.Role) {
		return Claims{}, errors.New("invalid role")
	}
	return Claims{UserID: id, Role: claims.Role}, nil
}
