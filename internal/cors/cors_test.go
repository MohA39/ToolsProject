package cors

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestAllow(t *testing.T) {
	h := Allow([]string{"http://localhost:4200"}, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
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

func TestOrigins(t *testing.T) {
	got := Origins(" http://localhost:4200 , https://app.example.com ,")
	if len(got) != 2 || got[0] != "http://localhost:4200" || got[1] != "https://app.example.com" {
		t.Errorf("got %q", got)
	}
	if Origins("") != nil {
		t.Error("empty value should give no origins")
	}
}
