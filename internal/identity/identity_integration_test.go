//go:build integration

package identity

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"package-tracker/internal/auth"
	"package-tracker/internal/testdb"
)

func TestIdentityIntegration(t *testing.T) {
	db := testdb.New(t)
	const secret = "integration-test-secret-over-32-characters"
	const key = "integration-internal-key"
	s := &Server{DB: db, JWTSecret: secret, JWTIssuer: "tracker", InternalKey: key}
	srv := httptest.NewServer(s.Routes([]string{"http://localhost:4200"}))
	t.Cleanup(srv.Close)

	call := func(t *testing.T, internalKey, method, path, body string, want int) map[string]any {
		t.Helper()
		req, err := http.NewRequest(method, srv.URL+path, strings.NewReader(body))
		if err != nil {
			t.Fatal(err)
		}
		if internalKey != "" {
			req.Header.Set("X-Internal-Key", internalKey)
		}
		req.Header.Set("Content-Type", "application/json")
		res, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer res.Body.Close()
		data, _ := io.ReadAll(res.Body)
		if res.StatusCode != want {
			t.Fatalf("%s %s: got %d (%s), want %d", method, path, res.StatusCode, data, want)
		}
		out := map[string]any{}
		if len(data) > 0 {
			if err := json.Unmarshal(data, &out); err != nil {
				t.Fatalf("%s %s: response is not JSON: %s", method, path, data)
			}
		}
		return out
	}
	tokenOf := func(t *testing.T, body string) auth.Claims {
		t.Helper()
		out := call(t, "", "POST", "/api/auth/login", body, 200)
		claims, err := auth.Parse(out["token"].(string), secret, "tracker")
		if err != nil || out["token_type"] != "Bearer" {
			t.Fatalf("login response %v, err %v", out, err)
		}
		return claims
	}

	reg := `{"name":"Sara Ahmed","email":"Sara@Example.com","phone":"010 1234 5678","password":"Passw0rd123"}`
	login := `{"email":"sara@example.com","password":"Passw0rd123"}`

	t.Run("register and login", func(t *testing.T) {
		user := call(t, "", "POST", "/api/auth/register", reg, 201)["user"].(map[string]any)
		if user["email"] != "sara@example.com" || user["role"] != "user" || user["phone"] != "01012345678" {
			t.Errorf("user = %v", user)
		}
		if _, leaked := user["password_hash"]; leaked {
			t.Error("password hash sent to the client")
		}
		call(t, "", "POST", "/api/auth/register", reg, 409)
		call(t, "", "POST", "/api/auth/register", `{"name":"Boss","email":"boss@example.com","phone":"01012345678","password":"Passw0rd123","role":"admin"}`, 400)
		call(t, "", "POST", "/api/auth/login", `{"email":"sara@example.com","password":"wrongPass1"}`, 401)
		call(t, "", "POST", "/api/auth/login", `{"email":"nobody@example.com","password":"Passw0rd123"}`, 401)
		call(t, "", "POST", "/api/auth/login", `{"email":"merchant@example.com","password":"Passw0rd123"}`, 401) // demo user, no password
		if claims := tokenOf(t, login); claims.Role != "user" || claims.UserID != int64(user["id"].(float64)) {
			t.Errorf("token claims = %+v", claims)
		}
		call(t, "", "POST", "/api/auth/register", `{"name":"Omar Courier","email":"omar@example.com","phone":"01112345678","password":"Passw0rd123","role":"courier"}`, 201)
		if claims := tokenOf(t, `{"email":"omar@example.com","password":"Passw0rd123"}`); claims.Role != "courier" {
			t.Errorf("courier token role = %q", claims.Role)
		}
	})

	t.Run("internal endpoints for the orders service", func(t *testing.T) {
		call(t, "", "GET", "/internal/users/2", "", 401)
		call(t, "wrong-key", "GET", "/internal/couriers", "", 401)
		user := call(t, key, "GET", "/internal/users/2", "", 200)["user"].(map[string]any)
		if user["name"] != "Ahmed Courier" || user["phone"] != "01000000002" || user["role"] != "courier" || user["is_active"] != true {
			t.Errorf("user 2 = %v", user)
		}
		inactive := call(t, key, "GET", "/internal/users/5", "", 200)["user"].(map[string]any)
		if inactive["is_active"] != false {
			t.Errorf("user 5 = %v", inactive)
		}
		call(t, key, "GET", "/internal/users/999999", "", 404)
		couriers := call(t, key, "GET", "/internal/couriers", "", 200)["couriers"].([]any)
		ids := []float64{}
		for _, c := range couriers {
			ids = append(ids, c.(map[string]any)["id"].(float64))
		}
		// 2 and 3 from the seed plus Omar; courier 5 is inactive
		if len(ids) != 3 || ids[0] != 2 || ids[1] != 3 {
			t.Errorf("courier ids = %v", ids)
		}
	})

	t.Run("disabled account can't log in", func(t *testing.T) {
		if _, err := db.Exec(`UPDATE users SET is_active = FALSE WHERE email = 'sara@example.com'`); err != nil {
			t.Fatal(err)
		}
		call(t, "", "POST", "/api/auth/login", login, 401)
	})

	t.Run("admin from settings", func(t *testing.T) {
		for i := 0; i < 2; i++ { // the second run must do nothing
			if err := s.EnsureAdmin(t.Context(), "Admin", "superadmin@example.com", "01000000009", "Admin12345"); err != nil {
				t.Fatal(err)
			}
		}
		if claims := tokenOf(t, `{"email":"superadmin@example.com","password":"Admin12345"}`); claims.Role != "admin" {
			t.Errorf("admin token role = %q", claims.Role)
		}
	})
}
