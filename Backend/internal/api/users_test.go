package api

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestIdentityClient(t *testing.T) {
	var gotKey string
	identity := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotKey = r.Header.Get("X-Internal-Key")
		switch r.URL.Path {
		case "/internal/users/2":
			fmt.Fprint(w, `{"user":{"id":2,"name":"Ahmed Courier","email":"ahmed@example.com","phone":"01000000002","role":"courier","is_active":true}}`)
		case "/internal/users/7":
			http.Error(w, `{"error":"internal server error"}`, http.StatusInternalServerError)
		case "/internal/couriers":
			fmt.Fprint(w, `{"couriers":[{"id":2,"name":"Ahmed Courier","role":"courier","is_active":true},{"id":3,"name":"Mona Courier","role":"courier","is_active":true}]}`)
		default:
			http.NotFound(w, r)
		}
	}))
	defer identity.Close()
	ctx := context.Background()
	c := NewIdentityClient(identity.URL+"/", "the-internal-key")

	p, err := c.User(ctx, 2)
	if err != nil || p.Name != "Ahmed Courier" || p.Role != "courier" || !p.Active {
		t.Errorf("user 2 = %+v, err %v", p, err)
	}
	if gotKey != "the-internal-key" {
		t.Errorf("X-Internal-Key = %q", gotKey)
	}
	if _, err := c.User(ctx, 99); !errors.Is(err, ErrUnknownUser) {
		t.Errorf("unknown user: err = %v", err)
	}
	if _, err := c.User(ctx, 7); !errors.Is(err, errIdentityUnavailable) {
		t.Errorf("identity error: err = %v", err)
	}
	couriers, err := c.ActiveCouriers(ctx)
	if err != nil || len(couriers) != 2 || couriers[1].Name != "Mona Courier" {
		t.Errorf("couriers = %+v, err %v", couriers, err)
	}
	down := NewIdentityClient("http://127.0.0.1:1", "k")
	if _, err := down.User(ctx, 2); !errors.Is(err, errIdentityUnavailable) {
		t.Errorf("identity down: err = %v", err)
	}
}

func TestIdentityDownIsA503(t *testing.T) {
	w := httptest.NewRecorder()
	writeError(w, fmt.Errorf("%w: test", errIdentityUnavailable))
	if w.Code != http.StatusServiceUnavailable {
		t.Errorf("got %d, want 503", w.Code)
	}
}
