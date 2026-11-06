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

const unitSecret = "unit-test-secret-at-least-32-characters"

func isBadRequest(err error) bool {
	var re requestError
	return errors.As(err, &re) && re.status == http.StatusBadRequest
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
func TestCustomerEndpointsNeedALogin(t *testing.T) {
	routes := (&Server{JWTSecret: unitSecret, JWTIssuer: "tracker"}).Routes()
	otherSecret, err := auth.NewToken(4, "user", "a-completely-different-secret-of-32-chars", "tracker", time.Hour)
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

// the role is read from the token, so these are decided without a database
func TestCustomerEndpointsCheckTheRoleFromTheToken(t *testing.T) {
	routes := (&Server{JWTSecret: unitSecret, JWTIssuer: "tracker"}).Routes()
	courier, _ := auth.NewToken(2, "courier", unitSecret, "tracker", time.Hour)
	customer, _ := auth.NewToken(4, "user", unitSecret, "tracker", time.Hour)
	for _, tt := range []struct {
		token, method, path, body string
		want                      int
	}{
		{courier, "POST", "/api/orders", `{}`, 403},
		{courier, "GET", "/api/orders/my-orders", "", 403},
		{customer, "GET", "/api/courier/orders", "", 403},
		{customer, "GET", "/api/admin/orders", "", 403},
		{customer, "POST", "/api/orders", `{"pickup_location":"ab"}`, 400},
		{customer, "POST", "/api/orders", `{"user_id":99}`, 400},
		{customer, "GET", "/api/orders/abc", "", 400},
	} {
		r := httptest.NewRequest(tt.method, tt.path, strings.NewReader(tt.body))
		r.Header.Set("Authorization", "Bearer "+tt.token)
		w := httptest.NewRecorder()
		routes.ServeHTTP(w, r)
		if w.Code != tt.want {
			t.Errorf("%s %s %s: got %d %s, want %d", tt.method, tt.path, tt.body, w.Code, w.Body, tt.want)
		}
	}
}
