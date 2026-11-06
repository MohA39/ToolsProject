// Package store defines what the handlers need from the database. The MySQL
// implementation lives in the mysqlstore sub-package; tests use in-memory fakes.
package store

import (
	"context"
	"errors"

	"package-tracker/auth-customer-service/internal/model"
)

var (
	ErrNotFound       = errors.New("not found")
	ErrDuplicateEmail = errors.New("email already registered")
	ErrNotCancellable = errors.New("order is no longer pending")
)

type UserStore interface {
	// Create inserts u and fills in u.ID and u.CreatedAt.
	// It returns ErrDuplicateEmail when the email is already taken.
	Create(ctx context.Context, u *model.User) error
	// GetByEmail returns ErrNotFound when no user has that email.
	GetByEmail(ctx context.Context, email string) (*model.User, error)
}

type OrderStore interface {
	// Create inserts o (status PENDING) and records the first history row.
	// It fills in o.ID, o.CreatedAt and o.UpdatedAt.
	Create(ctx context.Context, o *model.Order) error
	// ListByUser returns the user's orders, newest first.
	ListByUser(ctx context.Context, userID int64) ([]model.Order, error)
	// GetByID returns the order with its courier info, or ErrNotFound.
	GetByID(ctx context.Context, id int64) (*model.Order, error)
	// CancelPending atomically moves the user's order from PENDING to CANCELLED
	// and records it in the history. It returns ErrNotCancellable when the order
	// is not PENDING any more (for example a courier picked it up meanwhile).
	CancelPending(ctx context.Context, orderID, userID int64) error
}
