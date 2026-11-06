package api

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"package-tracker/internal/auth"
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

func TestOrderRules(t *testing.T) {
	now := time.Date(2026, 11, 7, 12, 0, 0, 0, time.UTC)
	valid := func() orderRequest {
		return orderRequest{PickupLocation: " 12 Tahrir Sq ", DropoffLocation: "45 Nile Corniche",
			PackageDetails: "Small box", DeliveryTime: "2026-11-10T16:30:00+02:00"}
	}
	req := valid()
	got, err := req.clean(now)
	if err != nil {
		t.Fatal(err)
	}
	if !got.Equal(time.Date(2026, 11, 10, 14, 30, 0, 0, time.UTC)) || got.Location() != time.UTC {
		t.Errorf("delivery time = %v, want 14:30 UTC", got)
	}
	if req.PickupLocation != "12 Tahrir Sq" {
		t.Errorf("pickup not trimmed: %q", req.PickupLocation)
	}
	for name, change := range map[string]func(*orderRequest){
		"short pickup":    func(r *orderRequest) { r.PickupLocation = "ab" },
		"missing dropoff": func(r *orderRequest) { r.DropoffLocation = "" },
		"long details":    func(r *orderRequest) { r.PackageDetails = strings.Repeat("x", 501) },
		"no timezone":     func(r *orderRequest) { r.DeliveryTime = "2026-11-10T14:30:00" },
		"not a date":      func(r *orderRequest) { r.DeliveryTime = "tomorrow" },
		"in the past":     func(r *orderRequest) { r.DeliveryTime = "2026-11-07T11:59:59Z" },
	} {
		req := valid()
		change(&req)
		if _, err := req.clean(now); !isBadRequest(err) {
			t.Errorf("%s: err = %v, want a 400", name, err)
		}
	}
}

func TestCanView(t *testing.T) {
	courier := int64(2)
	order := Order{UserID: 4, CourierID: &courier}
	for _, tt := range []struct {
		name string
		user User
		want bool
	}{
		{"owner", User{4, "user"}, true},
		{"other customer", User{6, "user"}, false},
		{"assigned courier", User{2, "courier"}, true},
		{"other courier", User{3, "courier"}, false},
		{"admin", User{1, "admin"}, true},
	} {
		if canView(tt.user, order) != tt.want {
			t.Errorf("%s: canView = %v", tt.name, !tt.want)
		}
	}
	if canView(User{3, "courier"}, Order{UserID: 4}) {
		t.Error("a courier can see an order nobody assigned to them")
	}
}

// there is no database here, so all of these must be refused before getting that far
func TestCustomerRoutesNeedALogin(t *testing.T) {
	s := &Server{JWTSecret: "unit-test-secret-at-least-32-characters", JWTIssuer: "tracker"}
	routes := s.CustomerRoutes([]string{"http://localhost:4200"})
	otherSecret, err := auth.NewToken(4, "a-completely-different-secret-of-32-chars", "tracker", time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	for _, endpoint := range [][2]string{
		{"POST", "/api/orders"}, {"GET", "/api/orders/my-orders"}, {"GET", "/api/orders/1"}, {"POST", "/api/orders/1/cancel"},
	} {
		for _, header := range []string{"", "Bearer nonsense", "Bearer " + otherSecret, "Basic abc"} {
			r := httptest.NewRequest(endpoint[0], endpoint[1], nil)
			if header != "" {
				r.Header.Set("Authorization", header)
			}
			w := httptest.NewRecorder()
			routes.ServeHTTP(w, r)
			if w.Code != http.StatusUnauthorized {
				t.Errorf("%s %s with %q: got %d, want 401", endpoint[0], endpoint[1], header, w.Code)
			}
		}
	}
}

func TestBadInputIsRejectedBeforeTheDatabase(t *testing.T) {
	s := &Server{JWTSecret: "unit-test-secret-at-least-32-characters", JWTIssuer: "tracker"}
	routes := s.CustomerRoutes(nil)
	for _, tt := range []struct{ path, body string }{
		{"/api/auth/register", `{"name":"Sara","is_admin":true}`},
		{"/api/auth/register", `{"name":"S","email":"s@example.com","phone":"01012345678","password":"Passw0rd123"}`},
		{"/api/auth/register", `{`},
		{"/api/auth/login", `{"email":"","password":""}`},
		{"/api/auth/login", `{"email":"a@b.co"}`},
	} {
		w := httptest.NewRecorder()
		routes.ServeHTTP(w, httptest.NewRequest("POST", tt.path, strings.NewReader(tt.body)))
		if w.Code != http.StatusBadRequest || !strings.Contains(w.Body.String(), `"error"`) {
			t.Errorf("%s %s: got %d %s, want 400", tt.path, tt.body, w.Code, w.Body)
		}
	}
}

func TestCORS(t *testing.T) {
	h := CORS([]string{"http://localhost:4200"}, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusTeapot)
	}))
	preflight := httptest.NewRequest("OPTIONS", "/api/orders", nil)
	preflight.Header.Set("Origin", "http://localhost:4200")
	preflight.Header.Set("Access-Control-Request-Method", "POST")
	w := httptest.NewRecorder()
	h.ServeHTTP(w, preflight)
	if w.Code != http.StatusNoContent || w.Header().Get("Access-Control-Allow-Origin") != "http://localhost:4200" ||
		!strings.Contains(w.Header().Get("Access-Control-Allow-Headers"), "Authorization") {
		t.Errorf("preflight: %d %v", w.Code, w.Header())
	}
	other := httptest.NewRequest("GET", "/api/orders/my-orders", nil)
	other.Header.Set("Origin", "https://someone-else.example")
	w = httptest.NewRecorder()
	h.ServeHTTP(w, other)
	if w.Code != http.StatusTeapot || w.Header().Get("Access-Control-Allow-Origin") != "" {
		t.Errorf("unknown origin: %d %v", w.Code, w.Header())
	}
}
