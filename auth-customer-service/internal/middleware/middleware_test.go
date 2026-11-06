package middleware

import (
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"package-tracker/auth-customer-service/internal/identity"
)

type stubParser struct{}

func (stubParser) Parse(token string) (identity.Identity, error) {
	switch token {
	case "good-user":
		return identity.Identity{UserID: 7, Role: "user"}, nil
	case "good-courier":
		return identity.Identity{UserID: 8, Role: "courier"}, nil
	case "old":
		return identity.Identity{}, identity.ErrExpiredToken
	}
	return identity.Identity{}, identity.ErrInvalidToken
}

func ok(w http.ResponseWriter, r *http.Request) {
	id, _ := identity.FromContext(r.Context())
	_, _ = io.WriteString(w, id.Role)
}

func do(h http.Handler, authHeader string) *httptest.ResponseRecorder {
	req := httptest.NewRequest("GET", "/", nil)
	if authHeader != "" {
		req.Header.Set("Authorization", authHeader)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

func TestAuthenticate(t *testing.T) {
	h := Authenticate(stubParser{})(http.HandlerFunc(ok))
	tests := []struct {
		header string
		status int
		code   string
	}{
		{"", 401, "UNAUTHORIZED"},
		{"good-user", 401, "UNAUTHORIZED"},       // no scheme
		{"Bearer", 401, "UNAUTHORIZED"},          // no token
		{"Bearer   ", 401, "UNAUTHORIZED"},       // blank token
		{"Basic good-user", 401, "UNAUTHORIZED"}, // wrong scheme
		{"Bearer nonsense", 401, "UNAUTHORIZED"},
		{"Bearer old", 401, "TOKEN_EXPIRED"},
		{"Bearer good-user", 200, ""},
		{"bearer good-user", 200, ""}, // scheme is case-insensitive
	}
	for _, tc := range tests {
		rec := do(h, tc.header)
		if rec.Code != tc.status {
			t.Errorf("%q: status = %d, want %d", tc.header, rec.Code, tc.status)
		}
		if tc.code != "" && !strings.Contains(rec.Body.String(), `"code":"`+tc.code+`"`) {
			t.Errorf("%q: body %s does not contain code %s", tc.header, rec.Body.String(), tc.code)
		}
	}
	if rec := do(h, "Bearer good-user"); rec.Body.String() != "user" {
		t.Errorf("handler did not receive the identity, got %q", rec.Body.String())
	}
}

func TestRequireRole(t *testing.T) {
	h := Chain(http.HandlerFunc(ok), Authenticate(stubParser{}), RequireRole("user"))
	if rec := do(h, "Bearer good-user"); rec.Code != 200 {
		t.Errorf("user: %d", rec.Code)
	}
	rec := do(h, "Bearer good-courier")
	if rec.Code != 403 || !strings.Contains(rec.Body.String(), `"code":"FORBIDDEN"`) {
		t.Errorf("courier: %d %s", rec.Code, rec.Body.String())
	}
	if rec := do(h, ""); rec.Code != 401 {
		t.Errorf("no token: %d, want 401 (auth runs before the role check)", rec.Code)
	}
	// RequireRole without Authenticate in front must fail closed.
	if rec := do(RequireRole("user")(http.HandlerFunc(ok)), ""); rec.Code != 401 {
		t.Errorf("missing identity: %d, want 401", rec.Code)
	}
}

func TestChainOrder(t *testing.T) {
	var order []string
	mk := func(name string) Middleware {
		return func(next http.Handler) http.Handler {
			return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				order = append(order, name)
				next.ServeHTTP(w, r)
			})
		}
	}
	do(Chain(http.HandlerFunc(ok), mk("outer"), mk("inner")), "")
	if strings.Join(order, ",") != "outer,inner" {
		t.Errorf("order = %v", order)
	}
}

func TestRecoverTurnsPanicInto500(t *testing.T) {
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	h := Recover(log)(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { panic("boom") }))
	rec := do(h, "")
	if rec.Code != 500 || !strings.Contains(rec.Body.String(), `"code":"INTERNAL_ERROR"`) {
		t.Errorf("got %d %s", rec.Code, rec.Body.String())
	}
	if strings.Contains(rec.Body.String(), "boom") {
		t.Error("panic message leaked to the client")
	}
}
