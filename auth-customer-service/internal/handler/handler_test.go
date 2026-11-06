package handler

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"package-tracker/auth-customer-service/internal/apperr"
	"package-tracker/auth-customer-service/internal/model"
)

var fixedNow = time.Date(2026, 11, 4, 12, 0, 0, 0, time.UTC)

type testEnv struct {
	t      *testing.T
	h      *Handler
	srv    http.Handler
	users  *fakeUsers
	orders *fakeOrders
}

func newEnv(t *testing.T) *testEnv {
	t.Helper()
	users, orders := newFakeUsers(), newFakeOrders()
	h, err := New(users, orders, fakeHasher{}, fakeTokens{}, slog.New(slog.NewTextHandler(io.Discard, nil)))
	if err != nil {
		t.Fatal(err)
	}
	h.now = func() time.Time { return fixedNow }
	return &testEnv{t: t, h: h, srv: h.Routes(fakeTokens{}, []string{"http://localhost:4200"}), users: users, orders: orders}
}

type apiResponse struct {
	Status int
	Header http.Header
	Raw    string
	Body   struct {
		Success bool            `json:"success"`
		Data    json.RawMessage `json:"data"`
		Error   *struct {
			Code    string            `json:"code"`
			Message string            `json:"message"`
			Fields  map[string]string `json:"fields"`
		} `json:"error"`
	}
}

// call sends a request through the full router. body may be a string (sent raw),
// nil, or anything that can be marshalled to JSON.
func (e *testEnv) call(method, path, token string, body any) apiResponse {
	e.t.Helper()
	var reader io.Reader
	switch b := body.(type) {
	case nil:
	case string:
		reader = strings.NewReader(b)
	default:
		raw, err := json.Marshal(b)
		if err != nil {
			e.t.Fatal(err)
		}
		reader = bytes(raw)
	}
	req := httptest.NewRequest(method, path, reader)
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	rec := httptest.NewRecorder()
	e.srv.ServeHTTP(rec, req)

	res := apiResponse{Status: rec.Code, Header: rec.Header(), Raw: rec.Body.String()}
	if err := json.Unmarshal(rec.Body.Bytes(), &res.Body); err != nil {
		e.t.Fatalf("%s %s: response is not JSON: %q", method, path, rec.Body.String())
	}
	return res
}

func bytes(b []byte) io.Reader { return strings.NewReader(string(b)) }

func (r apiResponse) data(t *testing.T) map[string]any {
	t.Helper()
	var m map[string]any
	if err := json.Unmarshal(r.Body.Data, &m); err != nil {
		t.Fatalf("data is not an object: %s", r.Body.Data)
	}
	return m
}

func (r apiResponse) expectError(t *testing.T, status int, code string) {
	t.Helper()
	if r.Status != status {
		t.Fatalf("status = %d, want %d (body: %s)", r.Status, status, r.Raw)
	}
	if r.Body.Success || r.Body.Error == nil || r.Body.Error.Code != code {
		t.Fatalf("want error code %s, got body: %s", code, r.Raw)
	}
}

// register creates an account and logs in, returning the bearer token and user id.
func (e *testEnv) register(email, role string) (token string, id int64) {
	e.t.Helper()
	res := e.call("POST", "/api/auth/register", "", map[string]string{
		"name": "Test Person", "email": email, "phone": "01012345678",
		"password": "Passw0rd123", "role": role,
	})
	if res.Status != 201 {
		e.t.Fatalf("register %s: %d %s", email, res.Status, res.Raw)
	}
	login := e.call("POST", "/api/auth/login", "", map[string]string{"email": email, "password": "Passw0rd123"})
	if login.Status != 200 {
		e.t.Fatalf("login %s: %d %s", email, login.Status, login.Raw)
	}
	d := login.data(e.t)
	return d["token"].(string), int64(d["user"].(map[string]any)["id"].(float64))
}

func validOrder() map[string]string {
	return map[string]string{
		"pickup_location":  "12 Tahrir Square, Cairo",
		"dropoff_location": "45 Nile Corniche, Giza",
		"package_details":  "Small box, handle with care",
		"delivery_time":    "2026-11-10T14:30:00Z",
	}
}

