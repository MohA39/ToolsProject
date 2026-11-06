package handler

import (
	"net/http"

	"package-tracker/auth-customer-service/internal/httpx"
	"package-tracker/auth-customer-service/internal/middleware"
	"package-tracker/auth-customer-service/internal/model"
)

// Routes wires every endpoint to its middleware and returns the root handler.
func (h *Handler) Routes(parser middleware.TokenParser, corsOrigins []string) http.Handler {
	authenticated := middleware.Authenticate(parser)
	customerOnly := middleware.RequireRole(model.RoleUser)
	wrap := func(f httpx.HandlerFunc) http.Handler { return httpx.Wrap(h.log, f) }

	mux := http.NewServeMux()

	// Public
	mux.Handle("POST /api/auth/register", wrap(h.Register))
	mux.Handle("POST /api/auth/login", wrap(h.Login))
	mux.Handle("GET /health", wrap(h.Health))

	// Customer ("user" role) only
	mux.Handle("POST /api/orders", authenticated(customerOnly(wrap(h.CreateOrder))))
	mux.Handle("GET /api/orders/my-orders", authenticated(customerOnly(wrap(h.MyOrders))))
	mux.Handle("POST /api/orders/{id}/cancel", authenticated(customerOnly(wrap(h.CancelOrder))))

	// Any signed-in user; GetOrder decides who may see which order.
	mux.Handle("GET /api/orders/{id}", authenticated(wrap(h.GetOrder)))

	// Everything else gets a JSON 404 instead of Go's plain-text one.
	mux.Handle("/", wrap(notFound))

	return middleware.Chain(mux,
		middleware.Recover(h.log),
		middleware.CORS(corsOrigins),
		middleware.RequestLog(h.log),
	)
}
