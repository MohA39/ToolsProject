//go:build integration

package api

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/go-sql-driver/mysql"
	"package-tracker/internal/auth"
)

// a new database with schema.sql and seed.sql, dropped at the end (same idea as TestIntegration)
func newCustomerTestDB(t *testing.T) *sql.DB {
	t.Helper()
	dsn := os.Getenv("MYSQL_TEST_DSN")
	if dsn == "" {
		t.Fatal("set MYSQL_TEST_DSN to run MySQL integration tests")
	}
	config, err := mysql.ParseDSN(dsn)
	if err != nil {
		t.Fatal(err)
	}
	config.DBName = ""
	config.ParseTime = true
	config.Loc = time.UTC
	config.MultiStatements = true
	connector, err := mysql.NewConnector(config)
	if err != nil {
		t.Fatal(err)
	}
	root := sql.OpenDB(connector)
	t.Cleanup(func() { root.Close() })
	name := fmt.Sprintf("tracker_customer_test_%d", time.Now().UnixNano())
	if _, err := root.Exec("CREATE DATABASE " + name); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if _, err := root.Exec("DROP DATABASE " + name); err != nil {
			t.Errorf("clean up test database: %v", err)
		}
	})
	config.DBName = name
	if config.Params == nil {
		config.Params = map[string]string{}
	}
	config.Params["time_zone"] = "'+00:00'"
	connector, err = mysql.NewConnector(config)
	if err != nil {
		t.Fatal(err)
	}
	db := sql.OpenDB(connector)
	t.Cleanup(func() { db.Close() })
	for _, file := range []string{"schema.sql", "seed.sql"} {
		script, err := os.ReadFile(filepath.Join("..", "..", "database", file))
		if err != nil {
			t.Fatal(err)
		}
		if _, err := db.Exec(string(script)); err != nil {
			t.Fatal(err)
		}
	}
	return db
}