// ---------- registration ----------

func TestRegisterSuccess(t *testing.T) {
	e := newEnv(t)
	res := e.call("POST", "/api/auth/register", "", map[string]string{
		"name": "  Sara Ahmed ", "email": " Sara@Example.COM ", "phone": "010 1234-5678", "password": "Passw0rd123",
	})
	if res.Status != 201 || !res.Body.Success || res.Body.Error != nil {
		t.Fatalf("unexpected response: %d %s", res.Status, res.Raw)
	}
	d := res.data(t)
	if d["email"] != "sara@example.com" || d["name"] != "Sara Ahmed" || d["phone"] != "01012345678" || d["role"] != "user" {
		t.Errorf("fields were not normalised: %v", d)
	}
	if strings.Contains(res.Raw, "password") || strings.Contains(res.Raw, "hashed:") {
		t.Errorf("response leaks password data: %s", res.Raw)
	}
}

func TestRegisterCourierRoleAllowed(t *testing.T) {
	e := newEnv(t)
	e.register("courier@example.com", "courier")
	if got := e.users.byMail["courier@example.com"].Role; got != "courier" {
		t.Errorf("role = %q, want courier", got)
	}
}

func TestRegisterValidation(t *testing.T) {
	good := map[string]string{"name": "Sara", "email": "s@example.com", "phone": "01012345678", "password": "Passw0rd123"}
	with := func(k, v string) map[string]string {
		m := map[string]string{}
		for kk, vv := range good {
			m[kk] = vv
		}
		m[k] = v
		return m
	}
	tests := []struct {
		name  string
		body  any
		field string
	}{
		{"empty object", map[string]string{}, "name"},
		{"short name", with("name", "S"), "name"},
		{"bad email", with("email", "not-an-email"), "email"},
		{"email without dot", with("email", "a@b"), "email"},
		{"bad phone", with("phone", "12ab"), "phone"},
		{"short password", with("password", "Ab1"), "password"},
		{"password without digit", with("password", "OnlyLetters"), "password"},
		{"password without letter", with("password", "12345678"), "password"},
		{"password over 72 bytes", with("password", strings.Repeat("a1", 40)), "password"},
		{"admin role rejected", with("role", "admin"), "role"},
		{"unknown role rejected", with("role", "superuser"), "role"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			e := newEnv(t)
			res := e.call("POST", "/api/auth/register", "", tc.body)
			res.expectError(t, 400, "VALIDATION_ERROR")
			if _, ok := res.Body.Error.Fields[tc.field]; !ok {
				t.Errorf("expected a message for field %q, got %v", tc.field, res.Body.Error.Fields)
			}
			if len(e.users.byMail) != 0 {
				t.Error("a user was created despite invalid input")
			}
		})
	}
}

func TestRegisterReportsAllFieldErrorsAtOnce(t *testing.T) {
	e := newEnv(t)
	res := e.call("POST", "/api/auth/register", "", map[string]string{})
	res.expectError(t, 400, "VALIDATION_ERROR")
	for _, f := range []string{"name", "email", "phone", "password"} {
		if res.Body.Error.Fields[f] != "is required" {
			t.Errorf("field %s = %q, want \"is required\"", f, res.Body.Error.Fields[f])
		}
	}
}

func TestRegisterDuplicateEmail(t *testing.T) {
	e := newEnv(t)
	e.register("dup@example.com", "")
	res := e.call("POST", "/api/auth/register", "", map[string]string{
		"name": "Other", "email": "DUP@example.com", "phone": "01099999999", "password": "Passw0rd123",
	})
	res.expectError(t, 409, "EMAIL_ALREADY_EXISTS")
	if res.Body.Error.Fields["email"] == "" {
		t.Error("expected an email field message")
	}
}

