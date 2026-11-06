package handler

import (
	"context"
	"fmt"
	"strings"
	"sync"
	"time"

	"package-tracker/auth-customer-service/internal/identity"
	"package-tracker/auth-customer-service/internal/model"
	"package-tracker/auth-customer-service/internal/store"
)

// fakeHasher is not secure; it only lets tests run without bcrypt.
type fakeHasher struct{}

func (fakeHasher) Hash(pw string) (string, error) { return "hashed:" + pw, nil }
func (fakeHasher) Compare(hash, pw string) bool   { return hash == "hashed:"+pw }

// fakeTokens issues "t:<id>:<role>" tokens; the literal token "expired" is expired.
type fakeTokens struct{}

func (fakeTokens) Issue(id int64, role string) (string, time.Time, error) {
	return fmt.Sprintf("t:%d:%s", id, role), time.Date(2030, 1, 1, 0, 0, 0, 0, time.UTC), nil
}

func (fakeTokens) Parse(token string) (identity.Identity, error) {
	if token == "expired" {
		return identity.Identity{}, identity.ErrExpiredToken
	}
	parts := strings.Split(token, ":")
	if len(parts) != 3 || parts[0] != "t" {
		return identity.Identity{}, identity.ErrInvalidToken
	}
	var id int64
	if _, err := fmt.Sscanf(parts[1], "%d", &id); err != nil {
		return identity.Identity{}, identity.ErrInvalidToken
	}
	return identity.Identity{UserID: id, Role: parts[2]}, nil
}

type fakeUsers struct {
	mu     sync.Mutex
	byMail map[string]model.User
	nextID int64
	err    error // returned by every call when set
}

func newFakeUsers() *fakeUsers { return &fakeUsers{byMail: map[string]model.User{}} }

func (f *fakeUsers) Create(_ context.Context, u *model.User) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.err != nil {
		return f.err
	}
	if _, taken := f.byMail[u.Email]; taken {
		return store.ErrDuplicateEmail
	}
	f.nextID++
	u.ID = f.nextID
	u.CreatedAt = time.Date(2026, 11, 4, 12, 0, 0, 0, time.UTC)
	f.byMail[u.Email] = *u
	return nil
}

func (f *fakeUsers) GetByEmail(_ context.Context, email string) (*model.User, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.err != nil {
		return nil, f.err
	}
	u, ok := f.byMail[email]
	if !ok {
		return nil, store.ErrNotFound
	}
	return &u, nil
}

type fakeOrders struct {
	mu     sync.Mutex
	orders map[int64]model.Order
	nextID int64
	err    error
}

func newFakeOrders() *fakeOrders { return &fakeOrders{orders: map[int64]model.Order{}} }

// put stores an order directly, e.g. to set up a courier assignment.
func (f *fakeOrders) put(o model.Order) int64 {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.nextID++
	o.ID = f.nextID
	f.orders[o.ID] = o
	return o.ID
}

func (f *fakeOrders) status(id int64) string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.orders[id].Status
}

func (f *fakeOrders) Create(_ context.Context, o *model.Order) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.err != nil {
		return f.err
	}
	f.nextID++
	o.ID = f.nextID
	o.CreatedAt = time.Date(2026, 11, 4, 12, 0, 0, 0, time.UTC)
	o.UpdatedAt = o.CreatedAt
	f.orders[o.ID] = *o
	return nil
}

func (f *fakeOrders) ListByUser(_ context.Context, userID int64) ([]model.Order, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.err != nil {
		return nil, f.err
	}
	var out []model.Order
	for id := f.nextID; id >= 1; id-- { // newest first
		if o, ok := f.orders[id]; ok && o.UserID == userID {
			out = append(out, o)
		}
	}
	return out, nil
}

func (f *fakeOrders) GetByID(_ context.Context, id int64) (*model.Order, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.err != nil {
		return nil, f.err
	}
	o, ok := f.orders[id]
	if !ok {
		return nil, store.ErrNotFound
	}
	return &o, nil
}

func (f *fakeOrders) CancelPending(_ context.Context, orderID, userID int64) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.err != nil {
		return f.err
	}
	o, ok := f.orders[orderID]
	if !ok || o.UserID != userID || o.Status != model.StatusPending {
		return store.ErrNotCancellable
	}
	o.Status = model.StatusCancelled
	f.orders[orderID] = o
	return nil
}
