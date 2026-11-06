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
	"sync"
	"testing"
	"time"

	"github.com/go-sql-driver/mysql"
	"package-tracker/internal/auth"
	"package-tracker/internal/identity"
)

// MYSQL_TEST_DSN must use a test server account that can CREATE/DROP DATABASE.
// Each run owns a new database; it never resets the database named in the DSN.
func TestIntegration(t *testing.T) {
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
	name := fmt.Sprintf("tracker_test_%d", time.Now().UnixNano())
	if _, err := root.Exec("CREATE DATABASE " + name); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if _, err := root.Exec("DROP DATABASE " + name); err != nil {
			t.Errorf("clean up test database: %v", err)
		}
	})
	config.DBName = name
	connector, err = mysql.NewConnector(config)
	if err != nil {
		t.Fatal(err)
	}
	db := sql.OpenDB(connector)
	t.Cleanup(func() { db.Close() })
	schema, err := os.ReadFile(filepath.Join("..", "..", "database", "schema.sql"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(string(schema)); err != nil {
		t.Fatal(err)
	}
	seed, err := os.ReadFile(filepath.Join("..", "..", "database", "seed.sql"))
	if err != nil {
		t.Fatal(err)
	}
	reset := func(t *testing.T) {
		t.Helper()
		for _, query := range []string{"DELETE FROM order_status_history", "DELETE FROM orders", "DELETE FROM users", string(seed)} {
			if _, err := db.Exec(query); err != nil {
				t.Fatal(err)
			}
		}
	}
	const secret = "integration-test-secret-over-32-characters"
	// the orders service asks the identity service about couriers
	const internalKey = "integration-internal-key"
	people := httptest.NewServer((&identity.Server{DB: db, JWTSecret: secret, JWTIssuer: "tracker", InternalKey: internalKey}).Routes(nil))
	t.Cleanup(people.Close)
	s := &Server{DB: db, JWTSecret: secret, JWTIssuer: "tracker", Users: NewIdentityClient(people.URL, internalKey)}
	server := httptest.NewServer(s.Routes())
	t.Cleanup(server.Close)
	request := func(user int64, method, path, body string) (int, []byte) {
		req, err := http.NewRequest(method, server.URL+path, strings.NewReader(body))
		if err != nil {
			t.Error(err)
			return 0, nil
		}
		if user > 0 {
			// the identity service puts the user's current role in the token
			var role string
			if err := db.QueryRow("SELECT role FROM users WHERE id = ?", user).Scan(&role); err != nil {
				t.Error(err)
				return 0, nil
			}
			token, err := auth.NewToken(user, role, secret, "tracker", time.Hour)
			if err != nil {
				t.Error(err)
				return 0, nil
			}
			req.Header.Set("Authorization", "Bearer "+token)
		}
		req.Header.Set("Content-Type", "application/json")
		response, err := server.Client().Do(req)
		if err != nil {
			t.Error(err)
			return 0, nil
		}
		defer response.Body.Close()
		data, err := io.ReadAll(response.Body)
		if err != nil {
			t.Error(err)
		}
		return response.StatusCode, data
	}
	check := func(t *testing.T, user int64, method, path, body string, want int) []byte {
		t.Helper()
		code, data := request(user, method, path, body)
		if code != want {
			t.Fatalf("%s %s: got %d (%s), want %d", method, path, code, data, want)
		}
		return data
	}
	t.Run("authentication and role guards", func(t *testing.T) {
		reset(t)
		for _, endpoint := range []struct {
			method, path, body string
			role               int64
		}{
			{"GET", "/api/courier/orders", "", 2},
			{"PATCH", "/api/courier/orders/2/response", `{"response":"accept"}`, 2},
			{"PATCH", "/api/courier/orders/2/status", `{"status":"PICKED_UP"}`, 2},
			{"GET", "/api/admin/orders", "", 1},
			{"PATCH", "/api/admin/orders/1/status", `{"status":"DELIVERED"}`, 1},
			{"DELETE", "/api/admin/orders/1", "", 1},
			{"GET", "/api/admin/couriers", "", 1},
			{"POST", "/api/admin/orders/1/assign", `{"courier_id":2}`, 1},
		} {
			check(t, 0, endpoint.method, endpoint.path, endpoint.body, 401)
			check(t, 4, endpoint.method, endpoint.path, endpoint.body, 403)
			otherRole := int64(1)
			if endpoint.role == 1 {
				otherRole = 2
			}
			check(t, otherRole, endpoint.method, endpoint.path, endpoint.body, 403)
		}
		// inactive and unknown users can't get a token: the identity service refuses
		// their login (see TestIdentityIntegration)
		if _, err := db.Exec("UPDATE users SET role = 'user' WHERE id = 2"); err != nil {
			t.Fatal(err)
		}
		check(t, 2, "GET", "/api/courier/orders", "", 403)
	})
	t.Run("lists filters and pagination", func(t *testing.T) {
		reset(t)
		data := check(t, 2, "GET", "/api/courier/orders", "", 200)
		var list struct {
			Orders []Order `json:"orders"`
			Total  int     `json:"total"`
		}
		if err := json.Unmarshal(data, &list); err != nil {
			t.Fatal(err)
		}
		if len(list.Orders) != 1 || list.Orders[0].ID != 2 || list.Total != 1 {
			t.Fatalf("wrong courier orders: %s", data)
		}
		data = check(t, 1, "GET", "/api/admin/orders?page=2&limit=1&status=PENDING&user_id=4", "", 200)
		if err := json.Unmarshal(data, &list); err != nil {
			t.Fatal(err)
		}
		if len(list.Orders) != 1 || list.Orders[0].ID != 2 || list.Total != 3 {
			t.Fatalf("wrong page: %s", data)
		}
		data = check(t, 1, "GET", "/api/admin/orders?courier_id=3", "", 200)
		if err := json.Unmarshal(data, &list); err != nil {
			t.Fatal(err)
		}
		if len(list.Orders) != 1 || list.Orders[0].ID != 3 {
			t.Fatalf("wrong filter: %s", data)
		}
		data = check(t, 1, "GET", "/api/admin/orders?status=DELIVERED", "", 200)
		if !strings.Contains(string(data), `"orders":[]`) {
			t.Fatalf("expected empty array: %s", data)
		}
		data = check(t, 1, "GET", "/api/admin/couriers", "", 200)
		var couriers struct {
			Couriers []struct {
				ID           int64 `json:"id"`
				ActiveOrders int   `json:"active_orders"`
			} `json:"couriers"`
		}
		if err := json.Unmarshal(data, &couriers); err != nil {
			t.Fatal(err)
		}
		if len(couriers.Couriers) != 2 || couriers.Couriers[0].ID != 2 || couriers.Couriers[0].ActiveOrders != 1 {
			t.Fatalf("wrong available couriers: %s", data)
		}
	})
	t.Run("accept and full status history", func(t *testing.T) {
		reset(t)
		check(t, 2, "PATCH", "/api/courier/orders/2/status", `{"status":"PICKED_UP"}`, 409)
		check(t, 3, "PATCH", "/api/courier/orders/2/response", `{"response":"accept"}`, 403)
		check(t, 2, "PATCH", "/api/courier/orders/2/response", `{"response":"accept"}`, 200)
		check(t, 2, "PATCH", "/api/courier/orders/2/response", `{"response":"decline"}`, 409)
		check(t, 2, "PATCH", "/api/courier/orders/2/status", `{"status":"DELIVERED"}`, 409)
		for _, status := range []string{PickedUp, InTransit, Delivered} {
			check(t, 2, "PATCH", "/api/courier/orders/2/status", fmt.Sprintf(`{"status":%q,"note":"on route"}`, status), 200)
		}
		check(t, 2, "PATCH", "/api/courier/orders/2/status", `{"status":"PENDING"}`, 409)
		rows, err := db.Query("SELECT previous_status, new_status, changed_by, note FROM order_status_history WHERE order_id = 2 ORDER BY id")
		if err != nil {
			t.Fatal(err)
		}
		defer rows.Close()
		statuses := []string{Pending, PickedUp, InTransit, Delivered}
		i := 0
		for rows.Next() {
			var from, to, note string
			var actor int64
			if err := rows.Scan(&from, &to, &actor, &note); err != nil {
				t.Fatal(err)
			}
			if i >= 3 || from != statuses[i] || to != statuses[i+1] || actor != 2 || note != "on route" {
				t.Fatalf("wrong history: %s %s %d %s", from, to, actor, note)
			}
			i++
		}
		if err := rows.Err(); err != nil {
			t.Fatal(err)
		}
		if i != 3 {
			t.Fatalf("got %d history entries", i)
		}
		check(t, 1, "POST", "/api/admin/orders/2/assign", `{"courier_id":3}`, 409)
	})
	t.Run("decline assignment and reassignment", func(t *testing.T) {
		reset(t)
		check(t, 2, "PATCH", "/api/courier/orders/2/response", `{"response":"decline"}`, 200)
		var courier sql.NullInt64
		var assignment string
		if err := db.QueryRow("SELECT courier_id, assignment_status FROM orders WHERE id=2").Scan(&courier, &assignment); err != nil {
			t.Fatal(err)
		}
		if courier.Valid || assignment != "UNASSIGNED" {
			t.Fatal("decline did not clear assignment")
		}
		check(t, 2, "PATCH", "/api/courier/orders/2/response", `{"response":"accept"}`, 403)
		check(t, 1, "POST", "/api/admin/orders/2/assign", `{"courier_id":3}`, 200)
		check(t, 1, "POST", "/api/admin/orders/2/assign", `{"courier_id":3}`, 409)
		check(t, 3, "PATCH", "/api/courier/orders/2/response", `{"response":"accept"}`, 200)
		check(t, 3, "PATCH", "/api/courier/orders/2/status", `{"status":"PICKED_UP"}`, 200)
		check(t, 1, "POST", "/api/admin/orders/2/assign", `{"courier_id":2}`, 200)
		check(t, 3, "PATCH", "/api/courier/orders/2/status", `{"status":"IN_TRANSIT"}`, 403)
		check(t, 2, "PATCH", "/api/courier/orders/2/status", `{"status":"IN_TRANSIT"}`, 409)
		check(t, 2, "PATCH", "/api/courier/orders/2/response", `{"response":"accept"}`, 200)
		check(t, 2, "PATCH", "/api/courier/orders/2/status", `{"status":"IN_TRANSIT"}`, 200)
		for _, id := range []int{1, 4, 5, 999} {
			check(t, 1, "POST", "/api/admin/orders/1/assign", fmt.Sprintf(`{"courier_id":%d}`, id), 400)
		}
	})
	t.Run("admin override and hard delete", func(t *testing.T) {
		reset(t)
		check(t, 1, "PATCH", "/api/admin/orders/1/status", `{"status":"CANCELLED","note":"customer request"}`, 200)
		check(t, 1, "POST", "/api/admin/orders/1/assign", `{"courier_id":2}`, 409)
		check(t, 1, "PATCH", "/api/admin/orders/1/status", `{"status":"DELIVERED"}`, 200)
		check(t, 1, "PATCH", "/api/admin/orders/1/status", `{"status":"PENDING"}`, 200)
		check(t, 1, "PATCH", "/api/admin/orders/1/status", `{"status":"PENDING"}`, 409)
		var count int
		if err := db.QueryRow("SELECT COUNT(*) FROM order_status_history WHERE order_id=1 AND changed_by=1").Scan(&count); err != nil {
			t.Fatal(err)
		}
		if count != 3 {
			t.Fatalf("expected 3 admin audit entries, got %d", count)
		}
		check(t, 1, "DELETE", "/api/admin/orders/1", "", 204)
		if err := db.QueryRow("SELECT COUNT(*) FROM order_status_history WHERE order_id=1").Scan(&count); err != nil {
			t.Fatal(err)
		}
		if count != 0 {
			t.Fatal("orphaned order history")
		}
		check(t, 1, "DELETE", "/api/admin/orders/1", "", 404)
	})
	t.Run("invalid requests leave orders unchanged", func(t *testing.T) {
		reset(t)
		for _, path := range []string{"?page=0", "?limit=101", "?status=LOST", "?courier_id=-1", "?user_id=foo", "?page=", "?page=1&page=2"} {
			check(t, 1, "GET", "/api/admin/orders"+path, "", 400)
		}
		for _, body := range []string{`{}`, `null`, `{"status":"LOST"}`, `{"status":"DELIVERED","extra":true}`, `{"status":"DELIVERED"} {}`, `{"status":"DELIVERED","note":"` + strings.Repeat("x", 501) + `"}`} {
			check(t, 1, "PATCH", "/api/admin/orders/1/status", body, 400)
		}
		check(t, 2, "PATCH", "/api/courier/orders/2/response", `{"response":"maybe"}`, 400)
		check(t, 1, "POST", "/api/admin/orders/1/assign", `{"courier_id":0}`, 400)
		check(t, 1, "DELETE", "/api/admin/orders/abc", "", 400)
		check(t, 1, "POST", "/api/admin/orders/999/assign", `{"courier_id":2}`, 404)
		check(t, 2, "PATCH", "/api/courier/orders/999/status", `{"status":"PICKED_UP"}`, 404)
		check(t, 1, "PATCH", "/api/admin/orders/999/status", `{"status":"DELIVERED"}`, 404)
		var count int
		if err := db.QueryRow("SELECT COUNT(*) FROM order_status_history").Scan(&count); err != nil {
			t.Fatal(err)
		}
		if count != 0 {
			t.Fatal("invalid requests created audit entries")
		}
	})
	t.Run("audit failure rolls back status", func(t *testing.T) {
		reset(t)
		if _, err := db.Exec("ALTER TABLE order_status_history ADD CONSTRAINT reject_pickup CHECK (new_status <> 'PICKED_UP')"); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { db.Exec("ALTER TABLE order_status_history DROP CHECK reject_pickup") })
		check(t, 3, "PATCH", "/api/courier/orders/3/status", `{"status":"PICKED_UP"}`, 500)
		var status string
		if err := db.QueryRow("SELECT status FROM orders WHERE id=3").Scan(&status); err != nil {
			t.Fatal(err)
		}
		if status != Pending {
			t.Fatalf("status changed without history: %s", status)
		}
	})
	t.Run("concurrent duplicate status requests", func(t *testing.T) {
		reset(t)
		var wg sync.WaitGroup
		codes := make(chan int, 2)
		for i := 0; i < 2; i++ {
			wg.Add(1)
			go func() {
				defer wg.Done()
				code, _ := request(3, "PATCH", "/api/courier/orders/3/status", `{"status":"PICKED_UP"}`)
				codes <- code
			}()
		}
		wg.Wait()
		close(codes)
		counts := map[int]int{}
		for code := range codes {
			counts[code]++
		}
		if counts[200] != 1 || counts[409] != 1 {
			t.Fatalf("unexpected concurrent responses: %v", counts)
		}
		var count int
		if err := db.QueryRow("SELECT COUNT(*) FROM order_status_history WHERE order_id=3").Scan(&count); err != nil {
			t.Fatal(err)
		}
		if count != 1 {
			t.Fatalf("got %d audit entries", count)
		}
	})
}