func TestBadRequestBodies(t *testing.T) {
	tests := []struct {
		name   string
		body   any
		status int
		code   string
	}{
		{"malformed JSON", "{not json", 400, "INVALID_JSON"},
		{"empty body", "", 400, "INVALID_JSON"},
		{"truncated JSON", `{"email": "a@b.c"`, 400, "INVALID_JSON"},
		{"two JSON objects", `{} {}`, 400, "INVALID_JSON"},
		{"wrong field type", `{"name": 5}`, 400, "VALIDATION_ERROR"},
		{"oversized body", `{"name":"` + strings.Repeat("x", 2<<20) + `"}`, 413, "PAYLOAD_TOO_LARGE"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			newEnv(t).call("POST", "/api/auth/register", "", tc.body).expectError(t, tc.status, tc.code)
		})
	}
}

// ---------- login ----------

func TestLoginSuccess(t *testing.T) {
	e := newEnv(t)
	_, id := e.register("login@example.com", "")
	res := e.call("POST", "/api/auth/login", "", map[string]string{"email": "LOGIN@example.com", "password": "Passw0rd123"})
	if res.Status != 200 || !res.Body.Success {
		t.Fatalf("login failed: %d %s", res.Status, res.Raw)
	}
	d := res.data(t)
	if d["token"] != fmt.Sprintf("t:%d:user", id) || d["token_type"] != "Bearer" || d["expires_at"] == nil {
		t.Errorf("unexpected login payload: %v", d)
	}
	if strings.Contains(res.Raw, "hashed:") {
		t.Error("login response leaks the password hash")
	}
}

func TestLoginFailures(t *testing.T) {
	e := newEnv(t)
	e.register("known@example.com", "")

	wrongPassword := e.call("POST", "/api/auth/login", "", map[string]string{"email": "known@example.com", "password": "WrongPass1"})
	wrongPassword.expectError(t, 401, "INVALID_CREDENTIALS")

	unknownEmail := e.call("POST", "/api/auth/login", "", map[string]string{"email": "nobody@example.com", "password": "Passw0rd123"})
	unknownEmail.expectError(t, 401, "INVALID_CREDENTIALS")

	if wrongPassword.Body.Error.Message != unknownEmail.Body.Error.Message {
		t.Error("wrong-password and unknown-email responses must be indistinguishable")
	}

	e.call("POST", "/api/auth/login", "", map[string]string{"email": "known@example.com"}).expectError(t, 400, "VALIDATION_ERROR")
	e.call("POST", "/api/auth/login", "", map[string]string{}).expectError(t, 400, "VALIDATION_ERROR")
}

func TestLoginRefusedForDisabledAndPasswordlessAccounts(t *testing.T) {
	e := newEnv(t)
	login := func(email string) apiResponse {
		return e.call("POST", "/api/auth/login", "", map[string]string{"email": email, "password": "Passw0rd123"})
	}

	e.register("disabled@example.com", "")
	login("disabled@example.com").data(t) // works while the account is active

	e.users.mu.Lock()
	u := e.users.byMail["disabled@example.com"]
	u.Disabled = true
	e.users.byMail["disabled@example.com"] = u
	// An account from the team's demo seed: no password at all.
	e.users.byMail["seeded@example.com"] = model.User{ID: 99, Email: "seeded@example.com", Role: "courier"}
	e.users.mu.Unlock()

	login("disabled@example.com").expectError(t, 401, "INVALID_CREDENTIALS")
	login("seeded@example.com").expectError(t, 401, "INVALID_CREDENTIALS")
}

// ---------- authentication & roles ----------

func TestAuthRequired(t *testing.T) {
	e := newEnv(t)
	protected := []struct{ method, path string }{
		{"POST", "/api/orders"},
		{"GET", "/api/orders/my-orders"},
		{"GET", "/api/orders/1"},
		{"POST", "/api/orders/1/cancel"},
	}
	for _, p := range protected {
		t.Run(p.method+" "+p.path, func(t *testing.T) {
			res := e.call(p.method, p.path, "", nil)
			res.expectError(t, 401, "UNAUTHORIZED")
			if res.Header.Get("WWW-Authenticate") == "" {
				t.Error("missing WWW-Authenticate header")
			}
			e.call(p.method, p.path, "garbage", nil).expectError(t, 401, "UNAUTHORIZED")
			e.call(p.method, p.path, "expired", nil).expectError(t, 401, "TOKEN_EXPIRED")
		})
	}

	req := httptest.NewRequest("GET", "/api/orders/my-orders", nil)
	req.Header.Set("Authorization", "Basic dXNlcjpwYXNz")
	rec := httptest.NewRecorder()
	e.srv.ServeHTTP(rec, req)
	if rec.Code != 401 {
		t.Errorf("Basic auth scheme: status = %d, want 401", rec.Code)
	}
}

