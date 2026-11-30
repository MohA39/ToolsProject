package api

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"io"
	"log"
	"net/http"
	"strconv"
	"strings"
	"time"

	"package-tracker/internal/auth"
)

type Server struct {
	DB        *sql.DB
	JWTSecret string
	JWTIssuer string
	Users     UserDirectory // the identity service, see users.go
}

type contextKey int

const userKey contextKey = 0

func currentUser(r *http.Request) User {
	user, _ := r.Context().Value(userKey).(User)
	return user
}

func (s *Server) Routes() http.Handler {
	mux := http.NewServeMux()
	customer := func(h http.HandlerFunc) http.Handler { return s.authenticate(RequireRole("user")(h)) }
	courier := func(h http.HandlerFunc) http.Handler { return s.authenticate(RequireRole("courier")(h)) }
	admin := func(h http.HandlerFunc) http.Handler { return s.authenticate(RequireRole("admin")(h)) }
	mux.Handle("POST /api/orders", customer(s.createOrder))
	mux.Handle("GET /api/orders/my-orders", customer(s.myOrders))
	mux.Handle("POST /api/orders/{id}/cancel", customer(s.cancelOrder))
	// any logged in user, orderDetails checks who can see the order
	mux.Handle("GET /api/orders/{id}", s.authenticate(http.HandlerFunc(s.orderDetails)))
	mux.HandleFunc("GET /health", s.health)
	mux.Handle("GET /api/courier/orders", courier(s.courierOrders))
	mux.Handle("PATCH /api/courier/orders/{id}/response", courier(s.respondToOrder))
	mux.Handle("PATCH /api/courier/orders/{id}/status", courier(s.courierStatus))
	mux.Handle("GET /api/admin/orders", admin(s.adminOrders))
	mux.Handle("PATCH /api/admin/orders/{id}/status", admin(s.adminStatus))
	mux.Handle("DELETE /api/admin/orders/{id}", admin(s.deleteOrder))
	mux.Handle("GET /api/admin/couriers", admin(s.listCouriers))
	mux.Handle("POST /api/admin/orders/{id}/assign", admin(s.assignOrder))
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
		defer cancel()
		mux.ServeHTTP(w, r.WithContext(ctx))
	})
}

func (s *Server) authenticate(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		parts := strings.Fields(r.Header.Get("Authorization"))
		if len(parts) != 2 || !strings.EqualFold(parts[0], "Bearer") {
			unauthorized(w)
			return
		}
		// the identity service put the user id and role in the token,
		// so this service doesn't read the users table
		claims, err := auth.Parse(parts[1], s.JWTSecret, s.JWTIssuer)
		if err != nil {
			unauthorized(w)
			return
		}
		user := User{ID: claims.UserID, Role: claims.Role}
		next.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), userKey, user)))
	})
}

func RequireRole(role string) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			user := currentUser(r)
			if user.ID == 0 {
				unauthorized(w)
				return
			}
			if user.Role != role {
				writeJSON(w, http.StatusForbidden, map[string]string{"error": "this role cannot access this endpoint"})
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}

func unauthorized(w http.ResponseWriter) {
	w.Header().Set("WWW-Authenticate", "Bearer")
	writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "a valid token is required"})
}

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
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "order not found"})
	case errors.Is(err, errIdentityUnavailable):
		log.Printf("request failed: %v", err)
		writeJSON(w, http.StatusServiceUnavailable, map[string]string{"error": "identity service unavailable"})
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

func orderID(r *http.Request) (int64, error) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || id <= 0 {
		return 0, badRequest("order ID must be a positive integer")
	}
	return id, nil
}

func (s *Server) health(w http.ResponseWriter, r *http.Request) {
	if err := s.DB.PingContext(r.Context()); err != nil {
		writeJSON(w, http.StatusServiceUnavailable, map[string]string{"error": "database is not reachable"})
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}
