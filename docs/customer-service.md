# Customer service (accounts and customer orders)

Go service for features #1, #2, #4, #5 and #6: registration, login with JWT, and the customer side of orders. It runs on port **8081** next to the courier/admin service (port 8080, features #7 to #10). It is written the same way as the courier/admin service and shares its code in `internal/api`: the login check, JSON helpers, errors, the order model and the row locking for order changes.

| Feature | Endpoint | Who |
|---|---|---|
| #1 User registration | `POST /api/auth/register` | anyone |
| #2 User login | `POST /api/auth/login` | anyone |
| #4 Create order | `POST /api/orders` | user |
| #5 My orders | `GET /api/orders/my-orders` | user |
| #6 Order details | `GET /api/orders/{id}` | the owner, the assigned courier, admins |
| #6 Cancel order | `POST /api/orders/{id}/cancel` | the owner, only while `PENDING` |
| health check | `GET /health` | anyone |

## Run it

Everything in Docker (MySQL, both services). Open Docker Desktop first.

```bash
cp .env.example .env          # then check JWT_SECRET (32+ characters)
docker compose up --build -d
curl http://localhost:8081/health
```

Only this service on your computer, with MySQL in Docker. Like the courier/admin server, it reads environment variables and does not load `.env` by itself:

```bash
docker compose up -d db
set -a; source .env; set +a   # put the MYSQL_DSN value in quotes in .env for this
go run ./cmd/customer-service
```

If a MySQL installed on your computer already uses port 3306, set `MYSQL_PORT=3307` in `.env` and use port 3307 in `MYSQL_DSN`. The schema and demo data are loaded only when the MySQL volume is created for the first time.

| Variable | Default | Notes |
|---|---|---|
| `MYSQL_DSN` | required | same as the courier/admin service |
| `JWT_SECRET` | required | 32+ characters, same in both services |
| `JWT_ISSUER` | `package-tracker` | same in both services |
| `CUSTOMER_HTTP_ADDR` | `:8081` | |
| `CORS_ALLOWED_ORIGINS` | `http://localhost:4200` | comma-separated, for the Angular app |
| `ADMIN_EMAIL` / `ADMIN_PASSWORD` / `ADMIN_NAME` / `ADMIN_PHONE` | unset | optional admin account created at startup; don't use `admin@example.com`, `seed.sql` already has it without a password |

## Requests and responses

Send JSON bodies; unknown fields are rejected. Protected endpoints need `Authorization: Bearer <token>`. Errors look like the courier/admin service's: `{"error":"message"}`. Times are UTC.

**Register** `POST /api/auth/register`
```json
{ "name": "Sara Ahmed", "email": "sara@example.com", "phone": "01012345678", "password": "Passw0rd123", "role": "user" }
```
Name 2–100 characters, a valid email (saved in lower case), phone 8–15 digits (may start with `+`), password 8–72 characters with a letter and a number. `role` is `user` (default) or `courier`; `admin` is refused. **201** `{"user": {"id", "name", "email", "phone", "role", "created_at"}}`. The password hash is never sent. **409** if the email is taken.

**Login** `POST /api/auth/login` with `{"email", "password"}`. **200** `{"token", "token_type": "Bearer", "expires_at", "user"}`. The token is valid for 24 hours and also works on the courier/admin service. **401** `invalid email or password` for a wrong email, a wrong password, a demo account without a password or a disabled account, so nobody can tell which emails exist.

**Create order** `POST /api/orders`
```json
{ "pickup_location": "12 Tahrir Sq, Cairo", "dropoff_location": "45 Nile Corniche, Giza",
  "package_details": "Small box", "delivery_time": "2026-11-10T14:30:00Z" }
```
Locations 3–255 characters, details 3–500, `delivery_time` with a timezone and in the future (from Angular: `new Date(value).toISOString()`). The owner comes from the token. **201** `{"order": {...}}` with `status: "PENDING"` and `assignment_status: "UNASSIGNED"`.

**My orders** `GET /api/orders/my-orders?page=1&limit=20`. **200** `{"orders": [...], "page", "limit", "total"}`, newest first, the same paging as the courier/admin lists.

**Order details** `GET /api/orders/{id}`. **200** `{"order": {...order fields..., "courier": {"id", "name", "phone"} or null}}`. **403** for someone else's order, **404** if it doesn't exist.

**Cancel** `POST /api/orders/{id}/cancel`, no body. **200** `{"order": {...}}` with `status: "CANCELLED"`, and a `PENDING → CANCELLED` row in `order_status_history`. **403** if it isn't your order, **409** if it isn't `PENDING` any more. The order row is locked while it changes, so a courier picking it up at the same moment can't be overwritten.

Status codes: **400** bad input, **401** no, bad or expired token (or a disabled account), **403** wrong role or not your order, **404** no such order, **409** conflict, **500** unexpected error (details only in the server log).

## Tests

```bash
go test ./...                                   # no database needed
MYSQL_TEST_DSN='root:root_dev@tcp(127.0.0.1:3307)/?parseTime=true' \
  go test -tags=integration ./internal/api -count=1 -v
```

The integration tests (`customer_integration_test.go`) create their own database from `schema.sql` and `seed.sql`, run register, login, every order endpoint, the role and owner checks, cancelling, a disabled account and the admin from the settings, then drop the database. Use the MySQL port from your `.env` in `MYSQL_TEST_DSN`.

## Code

```
cmd/customer-service/main.go        settings, database, admin account, graceful shutdown
internal/api/customer.go            routes, CORS, health check
internal/api/accounts.go            register, login, admin account
internal/api/customer_orders.go     create, my orders, details, cancel
internal/api/customer_test.go       tests without a database
internal/api/customer_integration_test.go   tests with MySQL
Dockerfile.customer                 image for this service
```
Shared with the courier/admin service: `internal/api/server.go` (login check, roles, JSON, errors), `models.go` (order model), `orders.go` (`changeOrder` row locking), `lists.go` (paging), `internal/auth` (tokens) and `database/` (schema and demo data).