func TestCustomerEndpointsRejectOtherRoles(t *testing.T) {
	e := newEnv(t)
	courier, _ := e.register("c@example.com", "courier")
	id := e.orders.put(model.Order{UserID: 99, Status: model.StatusPending})
	for _, role := range []string{"courier", "admin"} {
		token := courier
		if role == "admin" {
			token = "t:50:admin"
		}
		e.call("POST", "/api/orders", token, validOrder()).expectError(t, 403, "FORBIDDEN")
		e.call("GET", "/api/orders/my-orders", token, nil).expectError(t, 403, "FORBIDDEN")
		e.call("POST", fmt.Sprintf("/api/orders/%d/cancel", id), token, nil).expectError(t, 403, "FORBIDDEN")
	}
}

// ---------- create order ----------

func TestCreateOrderSuccess(t *testing.T) {
	e := newEnv(t)
	token, uid := e.register("cust@example.com", "")
	res := e.call("POST", "/api/orders", token, validOrder())
	if res.Status != 201 || !res.Body.Success {
		t.Fatalf("create failed: %d %s", res.Status, res.Raw)
	}
	d := res.data(t)
	if d["status"] != "PENDING" || int64(d["user_id"].(float64)) != uid || d["courier"] != nil {
		t.Errorf("unexpected order: %v", d)
	}
	if d["delivery_time"] != "2026-11-10T14:30:00Z" || d["pickup_location"] != "12 Tahrir Square, Cairo" {
		t.Errorf("order fields not stored as sent: %v", d)
	}
}

func TestCreateOrderUsesCallerIDNotBodyUserID(t *testing.T) {
	e := newEnv(t)
	token, uid := e.register("cust@example.com", "")
	body := validOrder()
	res := e.call("POST", "/api/orders", token, map[string]any{
		"pickup_location": body["pickup_location"], "dropoff_location": body["dropoff_location"],
		"package_details": body["package_details"], "delivery_time": body["delivery_time"],
		"user_id": 12345, "status": "DELIVERED",
	})
	d := res.data(t)
	if int64(d["user_id"].(float64)) != uid || d["status"] != "PENDING" {
		t.Errorf("client-supplied user_id/status must be ignored: %v", d)
	}
}

func TestCreateOrderValidation(t *testing.T) {
	with := func(k, v string) map[string]string {
		m := validOrder()
		m[k] = v
		return m
	}
	tests := []struct {
		name  string
		body  any
		field string
		want  string // substring of the message, "" = any
	}{
		{"all missing", map[string]string{}, "pickup_location", "required"},
		{"short pickup", with("pickup_location", "ab"), "pickup_location", "between 3 and 255"},
		{"blank dropoff", with("dropoff_location", "   "), "dropoff_location", "required"},
		{"long package", with("package_details", strings.Repeat("x", 501)), "package_details", "between 3 and 500"},
		{"missing time", with("delivery_time", ""), "delivery_time", "required"},
		{"time not ISO", with("delivery_time", "tomorrow at 5"), "delivery_time", "ISO-8601"},
		{"time without zone", with("delivery_time", "2026-11-10T14:30"), "delivery_time", "ISO-8601"},
		{"time in past", with("delivery_time", "2026-11-04T11:59:59Z"), "delivery_time", "future"},
		{"time is now", with("delivery_time", "2026-11-04T12:00:00Z"), "delivery_time", "future"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			e := newEnv(t)
			token, _ := e.register("v@example.com", "")
			res := e.call("POST", "/api/orders", token, tc.body)
			res.expectError(t, 400, "VALIDATION_ERROR")
			msg, ok := res.Body.Error.Fields[tc.field]
			if !ok || !strings.Contains(msg, tc.want) {
				t.Errorf("field %s = %q, want it to contain %q", tc.field, msg, tc.want)
			}
			if len(e.orders.orders) != 0 {
				t.Error("an order was stored despite invalid input")
			}
		})
	}
}

