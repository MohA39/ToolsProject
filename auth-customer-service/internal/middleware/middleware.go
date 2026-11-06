// Package middleware has the cross-cutting HTTP pieces: authentication, role
// checks, CORS, panic recovery and request logging.
package middleware

import (
	"errors"
	"log/slog"
	"net/http"
	"runtime/debug"
	"strings"
	"time"

	"package-tracker/auth-customer-service/internal/httpx"
	"package-tracker/auth-customer-service/internal/identity"
)

// Middleware wraps a handler.
type Middleware func(http.Handler) http.Handler

// Chain applies mws so that the first one listed is the outermost.
func Chain(h http.Handler, mws ...Middleware) http.Handler {
	for i := len(mws) - 1; i >= 0; i-- {
		h = mws[i](h)
	}
	return h
}

// TokenParser verifies a bearer token and returns who it belongs to.
type TokenParser interface {
	Parse(token string) (identity.Identity, error)
}

// Authenticate requires "Authorization: Bearer <jwt>" and stores the caller's
// identity in the request context.
func Authenticate(parser TokenParser) Middleware {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			scheme, token, found := strings.Cut(r.Header.Get("Authorization"), " ")
			token = strings.TrimSpace(token)
			if !found || !strings.EqualFold(scheme, "Bearer") || token == "" {
				unauthorized(w, "UNAUTHORIZED", "Missing or malformed Authorization header. Expected: Bearer <token>.")
				return
			}
			id, err := parser.Parse(token)
			switch {
			case errors.Is(err, identity.ErrExpiredToken):
				unauthorized(w, "TOKEN_EXPIRED", "Your session has expired. Please log in again.")
				return
			case err != nil:
				unauthorized(w, "UNAUTHORIZED", "Invalid authentication token.")
				return
			}
			next.ServeHTTP(w, r.WithContext(identity.NewContext(r.Context(), id)))
		})
	}
}

func unauthorized(w http.ResponseWriter, code, message string) {
	w.Header().Set("WWW-Authenticate", `Bearer realm="package-tracker"`)
	httpx.Fail(w, http.StatusUnauthorized, code, message, nil)
}

// RequireRole allows the request through only when the authenticated caller has
// one of the given roles. It must run after Authenticate.
func RequireRole(roles ...string) Middleware {
	allowed := make(map[string]struct{}, len(roles))
	for _, r := range roles {
		allowed[r] = struct{}{}
	}
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			id, ok := identity.FromContext(r.Context())
			if !ok {
				unauthorized(w, "UNAUTHORIZED", "Authentication required.")
				return
			}
			if _, ok := allowed[id.Role]; !ok {
				httpx.Fail(w, http.StatusForbidden, "FORBIDDEN",
					"Your role ("+id.Role+") is not allowed to perform this action.", nil)
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}

// CORS lets the Angular frontend (a different origin) call this API.
func CORS(allowedOrigins []string) Middleware {
	allowed := make(map[string]struct{}, len(allowedOrigins))
	for _, o := range allowedOrigins {
		allowed[o] = struct{}{}
	}
	_, anyOrigin := allowed["*"]
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			origin := r.Header.Get("Origin")
			if origin != "" {
				w.Header().Add("Vary", "Origin")
				if _, ok := allowed[origin]; ok || anyOrigin {
					w.Header().Set("Access-Control-Allow-Origin", origin)
					w.Header().Set("Access-Control-Allow-Methods", "GET, POST, PATCH, DELETE, OPTIONS")
					w.Header().Set("Access-Control-Allow-Headers", "Authorization, Content-Type")
					w.Header().Set("Access-Control-Max-Age", "600")
				}
			}
			// Answer preflight requests here; they carry no token.
			if r.Method == http.MethodOptions && r.Header.Get("Access-Control-Request-Method") != "" {
				w.WriteHeader(http.StatusNoContent)
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}

// Recover turns a panic in any handler into a clean 500 instead of a dropped connection.
func Recover(log *slog.Logger) Middleware {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			defer func() {
				rec := recover()
				if rec == nil || rec == http.ErrAbortHandler {
					return
				}
				log.Error("panic recovered", "method", r.Method, "path", r.URL.Path,
					"panic", rec, "stack", string(debug.Stack()))
				httpx.Fail(w, http.StatusInternalServerError, "INTERNAL_ERROR", "Something went wrong on our side.", nil)
			}()
			next.ServeHTTP(w, r)
		})
	}
}

type statusRecorder struct {
	http.ResponseWriter
	status int
}

func (s *statusRecorder) WriteHeader(code int) {
	s.status = code
	s.ResponseWriter.WriteHeader(code)
}

// RequestLog logs one line per request: method, path, status and duration.
func RequestLog(log *slog.Logger) Middleware {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			start := time.Now()
			rec := &statusRecorder{ResponseWriter: w, status: http.StatusOK}
			next.ServeHTTP(rec, r)
			log.Info("request", "method", r.Method, "path", r.URL.Path,
				"status", rec.status, "duration", time.Since(start).Round(time.Millisecond))
		})
	}
}
