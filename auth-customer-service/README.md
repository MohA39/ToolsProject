# Auth & Customer Service

Part 1 of the Package Tracker backend (Go + MySQL). It handles
**user registration, login with JWT, and the customer side of orders**.
In the team repository it lives in the `auth-customer-service/` folder (its own Go module);
the courier/admin service in the repository root is the other part. Both use one MySQL database.

| Feature | Endpoint |
|---|---|
| #1 User registration | `POST /api/auth/register` |
| #2 User login | `POST /api/auth/login` |
| #4 Create order | `POST /api/orders` |
| #5 My orders | `GET /api/orders/my-orders` |
| #6 Order details / cancel | `GET /api/orders/{id}` · `POST /api/orders/{id}/cancel` |
| (ops) health check | `GET /health` |

## Quick start

You need **Go 1.22+** and **MySQL 8** (Docker is the easiest way to get MySQL).

```bash
docker compose up -d          # MySQL on :3307 (open Docker Desktop first; skip if you use your own MySQL)
cp .env.example .env          # then check the values, especially JWT_SECRET
go mod tidy                   # first time only: downloads the dependencies
go test ./...                 # unit tests
go run ./cmd/server           # starts on http://localhost:8081
```

```bash
curl http://localhost:8081/health
```

The server creates the database (if missing) and all tables on startup, and
retries for about a minute while MySQL is still booting. If `ADMIN_EMAIL` and
`ADMIN_PASSWORD` are set in `.env`, an admin account is created on first start.

### Troubleshooting

| Symptom | Cause and fix |
|---|---|
| `Cannot connect to the Docker daemon` | Docker Desktop is not running. Open it, wait until it says it is running, then `docker compose up -d` again. |
| `Error 1045 ... Access denied for user 'root'` | The password in `.env` is not the one MySQL expects. A MySQL that is already installed on your computer also answers on port 3306. Use the Docker one: `DB_PORT=3307`, `DB_PASSWORD=rootpassword`. To use the installed MySQL instead, put its own port, user and password in `.env`. The server stops at once on this error instead of retrying. |
| `waiting for MySQL ... connection refused` | MySQL is not up yet (the server retries for about a minute) or the container is not running. Check `docker compose ps`. |
| `JWT_SECRET must be set and at least 32 characters` | Set `JWT_SECRET` in `.env` (the courier/admin service also needs 32+, and the same value). |
| `address already in use` on 8081 | Another program uses that port. Change `PORT` in `.env`. |

### Configuration (`.env`)

| Variable | Default | Notes |
|---|---|---|
| `PORT` | `8081` | |
| `DB_HOST` / `DB_PORT` / `DB_USER` / `DB_PASSWORD` / `DB_NAME` | `127.0.0.1` / `3306` / `root` / *(empty)* / `package_tracker` | `.env.example` sets `DB_PORT=3307` and `DB_PASSWORD=rootpassword` to match `docker-compose.yml` |
| `DB_TIMEOUT_SECONDS` | `5` | per-query timeout; a timeout becomes a `503 DATABASE_TIMEOUT` |
| `JWT_SECRET` | **required** | min. 32 chars, **same value in both services** |
| `JWT_ISSUER` | `package-tracker` | the token's `iss`; **same value in both services** |
| `JWT_TTL_HOURS` | `24` | |
| `CORS_ALLOWED_ORIGINS` | `http://localhost:4200` | comma-separated, for the Angular app |
| `ADMIN_NAME` / `ADMIN_EMAIL` / `ADMIN_PASSWORD` | unset | optional admin seed; use an email that is not in the team's `seed.sql` (`admin@example.com` there has no password) |

## Response format

Every response uses the same envelope.

```json
{ "success": true,  "data": { }, "error": null }
{ "success": false, "data": null, "error": { "code": "VALIDATION_ERROR", "message": "...", "fields": { "email": "must be a valid email address" } } }
```

`fields` is only present for validation errors. All JSON keys are `snake_case`
and all timestamps are ISO-8601 in UTC.

## API reference

Protected endpoints need `Authorization: Bearer <token>`.

### `POST /api/auth/register` — public
```json
{ "name": "Sara Ahmed", "email": "sara@example.com", "phone": "01012345678", "password": "Passw0rd123", "role": "user" }
```
* `name` 2–100 chars · `email` valid, stored lower-case · `phone` 8–15 digits, optional leading `+`
* `password` 8–72 bytes with at least one letter and one number (hashed with bcrypt)
* `role` optional: `user` (default) or `courier`. **`admin` is rejected**; admins come from the `ADMIN_*` seed.
* **201** → the user (`id, name, email, phone, role, created_at`); never the password.
* Errors: `400 VALIDATION_ERROR` · `409 EMAIL_ALREADY_EXISTS`

### `POST /api/auth/login` — public
```json
{ "email": "sara@example.com", "password": "Passw0rd123" }
```
* **200** → `{ "token": "<jwt>", "token_type": "Bearer", "expires_at": "...", "user": { ... } }`
* Errors: `400 VALIDATION_ERROR` · `401 INVALID_CREDENTIALS` (same message for unknown email and wrong password)

