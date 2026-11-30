package main

import (
	"context"
	"database/sql"
	"errors"
	"log"
	"net/http"
	"os"
	"os/signal"
	"time"

	"package-tracker/internal/api"
	"package-tracker/internal/cors"

	"github.com/go-sql-driver/mysql"
)

func main() {
	if err := run(); err != nil {
		log.Fatal(err)
	}
}

func run() error {
	secret := os.Getenv("JWT_SECRET")
	if len(secret) < 32 {
		return errors.New("JWT_SECRET must contain at least 32 characters")
	}
	internalKey := os.Getenv("INTERNAL_API_KEY")
	if len(internalKey) < 16 {
		return errors.New("INTERNAL_API_KEY must contain at least 16 characters (the same value as the identity service)")
	}
	dsn := os.Getenv("MYSQL_DSN")
	if dsn == "" {
		return errors.New("MYSQL_DSN is required")
	}
	config, err := mysql.ParseDSN(dsn)
	if err != nil {
		return errors.New("MYSQL_DSN is invalid")
	}
	config.ParseTime = true
	config.Loc = time.UTC
	config.Timeout = 5 * time.Second
	config.ReadTimeout = 10 * time.Second
	config.WriteTimeout = 10 * time.Second

	if config.Params == nil {
		config.Params = map[string]string{}
	}
	config.Params["time_zone"] = "'+00:00'"
	connector, err := mysql.NewConnector(config)
	if err != nil {
		return err
	}
	db := sql.OpenDB(connector)
	defer db.Close()
	db.SetMaxOpenConns(10)
	db.SetMaxIdleConns(5)
	db.SetConnMaxLifetime(3 * time.Minute)
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	err = db.PingContext(ctx)
	cancel()
	if err != nil {
		return err
	}
	// users live in the identity service, this service asks it over HTTP
	users := api.NewIdentityClient(env("IDENTITY_URL", "http://localhost:8081"), internalKey)
	app := &api.Server{DB: db, JWTSecret: secret, JWTIssuer: env("JWT_ISSUER", "package-tracker"), Users: users}
	origins := cors.Origins(env("CORS_ALLOWED_ORIGINS", "http://localhost:4200"))
	server := &http.Server{
		Addr: env("HTTP_ADDR", ":8080"), Handler: cors.Allow(origins, app.Routes()),
		ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 15 * time.Second,
		WriteTimeout: 15 * time.Second, IdleTimeout: 60 * time.Second,
	}
	stop, done := signal.NotifyContext(context.Background(), os.Interrupt)
	defer done()
	errorsCh := make(chan error, 1)
	go func() {
		log.Printf("listening on %s", server.Addr)
		errorsCh <- server.ListenAndServe()
	}()
	select {
	case err := <-errorsCh:
		if errors.Is(err, http.ErrServerClosed) {
			return nil
		}
		return err
	case <-stop.Done():
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		return server.Shutdown(ctx)
	}
}

func env(name, fallback string) string {
	if value := os.Getenv(name); value != "" {
		return value
	}
	return fallback
}