func TestCustomerIntegration(t *testing.T) {
	db := newCustomerTestDB(t)
	const secret = "integration-test-secret-over-32-characters"
	s := &Server{DB: db, JWTSecret: secret, JWTIssuer: "tracker"}
	customer := httptest.NewServer(s.CustomerRoutes([]string{"http://localhost:4200"}))
	t.Cleanup(customer.Close)
	courierAdmin := httptest.NewServer(s.Routes())
	t.Cleanup(courierAdmin.Close)

	call := func(t *testing.T, base, token, method, path, body string, want int) map[string]any {
		t.Helper()
		req, err := http.NewRequest(method, base+path, strings.NewReader(body))
		if err != nil {
			t.Fatal(err)
		}
		if token != "" {
			req.Header.Set("Authorization", "Bearer "+token)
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
	seedToken := func(userID int64) string {
		token, err := auth.NewToken(userID, secret, "tracker", time.Hour)
		if err != nil {
			t.Fatal(err)
		}
		return token
	}
	admin, courier2, merchant := seedToken(1), seedToken(2), seedToken(4)
	c := customer.URL

	reg := `{"name":"Sara Ahmed","email":"Sara@Example.com","phone":"010 1234 5678","password":"Passw0rd123"}`
	login := `{"email":"sara@example.com","password":"Passw0rd123"}`
	var sara string
	var orderPath string

	t.Run("register and login", func(t *testing.T) {
		user := call(t, c, "", "POST", "/api/auth/register", reg, 201)["user"].(map[string]any)
		if user["email"] != "sara@example.com" || user["role"] != "user" || user["phone"] != "01012345678" {
			t.Errorf("user = %v", user)
		}
		if _, leaked := user["password_hash"]; leaked {
			t.Error("password hash sent to the client")
		}
		call(t, c, "", "POST", "/api/auth/register", reg, 409)
		call(t, c, "", "POST", "/api/auth/register", `{"name":"Boss","email":"boss@example.com","phone":"01012345678","password":"Passw0rd123","role":"admin"}`, 400)
		call(t, c, "", "POST", "/api/auth/login", `{"email":"sara@example.com","password":"wrongPass1"}`, 401)
		call(t, c, "", "POST", "/api/auth/login", `{"email":"nobody@example.com","password":"Passw0rd123"}`, 401)
		call(t, c, "", "POST", "/api/auth/login", `{"email":"merchant@example.com","password":"Passw0rd123"}`, 401) // demo user, no password
		out := call(t, c, "", "POST", "/api/auth/login", login, 200)
		sara, _ = out["token"].(string)
		if sara == "" || out["token_type"] != "Bearer" {
			t.Fatalf("login response = %v", out)
		}
		// the courier/admin service accepts the token, and reads the role from MySQL
		call(t, courierAdmin.URL, sara, "GET", "/api/admin/orders", "", 403)
	})

	t.Run("create order and my orders", func(t *testing.T) {
		future := time.Now().Add(48 * time.Hour).UTC().Format(time.RFC3339)
		body := fmt.Sprintf(`{"pickup_location":"12 Tahrir Sq, Cairo","dropoff_location":"45 Nile Corniche, Giza","package_details":"Small box","delivery_time":%q}`, future)
		order := call(t, c, sara, "POST", "/api/orders", body, 201)["order"].(map[string]any)
		if order["status"] != "PENDING" || order["assignment_status"] != "UNASSIGNED" || order["courier_id"] != nil {
			t.Errorf("new order = %v", order)
		}
		orderPath = fmt.Sprintf("/api/orders/%d", int64(order["id"].(float64)))
		call(t, c, sara, "POST", "/api/orders", `{"pickup_location":"12 Tahrir Sq","dropoff_location":"45 Nile Corniche","package_details":"Box","delivery_time":"2020-01-01T10:00:00Z"}`, 400)
		call(t, c, sara, "POST", "/api/orders", `{"pickup_location":"x"}`, 400)
		call(t, c, courier2, "POST", "/api/orders", body, 403)
		call(t, c, "", "POST", "/api/orders", body, 401)

		mine := call(t, c, sara, "GET", "/api/orders/my-orders", "", 200)
		if mine["total"].(float64) != 1 || len(mine["orders"].([]any)) != 1 {
			t.Errorf("my orders = %v", mine)
		}
		page := call(t, c, merchant, "GET", "/api/orders/my-orders?limit=2", "", 200)
		if page["total"].(float64) != 3 || len(page["orders"].([]any)) != 2 {
			t.Errorf("merchant page = %v", page)
		}
	})

	t.Run("order details", func(t *testing.T) {
		mine := call(t, c, sara, "GET", orderPath, "", 200)["order"].(map[string]any)
		if mine["courier"] != nil {
			t.Errorf("courier = %v, want null", mine["courier"])
		}
		seeded := call(t, c, merchant, "GET", "/api/orders/2", "", 200)["order"].(map[string]any)
		courier, _ := seeded["courier"].(map[string]any)
		if courier == nil || courier["name"] != "Ahmed Courier" || courier["phone"] != "01000000002" {
			t.Errorf("courier = %v", seeded["courier"])
		}
		call(t, c, sara, "GET", "/api/orders/2", "", 403)
		call(t, c, courier2, "GET", "/api/orders/2", "", 200)
		call(t, c, courier2, "GET", orderPath, "", 403)
		call(t, c, admin, "GET", orderPath, "", 200)
		call(t, c, sara, "GET", "/api/orders/999999", "", 404)
		call(t, c, sara, "GET", "/api/orders/abc", "", 400)
	})

	t.Run("cancel", func(t *testing.T) {
		order := call(t, c, sara, "POST", orderPath+"/cancel", "", 200)["order"].(map[string]any)
		if order["status"] != "CANCELLED" {
			t.Errorf("status = %v", order["status"])
		}
		var history int
		err := db.QueryRow(`SELECT COUNT(*) FROM order_status_history WHERE order_id = ? AND previous_status = 'PENDING' AND new_status = 'CANCELLED'`,
			int64(order["id"].(float64))).Scan(&history)
		if err != nil || history != 1 {
			t.Errorf("history rows = %d, err = %v", history, err)
		}
		call(t, c, sara, "POST", orderPath+"/cancel", "", 409)
		call(t, c, sara, "POST", "/api/orders/1/cancel", "", 403)
		if _, err := db.Exec(`UPDATE orders SET status = 'PICKED_UP' WHERE id = 1`); err != nil {
			t.Fatal(err)
		}
		call(t, c, merchant, "POST", "/api/orders/1/cancel", "", 409)
	})

	t.Run("disabled account", func(t *testing.T) {
		if _, err := db.Exec(`UPDATE users SET is_active = FALSE WHERE email = 'sara@example.com'`); err != nil {
			t.Fatal(err)
		}
		call(t, c, "", "POST", "/api/auth/login", login, 401)
		call(t, c, sara, "GET", "/api/orders/my-orders", "", 401)
	})

	t.Run("admin from settings", func(t *testing.T) {
		if err := s.EnsureAdmin(t.Context(), "Admin", "superadmin@example.com", "01000000009", "Admin12345"); err != nil {
			t.Fatal(err)
		}
		if err := s.EnsureAdmin(t.Context(), "Admin", "superadmin@example.com", "01000000009", "Admin12345"); err != nil {
			t.Fatalf("second run should do nothing: %v", err)
		}
		out := call(t, c, "", "POST", "/api/auth/login", `{"email":"superadmin@example.com","password":"Admin12345"}`, 200)
		call(t, courierAdmin.URL, out["token"].(string), "GET", "/api/admin/couriers", "", 200)
	})
}