func TestCreateOrderAcceptsTimezoneOffsets(t *testing.T) {
	e := newEnv(t)
	token, _ := e.register("tz@example.com", "")
	res := e.call("POST", "/api/orders", token, map[string]string{
		"pickup_location": "Pickup place", "dropoff_location": "Dropoff place", "package_details": "Box",
		"delivery_time": "2026-11-10T16:30:00+02:00",
	})
	if res.Status != 201 {
		t.Fatalf("status = %d: %s", res.Status, res.Raw)
	}
	if got := res.data(t)["delivery_time"]; got != "2026-11-10T14:30:00Z" {
		t.Errorf("delivery_time = %v, want it normalised to UTC", got)
	}
}

// ---------- my orders ----------

func TestMyOrdersOnlyReturnsOwnOrdersNewestFirst(t *testing.T) {
	e := newEnv(t)
	alice, _ := e.register("alice@example.com", "")
	bob, _ := e.register("bob@example.com", "")
	for i := 0; i < 2; i++ {
		e.call("POST", "/api/orders", alice, validOrder())
	}
	e.call("POST", "/api/orders", bob, validOrder())

	res := e.call("GET", "/api/orders/my-orders", alice, nil)
	if res.Status != 200 {
		t.Fatalf("status = %d: %s", res.Status, res.Raw)
	}
	var list []map[string]any
	if err := json.Unmarshal(res.Body.Data, &list); err != nil {
		t.Fatalf("data should be an array: %s", res.Body.Data)
	}
	if len(list) != 2 {
		t.Fatalf("alice sees %d orders, want 2", len(list))
	}
	if list[0]["id"].(float64) < list[1]["id"].(float64) {
		t.Error("orders should be newest first")
	}
	if list[0]["status"] != "PENDING" {
		t.Errorf("status missing from list item: %v", list[0])
	}
}

func TestMyOrdersEmptyListIsArrayNotNull(t *testing.T) {
	e := newEnv(t)
	token, _ := e.register("empty@example.com", "")
	res := e.call("GET", "/api/orders/my-orders", token, nil)
	if res.Status != 200 || strings.TrimSpace(string(res.Body.Data)) != "[]" {
		t.Errorf("want 200 with data [], got %d %s", res.Status, res.Raw)
	}
}

func TestMyOrdersRouteIsNotTreatedAsAnOrderID(t *testing.T) {
	e := newEnv(t)
	token, _ := e.register("route@example.com", "")
	if res := e.call("GET", "/api/orders/my-orders", token, nil); res.Status != 200 {
		t.Errorf("/my-orders matched the {id} route: %d %s", res.Status, res.Raw)
	}
}

// ---------- order details ----------

func TestOrderDetailsAccessRules(t *testing.T) {
	e := newEnv(t)
	owner, ownerID := e.register("owner@example.com", "")
	other, _ := e.register("other@example.com", "")
	_, courierID := e.register("courier@example.com", "courier")
	_, otherCourierID := e.register("courier2@example.com", "courier")

	orderID := e.orders.put(model.Order{
		UserID: ownerID, CourierID: &courierID,
		Courier:        &model.CourierInfo{ID: courierID, Name: "Test Person", Phone: "01012345678"},
		PickupLocation: "A place", DropoffLocation: "B place", PackageDetails: "Box",
		Status: model.StatusInTransit,
	})
	path := fmt.Sprintf("/api/orders/%d", orderID)

	res := e.call("GET", path, owner, nil)
	if res.Status != 200 {
		t.Fatalf("owner: %d %s", res.Status, res.Raw)
	}
	courier, _ := res.data(t)["courier"].(map[string]any)
	if courier == nil || courier["name"] != "Test Person" || courier["phone"] != "01012345678" {
		t.Errorf("courier info missing from order details: %s", res.Raw)
	}

	e.call("GET", path, other, nil).expectError(t, 403, "FORBIDDEN")
	if r := e.call("GET", path, fmt.Sprintf("t:%d:courier", courierID), nil); r.Status != 200 {
		t.Errorf("assigned courier should see the order, got %d", r.Status)
	}
	e.call("GET", path, fmt.Sprintf("t:%d:courier", otherCourierID), nil).expectError(t, 403, "FORBIDDEN")
	if r := e.call("GET", path, "t:1000:admin", nil); r.Status != 200 {
		t.Errorf("admin should see any order, got %d", r.Status)
	}
}

