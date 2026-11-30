package api

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestRequireRole(t *testing.T) {
	for _, tt := range []struct {
		name string
		user User
		want int
	}{
		{"anonymous", User{}, 401},
		{"user", User{4, "user"}, 403},
		{"courier", User{2, "courier"}, 204},
		{"admin", User{1, "admin"}, 403},
	} {
		t.Run(tt.name, func(t *testing.T) {
			r := httptest.NewRequest("GET", "/", nil)
			r = r.WithContext(context.WithValue(r.Context(), userKey, tt.user))
			w := httptest.NewRecorder()
			RequireRole("courier")(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.WriteHeader(http.StatusNoContent)
			})).ServeHTTP(w, r)
			if w.Code != tt.want {
				t.Fatalf("got %d, want %d", w.Code, tt.want)
			}
		})
	}
}

func TestCourierTransitions(t *testing.T) {
	statuses := []string{Pending, PickedUp, InTransit, Delivered, Cancelled, "UNKNOWN"}
	allowed := map[[2]string]bool{
		{Pending, PickedUp}: true, {PickedUp, InTransit}: true, {InTransit, Delivered}: true,
	}
	for _, from := range statuses {
		for _, to := range statuses {
			if validTransition(from, to) != allowed[[2]string{from, to}] {
				t.Errorf("incorrect transition %s -> %s", from, to)
			}
		}
	}
}

func TestDecodeJSON(t *testing.T) {
	for _, body := range []string{"", "null", `{"status":"PICKED_UP","role":"admin"}`, `{"status":7}`, `{"status":"PICKED_UP"} {}`, "{", strings.Repeat("x", 17000)} {
		t.Run(body[:min(len(body), 40)], func(t *testing.T) {
			r := httptest.NewRequest("PATCH", "/", strings.NewReader(body))
			w := httptest.NewRecorder()
			var data statusRequest
			err := decodeJSON(w, r, &data)
			// A null object decodes to zero values, which the handler rejects.
			if body != "null" && err == nil {
				t.Fatal("accepted invalid JSON")
			}
		})
	}
}
