package api

import (
	"context"
	"net/http"
	"time"
)

// routes of the customer service (features #1, #2, #4, #5, #6). It runs as its own
// program (cmd/customer-service, port 8081) but uses the same login check, JSON
// helpers and order model as the courier/admin routes
func (s *Server) CustomerRoutes(allowedOrigins []string) http.Handler {
	mux := http.NewServeMux()
	customer := func(h http.HandlerFunc) http.Handler { return s.authenticate(RequireRole("user")(h)) }
	mux.HandleFunc("POST /api/auth/register", s.register)
	mux.HandleFunc("POST /api/auth/login", s.login)
	mux.Handle("POST /api/orders", customer(s.createOrder))
	mux.Handle("GET /api/orders/my-orders", customer(s.myOrders))
	mux.Handle("POST /api/orders/{id}/cancel", customer(s.cancelOrder))
	// any logged in user, orderDetails checks who can see the order
	mux.Handle("GET /api/orders/{id}", s.authenticate(http.HandlerFunc(s.orderDetails)))
	mux.HandleFunc("GET /health", s.health)
	return CORS(allowedOrigins, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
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

// lets the Angular app (a different origin) call the API.
// the courier/admin service can use it too: api.CORS(origins, app.Routes())
func CORS(allowedOrigins []string, next http.Handler) http.Handler {
	allowed := map[string]bool{}
	for _, origin := range allowedOrigins {
		allowed[origin] = true
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		origin := r.Header.Get("Origin")
		if allowed[origin] {
			w.Header().Set("Access-Control-Allow-Origin", origin)
			w.Header().Add("Vary", "Origin")
		}
		// preflight: the browser asks first, without a token
		if r.Method == http.MethodOptions && r.Header.Get("Access-Control-Request-Method") != "" {
			if allowed[origin] {
				w.Header().Set("Access-Control-Allow-Methods", "GET, POST, PATCH, DELETE, OPTIONS")
				w.Header().Set("Access-Control-Allow-Headers", "Authorization, Content-Type")
				w.Header().Set("Access-Control-Max-Age", "600")
			}
			w.WriteHeader(http.StatusNoContent)
			return
		}
		next.ServeHTTP(w, r)
	})
}