### `POST /api/orders` — role `user`
```json
{ "pickup_location": "12 Tahrir Sq, Cairo", "dropoff_location": "45 Nile Corniche, Giza",
  "package_details": "Small box", "delivery_time": "2026-11-10T14:30:00Z" }
```
* `delivery_time` must be RFC 3339 **with a timezone** and in the future. From Angular use `new Date(value).toISOString()`.
* **201** → the order with `status: "PENDING"` and `courier: null`. The owner always comes from the token, never from the body.
* Errors: `400 VALIDATION_ERROR` (all bad fields reported at once) · `401` · `403 FORBIDDEN`

### `GET /api/orders/my-orders` — role `user`
* **200** → array of the caller's orders, newest first (`[]` when there are none).

### `GET /api/orders/{id}` — any signed-in user
```json
{ "id": 7, "user_id": 3, "status": "IN_TRANSIT", "pickup_location": "...", "dropoff_location": "...",
  "package_details": "...", "delivery_time": "...", "created_at": "...", "updated_at": "...",
  "courier": { "id": 5, "name": "Omar", "phone": "01198765432" } }
```
* Visible to the customer who owns it, the courier it is assigned to, and admins.
* Errors: `400 INVALID_ID` · `403 FORBIDDEN` · `404 ORDER_NOT_FOUND`

### `POST /api/orders/{id}/cancel` — role `user`, owner only
* Only `PENDING` orders can be cancelled. **200** → the order with `status: "CANCELLED"`.
* Errors: `403 FORBIDDEN` · `404 ORDER_NOT_FOUND` · `409 ORDER_NOT_CANCELLABLE`
* The status check happens inside the SQL `UPDATE`, so a courier picking the order up at the same moment cannot be overwritten.

### Error codes

| HTTP | `error.code` | When |
|---|---|---|
| 400 | `VALIDATION_ERROR` | invalid or missing fields |
| 400 | `INVALID_JSON` / `INVALID_ID` | malformed body / bad `{id}` |
| 401 | `UNAUTHORIZED` / `TOKEN_EXPIRED` / `INVALID_CREDENTIALS` | no, bad or expired token / wrong login |
| 403 | `FORBIDDEN` | wrong role, or not your order |
| 404 | `ORDER_NOT_FOUND` / `NOT_FOUND` | unknown order / unknown route |
| 409 | `EMAIL_ALREADY_EXISTS` / `ORDER_NOT_CANCELLABLE` | conflicts |
| 413 | `PAYLOAD_TOO_LARGE` | body over 1 MiB |
| 500 | `INTERNAL_ERROR` | unexpected failure (details only in the server log) |
| 503 | `DATABASE_TIMEOUT` / `SERVICE_UNAVAILABLE` | database slow or unreachable |

## Sharing the database and tokens with the courier/admin service

Both services use **one MySQL database** (`package_tracker`) and these agreements:

* **Schema:** the team's `database/schema.sql` (`users`, `orders`, `order_status_history`).
  `internal/store/mysqlstore/migrations/001_init.sql` is the same schema with `IF NOT EXISTS`, so this
  service can start on an empty database or on the one the team's `compose.yaml` created.
  **If `schema.sql` changes, change `001_init.sql` the same way.**
  * Order creation writes no history row; `order_status_history` gets one row per status *change*
    (this service writes `PENDING → CANCELLED` when a customer cancels).
  * `users.password_hash` can be `NULL` (the demo seed has no passwords). Those accounts cannot log in here;
    register a new account or use the other service's `devtoken` helper. `is_active = FALSE` also blocks login.
* **JWT:** HS256 signed with the shared `JWT_SECRET` (32+ characters). Claims:

  | claim | value |
  |---|---|
  | `sub` | the user ID as a string, e.g. `"7"` |
  | `iss` | `JWT_ISSUER` (default `package-tracker`) |
  | `exp` | expiry (24 h by default) |
  | `role` | `user`, `courier` or `admin`; the courier/admin service ignores it and reads the role from MySQL |

  `internal/auth/auth_test.go` checks a token with the same rules as the other service's `auth.UserID`.
* **Responses:** the envelope and error codes above (the other service uses `{"error": "..."}`; the Angular app should handle both).
* **Times:** store UTC. Pass explicit UTC timestamps in `INSERT`/`UPDATE` instead of relying on
  `CURRENT_TIMESTAMP`, which uses the MySQL server's timezone.
* **Ports:** this service `8081`; the courier/admin service `8080`. The Angular app calls both, so each needs CORS for `http://localhost:4200`.

### Running against the team's database

The team's `compose.yaml` starts MySQL with the schema and demo data (a MySQL already installed on your
computer uses port 3306, so set `MYSQL_PORT=3307` in the repository's `.env` first). Then in `.env` of this service:

```
DB_PORT=3307
DB_USER=tracker
DB_PASSWORD=tracker_dev
```

## Project layout

```
cmd/server/                 main: config, DB, wiring, graceful shutdown
internal/handler/           endpoints, validation, routes
internal/middleware/        Authenticate, RequireRole, CORS, panic recovery, request log
internal/auth/              JWT (golang-jwt) and bcrypt
internal/store/             interfaces the handlers depend on
internal/store/mysqlstore/  MySQL implementation, SQL, schema migration
internal/httpx/             response envelope and error-to-HTTP mapping
internal/apperr, identity, model, config
```
