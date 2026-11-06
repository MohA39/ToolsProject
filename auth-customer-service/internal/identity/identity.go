// Package identity describes who is making a request. It has no third-party
// dependencies so every other package can use it.
package identity

import (
	"context"
	"errors"
)

// Identity is what we know about the caller after the JWT has been verified.
type Identity struct {
	UserID int64
	Role   string
}

var (
	ErrInvalidToken = errors.New("invalid token")
	ErrExpiredToken = errors.New("token expired")
)

type ctxKey struct{}

// NewContext returns a copy of ctx that carries id.
func NewContext(ctx context.Context, id Identity) context.Context {
	return context.WithValue(ctx, ctxKey{}, id)
}

// FromContext returns the caller's identity, if the auth middleware set one.
func FromContext(ctx context.Context) (Identity, bool) {
	id, ok := ctx.Value(ctxKey{}).(Identity)
	return id, ok
}
