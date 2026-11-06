// Package identity is the identity service: it owns the users table and
// handles registration and login. Other services get user details from its
// /internal endpoints instead of reading the users table themselves.
package identity

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"io"
	"log"
	"net/http"
	"time"

	"package-tracker/internal/cors"
)

type Server struct {
	DB          *sql.DB
	JWTSecret   string
	JWTIssuer   string
	InternalKey string // the orders service sends it to use /internal
}

func (s *Server) Routes(allowedOrigins []string) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("POST /api/auth/register", s.register)
	mux.HandleFunc("POST /api/auth/login", s.login)
	mux.HandleFunc("GET /health", s.health)
	// for the other services only, not for the browser
	mux.Handle("GET /internal/users/{id}", s.internalOnly(s.userByID))
	mux.Handle("GET /internal/couriers", s.internalOnly(s.activeCouriers))
	return cors.Allow(allowedOrigins, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
		defer cancel()
		mux.ServeHTTP(w, r.WithContext(ctx))
	}))
}

func (s *Server) health(w http.ResponseWriter, r *http.Request) {
	if err := s.DB.PingContext(r.Context()); err != nil {
		writeJSON(w, http.StatusServiceUnavailable, map[string]string{"error": "database is not reachable"})
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

// small JSON helpers, the same idea as in the orders service

type requestError struct {
	status  int
	message string
}

func (e requestError) Error() string { return e.message }

func badRequest(message string) error { return requestError{http.StatusBadRequest, message} }
func conflict(message string) error   { return requestError{http.StatusConflict, message} }

func writeError(w http.ResponseWriter, err error) {
	var requestErr requestError
	switch {
	case errors.As(err, &requestErr):
		writeJSON(w, requestErr.status, map[string]string{"error": requestErr.message})
	case errors.Is(err, sql.ErrNoRows):
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "user not found"})
	default:
		log.Printf("request failed: %v", err)
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "internal server error"})
	}
}

func writeJSON(w http.ResponseWriter, status int, data any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	if err := json.NewEncoder(w).Encode(data); err != nil {
		log.Printf("write response: %v", err)
	}
}

func decodeJSON(w http.ResponseWriter, r *http.Request, dst any) error {
	r.Body = http.MaxBytesReader(w, r.Body, 16*1024)
	decoder := json.NewDecoder(r.Body)
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(dst); err != nil {
		return badRequest("invalid JSON body or unknown field")
	}
	if err := decoder.Decode(&struct{}{}); err != io.EOF {
		return badRequest("body must contain one JSON object")
	}
	return nil
}