func TestOrderDetailsErrors(t *testing.T) {
	e := newEnv(t)
	token, _ := e.register("d@example.com", "")
	e.call("GET", "/api/orders/9999", token, nil).expectError(t, 404, "ORDER_NOT_FOUND")
	for _, bad := range []string{"abc", "0", "-5", "1.5", "99999999999999999999"} {
		e.call("GET", "/api/orders/"+bad, token, nil).expectError(t, 400, "INVALID_ID")
	}
}

func TestOrderDetailsWithoutCourierHasNullCourier(t *testing.T) {
	e := newEnv(t)
	token, uid := e.register("nc@example.com", "")
	id := e.orders.put(model.Order{UserID: uid, Status: model.StatusPending})
	res := e.call("GET", fmt.Sprintf("/api/orders/%d", id), token, nil)
	if v, present := res.data(t)["courier"]; !present || v != nil {
		t.Errorf("courier should be present and null: %s", res.Raw)
	}
}

// ---------- cancel ----------

func TestCancelPendingOrder(t *testing.T) {
	e := newEnv(t)
	token, _ := e.register("cancel@example.com", "")
	created := e.call("POST", "/api/orders", token, validOrder()).data(t)
	id := int64(created["id"].(float64))
	path := fmt.Sprintf("/api/orders/%d/cancel", id)

	res := e.call("POST", path, token, nil)
	if res.Status != 200 || res.data(t)["status"] != "CANCELLED" {
		t.Fatalf("cancel failed: %d %s", res.Status, res.Raw)
	}
	if got := e.orders.status(id); got != model.StatusCancelled {
		t.Errorf("stored status = %s, want CANCELLED", got)
	}
	// Cancelling again is a conflict, not a success.
	e.call("POST", path, token, nil).expectError(t, 409, "ORDER_NOT_CANCELLABLE")
}

func TestCancelRefusedOnceOrderIsInProgress(t *testing.T) {
	e := newEnv(t)
	token, uid := e.register("late@example.com", "")
	for _, st := range []string{model.StatusPickedUp, model.StatusInTransit, model.StatusDelivered} {
		id := e.orders.put(model.Order{UserID: uid, Status: st})
		res := e.call("POST", fmt.Sprintf("/api/orders/%d/cancel", id), token, nil)
		res.expectError(t, 409, "ORDER_NOT_CANCELLABLE")
		if !strings.Contains(res.Body.Error.Message, st) {
			t.Errorf("message should mention the current status %s: %q", st, res.Body.Error.Message)
		}
		if e.orders.status(id) != st {
			t.Errorf("status of a %s order must not change", st)
		}
	}
}

func TestCancelOtherUsersOrderIsForbidden(t *testing.T) {
	e := newEnv(t)
	_, ownerID := e.register("o@example.com", "")
	intruder, _ := e.register("i@example.com", "")
	id := e.orders.put(model.Order{UserID: ownerID, Status: model.StatusPending})
	e.call("POST", fmt.Sprintf("/api/orders/%d/cancel", id), intruder, nil).expectError(t, 403, "FORBIDDEN")
	if e.orders.status(id) != model.StatusPending {
		t.Error("someone else's order was cancelled")
	}
}

func TestCancelNotFoundAndBadID(t *testing.T) {
	e := newEnv(t)
	token, _ := e.register("nf@example.com", "")
	e.call("POST", "/api/orders/777/cancel", token, nil).expectError(t, 404, "ORDER_NOT_FOUND")
	e.call("POST", "/api/orders/abc/cancel", token, nil).expectError(t, 400, "INVALID_ID")
}

