// Package mysqlstore is the MySQL implementation of the store interfaces.
package mysqlstore

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"embed"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"strings"
	"time"

	"github.com/go-sql-driver/mysql"

	"package-tracker/auth-customer-service/internal/apperr"
)

//go:embed migrations/*.sql
var migrationFiles embed.FS

type Config struct {
	Host     string
	Port     string
	User     string
	Password string
	Name     string
}

func dsn(cfg Config, database string) string {
	c := mysql.NewConfig()
	c.User = cfg.User
	c.Passwd = cfg.Password
	c.Net = "tcp"
	c.Addr = net.JoinHostPort(cfg.Host, cfg.Port)
	c.DBName = database
	c.ParseTime = true // scan DATETIME into time.Time
	c.Loc = time.UTC   // read and write all times as UTC
	c.Timeout = 5 * time.Second
	c.Params = map[string]string{"charset": "utf8mb4"}
	return c.FormatDSN()
}

// Connect waits for MySQL to accept connections, creates the database if it
// does not exist, opens the connection pool and applies the schema.
func Connect(ctx context.Context, cfg Config, log *slog.Logger) (*sql.DB, error) {
	server, err := sql.Open("mysql", dsn(cfg, ""))
	if err != nil {
		return nil, err
	}
	defer server.Close()
	if err := waitReady(ctx, server, cfg, log); err != nil {
		return nil, err
	}
	create := "CREATE DATABASE IF NOT EXISTS `" + cfg.Name + "` CHARACTER SET utf8mb4 COLLATE utf8mb4_unicode_ci"
	if _, err := server.ExecContext(ctx, create); err != nil {
		return nil, fmt.Errorf("create database %q: %w", cfg.Name, err)
	}

	db, err := sql.Open("mysql", dsn(cfg, cfg.Name))
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(25)
	db.SetMaxIdleConns(10)
	db.SetConnMaxLifetime(5 * time.Minute)

	if err := db.PingContext(ctx); err != nil {
		db.Close()
		return nil, fmt.Errorf("connect to database %q: %w", cfg.Name, err)
	}
	if err := Migrate(ctx, db); err != nil {
		db.Close()
		return nil, err
	}
	return db, nil
}

// waitReady retries for about a minute, so the service can start while the
// MySQL container is still booting.
func waitReady(ctx context.Context, db *sql.DB, cfg Config, log *slog.Logger) error {
	const attempts = 30
	var lastErr error
	for i := 1; i <= attempts; i++ {
		pingCtx, cancel := context.WithTimeout(ctx, 3*time.Second)
		lastErr = db.PingContext(pingCtx)
		cancel()
		if lastErr == nil {
			return nil
		}
		// A wrong password will not fix itself by waiting, so stop right away.
		if isAccessDenied(lastErr) {
			return fmt.Errorf("MySQL at %s refused the login for user %q. Check DB_USER and DB_PASSWORD in .env. "+
				"If another MySQL is also running on this port, that is the one answering: %w",
				net.JoinHostPort(cfg.Host, cfg.Port), cfg.User, lastErr)
		}
		log.Warn("waiting for MySQL", "attempt", i, "of", attempts, "error", lastErr)
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(2 * time.Second):
		}
	}
	return fmt.Errorf("MySQL is not reachable (check DB_HOST/DB_PORT/DB_USER/DB_PASSWORD): %w", lastErr)
}

// Migrate runs every embedded .sql file in name order.
func Migrate(ctx context.Context, db *sql.DB) error {
	entries, err := migrationFiles.ReadDir("migrations")
	if err != nil {
		return err
	}
	for _, e := range entries {
		raw, err := migrationFiles.ReadFile("migrations/" + e.Name())
		if err != nil {
			return err
		}
		for _, stmt := range splitStatements(string(raw)) {
			if _, err := db.ExecContext(ctx, stmt); err != nil {
				return fmt.Errorf("migration %s: %w", e.Name(), err)
			}
		}
	}
	return nil
}

// splitStatements drops "--" comment lines and splits the script on ';'.
func splitStatements(script string) []string {
	var kept []string
	for _, line := range strings.Split(script, "\n") {
		if strings.HasPrefix(strings.TrimSpace(line), "--") {
			continue
		}
		kept = append(kept, line)
	}
	var out []string
	for _, stmt := range strings.Split(strings.Join(kept, "\n"), ";") {
		if stmt = strings.TrimSpace(stmt); stmt != "" {
			out = append(out, stmt)
		}
	}
	return out
}

// mysqlAccessDenied is MySQL's error number for a rejected login.
const mysqlAccessDenied = 1045

func isAccessDenied(err error) bool {
	var me *mysql.MySQLError
	return errors.As(err, &me) && me.Number == mysqlAccessDenied
}

// translate marks "cannot reach the database" failures so the HTTP layer can
// answer 503 instead of 500. Timeouts and cancellations pass through untouched.
func translate(err error) error {
	if err == nil {
		return nil
	}
	if errors.Is(err, context.DeadlineExceeded) || errors.Is(err, context.Canceled) {
		return err
	}
	var netErr net.Error
	if errors.Is(err, driver.ErrBadConn) || errors.Is(err, mysql.ErrInvalidConn) ||
		errors.Is(err, sql.ErrConnDone) || errors.As(err, &netErr) {
		return fmt.Errorf("%w: %v", apperr.ErrUnavailable, err)
	}
	return err
}
