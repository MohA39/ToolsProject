//go:build integration

package api

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"package-tracker/internal/auth"
	"package-tracker/internal/identity"
	"package-tracker/internal/testdb"
)

// runs the identity service and the orders service together, like docker compose does
func TestCustomerOrdersIntegration(t *testing.T) {
	db := testdb.New(t)
	const secret = "integration-test-secret-over-32-characters"
	const key = "integration-internal-key"
	identitySrv := httptest.NewServer((&identity.Server{DB: db, JWTSecret: secret, JWTIssuer: "tracker", InternalKey: key}).Routes(nil))
	t.Cleanup(identitySrv.Close)
	s := &Server{DB: db, JWTSecret: secret, JWTIssuer: "tracker", Users: NewIdentityClient(identitySrv.URL, key)}
	ordersSrv := httptest.NewServer(s.Routes())
	t.Cleanup(ordersSrv.Close)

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
	seedToken := func(userID int64, role string) string {
		token, err := auth.NewToken(userID, role, secret, "tracker", time.Hour)
		if err != nil {
			t.Fatal(err)
		}
		return token
	}
	admin, courier2, merchant := seedToken(1, "admin"), seedToken(2, "courier"), seedToken(4, "user")
	o := ordersSrv.URL

	// sign up and log in on the identity service, then use that token on the orders service
	call(t, identitySrv.URL, "", "POST", "/api/auth/register", `{"name":"Sara Ahmed","email":"sara@example.com","phone":"01012345678","password":"Passw0rd123"}`, 201)
	sara := call(t, identitySrv.URL, "", "POST", "/api/auth/login", `{"email":"sara@example.com","password":"Passw0rd123"}`, 200)["token"].(string)
	var orderPath string

	t.Run("create order and my orders", func(t *testing.T) {
		future := time.Now().Add(48 * time.Hour).UTC().Format(time.RFC3339)
		body := fmt.Sprintf(`{"pickup_location":"12 Tahrir Sq, Cairo","dropoff_location":"45 Nile Corniche, Giza","package_details":"Small box","delivery_time":%q}`, future)
		order := call(t, o, sara, "POST", "/api/orders", body, 201)["order"].(map[string]any)
		if order["status"] != "PENDING" || order["assignment_status"] != "UNASSIGNED" || order["courier_id"] != nil {
			t.Errorf("new order = %v", order)
		}
		orderPath = fmt.Sprintf("/api/orders/%d", int64(order["id"].(float64)))
		call(t, o, sara, "POST", "/api/orders", `{"pickup_location":"12 Tahrir Sq","dropoff_location":"45 Nile Corniche","package_details":"Box","delivery_time":"2020-01-01T10:00:00Z"}`, 400)
		call(t, o, courier2, "POST", "/api/orders", body, 403)
		call(t, o, "", "POST", "/api/orders", body, 401)

		mine := call(t, o, sara, "GET", "/api/orders/my-orders", "", 200)
		if mine["total"].(float64) != 1 || len(mine["orders"].([]any)) != 1 {
			t.Errorf("my orders = %v", mine)
		}
		page := call(t, o, merchant, "GET", "/api/orders/my-orders?limit=2", "", 200)
		if page["total"].(float64) != 3 || len(page["orders"].([]any)) != 2 {
			t.Errorf("merchant page = %v", page)
		}
	})

	t.Run("order details with the courier from the identity service", func(t *testing.T) {
		mine := call(t, o, sara, "GET", orderPath, "", 200)["order"].(map[string]any)
		if mine["courier"] != nil {
			t.Errorf("courier = %v, want null", mine["courier"])
		}
		seeded := call(t, o, merchant, "GET", "/api/orders/2", "", 200)["order"].(map[string]any)
		courier, _ := seeded["courier"].(map[string]any)
		if courier == nil || courier["name"] != "Ahmed Courier" || courier["phone"] != "01000000002" {
			t.Errorf("courier = %v", seeded["courier"])
		}
		call(t, o, sara, "GET", "/api/orders/2", "", 403)
		call(t, o, courier2, "GET", "/api/orders/2", "", 200)
		call(t, o, courier2, "GET", orderPath, "", 403)
		call(t, o, admin, "GET", orderPath, "", 200)
		call(t, o, sara, "GET", "/api/orders/999999", "", 404)
	})

	t.Run("cancel", func(t *testing.T) {
		order := call(t, o, sara, "POST", orderPath+"/cancel", "", 200)["order"].(map[string]any)
		if order["status"] != "CANCELLED" {
			t.Errorf("status = %v", order["status"])
		}
		var history int
		err := db.QueryRow(`SELECT COUNT(*) FROM order_status_history WHERE order_id = ? AND previous_status = 'PENDING' AND new_status = 'CANCELLED'`,
			int64(order["id"].(float64))).Scan(&history)
		if err != nil || history != 1 {
			t.Errorf("history rows = %d, err = %v", history, err)
		}
		call(t, o, sara, "POST", orderPath+"/cancel", "", 409)
		call(t, o, sara, "POST", "/api/orders/1/cancel", "", 403)
		if _, err := db.Exec(`UPDATE orders SET status = 'PICKED_UP' WHERE id = 1`); err != nil {
			t.Fatal(err)
		}
		call(t, o, merchant, "POST", "/api/orders/1/cancel", "", 409)
	})

	t.Run("identity service down", func(t *testing.T) {
		down := httptest.NewServer((&Server{DB: db, JWTSecret: secret, JWTIssuer: "tracker", Users: NewIdentityClient("http://127.0.0.1:1", key)}).Routes())
		defer down.Close()
		call(t, down.URL, merchant, "GET", "/api/orders/2", "", 503)         // needs the courier's name
		call(t, down.URL, merchant, "GET", "/api/orders/my-orders", "", 200) // doesn't need the identity service
		call(t, down.URL, admin, "GET", "/api/admin/couriers", "", 503)
	})
}
