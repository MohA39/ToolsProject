package identity

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func isBadRequest(err error) bool {
	var re requestError
	return errors.As(err, &re) && re.status == http.StatusBadRequest
}

func TestRegistrationRules(t *testing.T) {
	valid := func() registerRequest {
		return registerRequest{Name: "Sara Ahmed", Email: " Sara@Example.com ", Phone: "010 1234-5678", Password: "Passw0rd123"}
	}
	req := valid()
	if err := req.clean(); err != nil {
		t.Fatalf("valid input rejected: %v", err)
	}
	if req.Email != "sara@example.com" || req.Phone != "01012345678" || req.Role != "user" {
		t.Errorf("input not cleaned: %+v", req)
	}
	for name, change := range map[string]func(*registerRequest){
		"short name":       func(r *registerRequest) { r.Name = "S" },
		"bad email":        func(r *registerRequest) { r.Email = "sara.example.com" },
		"bad phone":        func(r *registerRequest) { r.Phone = "12ab" },
		"admin role":       func(r *registerRequest) { r.Role = "admin" },
		"short password":   func(r *registerRequest) { r.Password = "Ab1" },
		"no number":        func(r *registerRequest) { r.Password = "Password" },
		"no letter":        func(r *registerRequest) { r.Password = "12345678" },
		"73-byte password": func(r *registerRequest) { r.Password = strings.Repeat("a", 72) + "1" },
	} {
		req := valid()
		change(&req)
		if err := req.clean(); !isBadRequest(err) {
			t.Errorf("%s: err = %v, want a 400", name, err)
		}
	}
	courier := valid()
	courier.Role = "Courier"
	if err := courier.clean(); err != nil || courier.Role != "courier" {
		t.Errorf("courier sign-up: role %q, err %v", courier.Role, err)
	}
}

// there is no database here, so all of these must be refused before getting that far
func TestBadInputIsRejectedBeforeTheDatabase(t *testing.T) {
	s := &Server{JWTSecret: "unit-test-secret-at-least-32-characters", JWTIssuer: "tracker", InternalKey: "the-right-key"}
	routes := s.Routes(nil)
	for _, tt := range []struct{ method, path, body, key string }{
		{"POST", "/api/auth/register", `{"name":"Sara","is_admin":true}`, ""},
		{"POST", "/api/auth/register", `{"name":"S","email":"s@example.com","phone":"01012345678","password":"Passw0rd123"}`, ""},
		{"POST", "/api/auth/register", `{`, ""},
		{"POST", "/api/auth/login", `{"email":"","password":""}`, ""},
		{"POST", "/api/auth/login", `{"email":"a@b.co"}`, ""},
		{"GET", "/internal/users/abc", "", "the-right-key"},
	} {
		r := httptest.NewRequest(tt.method, tt.path, strings.NewReader(tt.body))
		if tt.key != "" {
			r.Header.Set("X-Internal-Key", tt.key)
		}
		w := httptest.NewRecorder()
		routes.ServeHTTP(w, r)
		if w.Code != http.StatusBadRequest || !strings.Contains(w.Body.String(), `"error"`) {
			t.Errorf("%s %s %s: got %d %s, want 400", tt.method, tt.path, tt.body, w.Code, w.Body)
		}
	}
}

func TestInternalEndpointsNeedTheKey(t *testing.T) {
	for _, configured := range []string{"the-right-key", ""} {
		routes := (&Server{InternalKey: configured}).Routes(nil)
		for _, path := range []string{"/internal/users/2", "/internal/couriers"} {
			for _, key := range []string{"", "a-wrong-key"} {
				r := httptest.NewRequest("GET", path, nil)
				if key != "" {
					r.Header.Set("X-Internal-Key", key)
				}
				w := httptest.NewRecorder()
				routes.ServeHTTP(w, r)
				if w.Code != http.StatusUnauthorized {
					t.Errorf("%s with key %q (configured %q): got %d, want 401", path, key, configured, w.Code)
				}
			}
		}
	}
}
