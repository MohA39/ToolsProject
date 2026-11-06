// the http endpoints
package handler

import (
	"context"
	"fmt"
	"log/slog"
	"net/http"
	"time"

	"package-tracker/auth-customer-service/internal/apperr"
	"package-tracker/auth-customer-service/internal/httpx"
	"package-tracker/auth-customer-service/internal/identity"
	"package-tracker/auth-customer-service/internal/store"
)

// bcrypt in the real app
type PasswordHasher interface {
	Hash(password string) (string, error)
	Compare(hash, password string) bool
}

// JWT in the real app
type TokenIssuer interface {
	Issue(userID int64, role string) (token string, expiresAt time.Time, err error)
}

type Handler struct {
	users  store.UserStore
	orders store.OrderStore
	hasher PasswordHasher
	tokens TokenIssuer
	log    *slog.Logger
	now    func() time.Time

	// used when the email doesn't exist so the response takes the same time
	dummyHash string

	// used by /health
	Ping func(ctx context.Context) error
}

func New(users store.UserStore, orders store.OrderStore, hasher PasswordHasher,
	tokens TokenIssuer, log *slog.Logger) (*Handler, error) {

	dummy, err := hasher.Hash("not-a-real-password-1")
	if err != nil {
		return nil, fmt.Errorf("prepare password hasher: %w", err)
	}
	return &Handler{
		users:     users,
		orders:    orders,
		hasher:    hasher,
		tokens:    tokens,
		log:       log,
		now:       time.Now,
		dummyHash: dummy,
	}, nil
}

func (h *Handler) caller(r *http.Request) (identity.Identity, error) {
	id, ok := identity.FromContext(r.Context())
	if !ok {
		return identity.Identity{}, apperr.Unauthorized("UNAUTHORIZED", "Authentication required.")
	}
	return id, nil
}

// checks the service and database are up
func (h *Handler) Health(w http.ResponseWriter, r *http.Request) error {
	if h.Ping != nil {
		ctx, cancel := context.WithTimeout(r.Context(), 3*time.Second)
		defer cancel()
		if err := h.Ping(ctx); err != nil {
			return fmt.Errorf("%w: %v", apperr.ErrUnavailable, err)
		}
	}
	httpx.OK(w, http.StatusOK, map[string]string{"status": "ok", "service": "auth-customer-service"})
	return nil
}

func notFound(w http.ResponseWriter, r *http.Request) error {
	return apperr.NotFound("NOT_FOUND", "Route not found.")
}
