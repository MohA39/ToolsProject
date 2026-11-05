// what the handlers need from the database (mysqlstore does it for real, tests use fakes)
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
	// saves the user and fills in the ID, ErrDuplicateEmail if the email exists
	Create(ctx context.Context, u *model.User) error
	// ErrNotFound if there is no such email
	GetByEmail(ctx context.Context, email string) (*model.User, error)
}

type OrderStore interface {
	// saves a new PENDING order and fills in the ID and times
	Create(ctx context.Context, o *model.Order) error
	// the user's orders, newest first
	ListByUser(ctx context.Context, userID int64) ([]model.Order, error)
	// order with courier info, or ErrNotFound
	GetByID(ctx context.Context, id int64) (*model.Order, error)
	// PENDING -> CANCELLED in one step and saves it in the history.
	// ErrNotCancellable if it isn't PENDING anymore.
	CancelPending(ctx context.Context, orderID, userID int64) error
}
