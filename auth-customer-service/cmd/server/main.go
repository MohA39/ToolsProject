// Command server runs the Auth & Customer microservice.
package main

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"package-tracker/auth-customer-service/internal/auth"
	"package-tracker/auth-customer-service/internal/config"
	"package-tracker/auth-customer-service/internal/handler"
	"package-tracker/auth-customer-service/internal/model"
	"package-tracker/auth-customer-service/internal/store"
	"package-tracker/auth-customer-service/internal/store/mysqlstore"
)

func main() {
	log := slog.New(slog.NewTextHandler(os.Stderr, nil))
	if err := run(log); err != nil {
		log.Error("server stopped", "error", err)
		os.Exit(1)
	}
}

func run(log *slog.Logger) error {
	config.LoadDotEnv(".env")
	cfg, err := config.Load()
	if err != nil {
		return err
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	db, err := mysqlstore.Connect(ctx, mysqlstore.Config{
		Host: cfg.DBHost, Port: cfg.DBPort, User: cfg.DBUser, Password: cfg.DBPassword, Name: cfg.DBName,
	}, log)
	if err != nil {
		return err
	}
	defer db.Close()
	log.Info("database ready", "host", cfg.DBHost, "name", cfg.DBName)

	users := mysqlstore.NewUserStore(db, cfg.DBTimeout)
	orders := mysqlstore.NewOrderStore(db, cfg.DBTimeout)
	hasher := auth.NewBcryptHasher()
	tokens := auth.NewTokenManager(cfg.JWTSecret, cfg.JWTIssuer, cfg.JWTTTL)

	if err := seedAdmin(ctx, cfg, users, hasher, log); err != nil {
		return err
	}

	h, err := handler.New(users, orders, hasher, tokens, log)
	if err != nil {
		return err
	}
	h.Ping = db.PingContext

	srv := &http.Server{
		Addr:              ":" + cfg.Port,
		Handler:           h.Routes(tokens, cfg.CORSOrigins),
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       15 * time.Second,
		WriteTimeout:      15 * time.Second,
		IdleTimeout:       60 * time.Second,
	}

	serverErr := make(chan error, 1)
	go func() {
		log.Info("auth-customer-service listening", "addr", srv.Addr)
		serverErr <- srv.ListenAndServe()
	}()

	select {
	case err := <-serverErr:
		return err
	case <-ctx.Done():
		log.Info("shutting down")
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		return srv.Shutdown(shutdownCtx)
	}
}

// seedAdmin creates the admin account from ADMIN_EMAIL / ADMIN_PASSWORD if it
// does not exist yet. Admins cannot register through the public API.
func seedAdmin(ctx context.Context, cfg config.Config, users store.UserStore,
	hasher handler.PasswordHasher, log *slog.Logger) error {

	if cfg.AdminEmail == "" || cfg.AdminPassword == "" {
		return nil
	}
	_, err := users.GetByEmail(ctx, cfg.AdminEmail)
	if err == nil {
		return nil // already there
	}
	if !errors.Is(err, store.ErrNotFound) {
		return err
	}
	hash, err := hasher.Hash(cfg.AdminPassword)
	if err != nil {
		return err
	}
	admin := &model.User{
		Name:         cfg.AdminName,
		Email:        cfg.AdminEmail,
		Phone:        cfg.AdminPhone,
		Role:         model.RoleAdmin,
		PasswordHash: hash,
	}
	if err := users.Create(ctx, admin); err != nil {
		return err
	}
	log.Info("admin account created", "email", cfg.AdminEmail)
	return nil
}
