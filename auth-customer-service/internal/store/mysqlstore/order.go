package mysqlstore

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"package-tracker/auth-customer-service/internal/model"
	"package-tracker/auth-customer-service/internal/store"
)

type OrderStore struct {
	db      *sql.DB
	timeout time.Duration
}

func NewOrderStore(db *sql.DB, timeout time.Duration) *OrderStore {
	return &OrderStore{db: db, timeout: timeout}
}

// Create inserts a new PENDING order. History rows are written only when the
// status changes (the team's order_status_history.previous_status is NOT NULL).
func (s *OrderStore) Create(ctx context.Context, o *model.Order) error {
	ctx, cancel := context.WithTimeout(ctx, s.timeout)
	defer cancel()

	now := time.Now().UTC().Truncate(time.Second)
	o.CreatedAt, o.UpdatedAt = now, now
	o.Status = model.StatusPending

	res, err := s.db.ExecContext(ctx, qInsertOrder,
		o.UserID, o.PickupLocation, o.DropoffLocation, o.PackageDetails,
		o.DeliveryTime.UTC(), o.Status, o.CreatedAt, o.UpdatedAt)
	if err != nil {
		return translate(err)
	}
	id, err := res.LastInsertId()
	if err != nil {
		return translate(err)
	}
	o.ID = id
	return nil
}

func (s *OrderStore) ListByUser(ctx context.Context, userID int64) ([]model.Order, error) {
	ctx, cancel := context.WithTimeout(ctx, s.timeout)
	defer cancel()

	rows, err := s.db.QueryContext(ctx, qOrdersByUser, userID)
	if err != nil {
		return nil, translate(err)
	}
	defer rows.Close()

	orders := []model.Order{}
	for rows.Next() {
		o, err := scanOrder(rows)
		if err != nil {
			return nil, translate(err)
		}
		orders = append(orders, *o)
	}
	if err := rows.Err(); err != nil {
		return nil, translate(err)
	}
	return orders, nil
}

func (s *OrderStore) GetByID(ctx context.Context, id int64) (*model.Order, error) {
	ctx, cancel := context.WithTimeout(ctx, s.timeout)
	defer cancel()

	o, err := scanOrder(s.db.QueryRowContext(ctx, qOrderByID, id))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, store.ErrNotFound
	}
	if err != nil {
		return nil, translate(err)
	}
	return o, nil
}

// CancelPending moves PENDING -> CANCELLED and logs it, atomically.
func (s *OrderStore) CancelPending(ctx context.Context, orderID, userID int64) error {
	ctx, cancel := context.WithTimeout(ctx, s.timeout)
	defer cancel()

	now := time.Now().UTC().Truncate(time.Second)

	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return translate(err)
	}
	defer tx.Rollback()

	res, err := tx.ExecContext(ctx, qCancelPending,
		model.StatusCancelled, now, orderID, userID, model.StatusPending)
	if err != nil {
		return translate(err)
	}
	changed, err := res.RowsAffected()
	if err != nil {
		return translate(err)
	}
	if changed == 0 {
		return store.ErrNotCancellable
	}
	if _, err := tx.ExecContext(ctx, qInsertHistory,
		orderID, model.StatusPending, model.StatusCancelled, userID, now); err != nil {
		return translate(err)
	}
	return translate(tx.Commit())
}

// scanner is satisfied by both *sql.Row and *sql.Rows.
type scanner interface {
	Scan(dest ...any) error
}

func scanOrder(sc scanner) (*model.Order, error) {
	var (
		o           model.Order
		courierID   sql.NullInt64
		courierName sql.NullString
		courierTel  sql.NullString
	)
	err := sc.Scan(&o.ID, &o.UserID, &courierID, &courierName, &courierTel,
		&o.PickupLocation, &o.DropoffLocation, &o.PackageDetails,
		&o.DeliveryTime, &o.Status, &o.CreatedAt, &o.UpdatedAt)
	if err != nil {
		return nil, err
	}
	if courierID.Valid {
		id := courierID.Int64
		o.CourierID = &id
		o.Courier = &model.CourierInfo{ID: id, Name: courierName.String, Phone: courierTel.String}
	}
	return &o, nil
}
