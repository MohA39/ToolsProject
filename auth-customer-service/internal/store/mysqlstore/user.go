package mysqlstore

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"github.com/go-sql-driver/mysql"

	"package-tracker/auth-customer-service/internal/model"
	"package-tracker/auth-customer-service/internal/store"
)

// mysqlDuplicateEntry is MySQL's error number for a violated UNIQUE constraint.
const mysqlDuplicateEntry = 1062

type UserStore struct {
	db      *sql.DB
	timeout time.Duration
}

func NewUserStore(db *sql.DB, timeout time.Duration) *UserStore {
	return &UserStore{db: db, timeout: timeout}
}

func (s *UserStore) Create(ctx context.Context, u *model.User) error {
	ctx, cancel := context.WithTimeout(ctx, s.timeout)
	defer cancel()

	u.CreatedAt = time.Now().UTC().Truncate(time.Second)
	res, err := s.db.ExecContext(ctx, qInsertUser,
		u.Name, u.Email, u.Phone, u.PasswordHash, u.Role, u.CreatedAt)
	if err != nil {
		var me *mysql.MySQLError
		if errors.As(err, &me) && me.Number == mysqlDuplicateEntry {
			return store.ErrDuplicateEmail
		}
		return translate(err)
	}
	id, err := res.LastInsertId()
	if err != nil {
		return translate(err)
	}
	u.ID = id
	return nil
}

func (s *UserStore) GetByEmail(ctx context.Context, email string) (*model.User, error) {
	ctx, cancel := context.WithTimeout(ctx, s.timeout)
	defer cancel()

	var (
		u      model.User
		hash   sql.NullString // NULL for accounts created without a password (the team's demo seed)
		active bool
	)
	err := s.db.QueryRowContext(ctx, qUserByEmail, email).Scan(
		&u.ID, &u.Name, &u.Email, &u.Phone, &hash, &u.Role, &active, &u.CreatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, store.ErrNotFound
	}
	if err != nil {
		return nil, translate(err)
	}
	u.PasswordHash = hash.String // "" when NULL; an empty hash never matches a password
	u.Disabled = !active
	return &u, nil
}