func TestCancelLosesRaceAgainstCourier(t *testing.T) {
	// The handler sees PENDING, but by the time CancelPending runs a courier has
	// picked the order up: the store reports ErrNotCancellable and we answer 409.
	e := newEnv(t)
	token, uid := e.register("race@example.com", "")
	id := e.orders.put(model.Order{UserID: uid, Status: model.StatusPending})
	raced := &racingOrders{fakeOrders: e.orders}
	e.h.orders = raced
	res := e.call("POST", fmt.Sprintf("/api/orders/%d/cancel", id), token, nil)
	res.expectError(t, 409, "ORDER_NOT_CANCELLABLE")
	if e.orders.status(id) != model.StatusPickedUp {
		t.Error("courier's status change must survive")
	}
}

type racingOrders struct{ *fakeOrders }

func (r *racingOrders) CancelPending(ctx context.Context, orderID, userID int64) error {
	r.mu.Lock()
	o := r.orders[orderID]
	o.Status = model.StatusPickedUp
	r.orders[orderID] = o
	r.mu.Unlock()
	return r.fakeOrders.CancelPending(ctx, orderID, userID)
}

// ---------- infrastructure errors ----------

func TestInfrastructureErrorsMapToCleanResponses(t *testing.T) {
	tests := []struct {
		name   string
		err    error
		status int
		code   string
	}{
		{"query timeout", fmt.Errorf("query: %w", context.DeadlineExceeded), 503, "DATABASE_TIMEOUT"},
		{"database unreachable", fmt.Errorf("%w: connection refused", apperr.ErrUnavailable), 503, "SERVICE_UNAVAILABLE"},
		{"unexpected failure", errors.New("Error 1146: Table 'x.y' doesn't exist"), 500, "INTERNAL_ERROR"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			e := newEnv(t)
			token, _ := e.register("infra@example.com", "")

			e.orders.err = tc.err
			res := e.call("GET", "/api/orders/my-orders", token, nil)
			res.expectError(t, tc.status, tc.code)
			if strings.Contains(res.Raw, "1146") || strings.Contains(res.Raw, "connection refused") {
				t.Errorf("internal details leaked to the client: %s", res.Raw)
			}

			e.users.err = tc.err
			e.call("POST", "/api/auth/login", "", map[string]string{"email": "infra@example.com", "password": "Passw0rd123"}).
				expectError(t, tc.status, tc.code)
		})
	}
}

// ---------- misc ----------

func TestUnknownRouteReturnsJSON404(t *testing.T) {
	newEnv(t).call("GET", "/api/nope", "", nil).expectError(t, 404, "NOT_FOUND")
}

func TestHealth(t *testing.T) {
	e := newEnv(t)
	if res := e.call("GET", "/health", "", nil); res.Status != 200 || res.data(t)["status"] != "ok" {
		t.Errorf("health: %d %s", res.Status, res.Raw)
	}
	e.h.Ping = func(context.Context) error { return errors.New("db down") }
	e.call("GET", "/health", "", nil).expectError(t, 503, "SERVICE_UNAVAILABLE")
}

func TestCORS(t *testing.T) {
	e := newEnv(t)

	req := httptest.NewRequest("OPTIONS", "/api/orders", nil)
	req.Header.Set("Origin", "http://localhost:4200")
	req.Header.Set("Access-Control-Request-Method", "POST")
	req.Header.Set("Access-Control-Request-Headers", "authorization,content-type")
	rec := httptest.NewRecorder()
	e.srv.ServeHTTP(rec, req)
	if rec.Code != 204 || rec.Header().Get("Access-Control-Allow-Origin") != "http://localhost:4200" {
		t.Errorf("preflight: %d, headers %v", rec.Code, rec.Header())
	}
	if !strings.Contains(rec.Header().Get("Access-Control-Allow-Headers"), "Authorization") {
		t.Error("Authorization header must be allowed for the bearer token")
	}

	req = httptest.NewRequest("GET", "/health", nil)
	req.Header.Set("Origin", "http://evil.example")
	rec = httptest.NewRecorder()
	e.srv.ServeHTTP(rec, req)
	if rec.Header().Get("Access-Control-Allow-Origin") != "" {
		t.Error("an origin that is not allow-listed must not get CORS headers")
	}
}
