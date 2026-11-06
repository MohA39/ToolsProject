# Courier logistics backend

Go and MySQL backend of the package tracker, split into an identity service and an orders service. Uses `net/http`, `database/sql`, the MySQL driver and `golang-jwt`. The frontend is a separate project.

## Services in this repository

The backend is two services. They share one MySQL database, but each service only reads and writes its own tables.

| Service | Code | Port | Features | Owns |
| --- | --- | --- | --- | --- |
| Identity | `cmd/identity-service`, `internal/identity` | 8081 | #1 register, #2 login. See [docs/identity-service.md](docs/identity-service.md). | `users` |
| Orders | `cmd/server`, `internal/api` | 8080 | #4 create order, #5 my orders, #6 order details and cancel, #7–#10 courier and admin, described in this file | `orders`, `order_status_history` |

How they talk to each other:

* **Token:** login on the identity service returns a JWT with the user's id (`sub`) and `role`, made with `internal/auth`. The orders service checks the token itself with the shared `JWT_SECRET`, so it doesn't need to call the identity service or read `users` to know who is calling.
* **User details:** when the orders service needs to know about a user (a courier's name and phone for order details, whether a courier is active before assigning, the courier list for admins), it calls the identity service: `GET /internal/users/{id}` and `GET /internal/couriers`, with the shared `INTERNAL_API_KEY` in the `X-Internal-Key` header. If the identity service is down, those requests answer **503** and everything else keeps working.
* **Trade-off:** a disabled account can't log in again, but a token it already has works until it expires.

Shared code: `internal/auth` (token format) and `internal/cors`. Each service has its own image (`Dockerfile.identity` and `Dockerfile`). `docker compose up --build -d` starts MySQL and both services. Put `JWT_SECRET` and `INTERNAL_API_KEY` in a `.env` file first (see `.env.example`).

## Run with Docker

Requires Docker Desktop with its engine running. From this folder in PowerShell:

```powershell
$env:JWT_SECRET = 'local-demo-secret-change-before-deployment-123'
$env:INTERNAL_API_KEY = 'local-demo-internal-key-123'
docker compose up --build -d
docker compose logs orders identity
```

The orders service runs at `http://localhost:8080` and the identity service at `http://localhost:8081`. MySQL runs on `localhost:3306`. Database credentials in Compose are for local development. Schema and sample data are loaded **only when the MySQL volume is first created**. `docker compose down` stops the services and keeps the data.

If a local MySQL server already uses port 3306, set `MYSQL_PORT=3307` in a `.env` file before starting Compose. The container database will then be reachable at `localhost:3307`; the API still uses `db:3306` internally. Use the chosen host port in any local MySQL connection or `MYSQL_TEST_DSN`.

You can also store `JWT_SECRET` in `.env` so it persists across PowerShell sessions. This file is ignored by Git. If `docker compose exec orders ...` reports that the service is not running, run `docker compose up -d` and check its output, then `docker compose ps -a`. Empty API logs can mean startup failed before the API container ran.

Generate tokens for the seeded admin and courier:

```powershell
docker compose exec orders devtoken -user 1 -role admin
docker compose exec orders devtoken -user 2 -role courier
```

Tokens expire after one hour. Send them as `Authorization: Bearer <token>`.

## Run without Docker

Requires Go 1.23 or later and MySQL 8.0.16 or later (MySQL 8.4 recommended). Create a database and a local application account in MySQL:

```sql
CREATE DATABASE package_tracker CHARACTER SET utf8mb4;
CREATE USER 'tracker'@'localhost' IDENTIFIED BY 'tracker_dev';
GRANT SELECT, INSERT, UPDATE, DELETE ON package_tracker.* TO 'tracker'@'localhost';
```

Start the MySQL CLI from this project folder using an account that can create tables, then load the schema and optional demo data:

```sql
USE package_tracker;
SOURCE database/schema.sql;
SOURCE database/seed.sql;
```

Set environment variables in PowerShell:

```powershell
$env:MYSQL_DSN = 'tracker:tracker_dev@tcp(127.0.0.1:3306)/package_tracker?parseTime=true&loc=UTC'
$env:JWT_SECRET = 'local-demo-secret-change-before-deployment-123'
$env:JWT_ISSUER = 'package-tracker'
$env:INTERNAL_API_KEY = 'local-demo-internal-key-123'
go mod download
go run ./cmd/identity-service   # in its own terminal
go run ./cmd/server             # in another terminal
```

In another terminal with the same JWT environment variables:

```powershell
go run ./cmd/devtoken -user 1 -role admin
go run ./cmd/devtoken -user 2 -role courier
```

`.env.example` lists configuration values. The Go executable reads shell environment variables; Docker Compose also supports a `.env` file. `HTTP_ADDR` defaults to `:8080`, `IDENTITY_HTTP_ADDR` to `:8081`, and `IDENTITY_URL` (where the orders service finds the identity service) to `http://localhost:8081`.

## Endpoints

Orders service endpoints. All of them require authentication and the role shown. Send request bodies as JSON. Register and login are on the identity service, see [docs/identity-service.md](docs/identity-service.md).

| Method | Path | Role | Body / query |
| --- | --- | --- | --- |
| POST | `/api/orders` | user | `{"pickup_location":"12 Tahrir Sq, Cairo","dropoff_location":"45 Nile Corniche, Giza","package_details":"Small box","delivery_time":"2026-11-10T14:30:00Z"}` |
| GET | `/api/orders/my-orders` | user | `page`, `limit` |
| GET | `/api/orders/{id}` | owner, assigned courier, admin | No body; includes `courier` (name and phone) or `null` |
| POST | `/api/orders/{id}/cancel` | user (owner) | No body; only while `PENDING` |
| GET | `/api/courier/orders` | courier | `page`, `limit`, `status` |
| PATCH | `/api/courier/orders/{id}/response` | courier | `{"response":"accept"}` or `{"response":"decline"}` |
| PATCH | `/api/courier/orders/{id}/status` | courier | `{"status":"PICKED_UP","note":"Collected package"}` |
| GET | `/api/admin/orders` | admin | `page`, `limit`, `status`, `courier_id`, `user_id` |
| PATCH | `/api/admin/orders/{id}/status` | admin | `{"status":"CANCELLED","note":"Customer requested cancellation"}` |
| DELETE | `/api/admin/orders/{id}` | admin | No body |
| GET | `/api/admin/couriers` | admin | No query needed |
| POST | `/api/admin/orders/{id}/assign` | admin | `{"courier_id":2}` |

Lists default to page 1 and 20 results, with at most 100 results per page. Pages are limited to 1,000,000. Orders sort by ID descending. Filters match exact values. Courier order queries always restrict results to the authenticated courier, regardless of query parameters. Courier IDs and roles come from authentication, never from a request body.

Order lists return `{"orders":[...],"page":1,"limit":20,"total":3}`. Mutations except deletion return `{"order":{...}}`. The courier list returns `{"couriers":[...]}`, with contact details and `active_orders` for dispatch decisions. Empty lists are `[]`. Timestamps use UTC.

Successful reads and updates return **200**. Deletion returns **204** with no body. Errors use `{"error":"message"}`:

- **400**: malformed JSON, unknown body fields, invalid IDs, filters or status values; invalid/inactive target courier.
- **401**: missing, invalid or expired token.
- **403**: wrong role or an order assigned to someone else.
- **404**: order does not exist.
- **409**: invalid transition, assignment not yet accepted, duplicate response or conflicting assignment.
- **500**: unexpected database/server failure; details are logged on the server.
- **503**: the identity service can't be reached (only for requests that need user details).

## Order rules

The delivery status and assignment status are separate fields.

```text
Delivery:    PENDING -> PICKED_UP -> IN_TRANSIT -> DELIVERED
Assignment:  UNASSIGNED -> PENDING -> ACCEPTED
                            |
                          decline -> UNASSIGNED
```

- Couriers must accept an assignment before updating delivery status. Only the next delivery status is allowed; skipping, reversing, repeating and courier cancellation return 409.
- A decline clears `courier_id`. Only an unanswered assignment can be declined. The order keeps its delivery status and becomes available for admin assignment again.
- Admins can assign any active courier, including one with existing work. Assignment and reassignment set `assignment_status` to `PENDING`; the new courier must accept. Reassignment keeps delivery progress. The previous courier immediately loses access.
- Assigning the same courier again returns 409. Delivered and cancelled orders cannot be assigned or answered.
- Admins can override to any of `PENDING`, `PICKED_UP`, `IN_TRANSIT`, `DELIVERED`, `CANCELLED`, including reopening a terminal order. Repeating the current status returns 409. Overrides keep the current assignment and its acceptance state.
- Every actual status change records the old/new status, actor, timestamp and optional note (maximum 500 characters) in `order_status_history`. The update and history insert commit together. Row locks serialize changes to the same order.
- Admin deletion permanently removes the order and its status history through `ON DELETE CASCADE`.

The order count and page are separate read queries, so totals can change during concurrent activity. There is no courier capacity limit, notification service, assignment history or history-reading endpoint in this part.

## Tokens and schema

The identity service's login issues **HS256** JWTs with `internal/auth.NewToken`: the user ID as a string in `sub`, the user's `role` (`user`, `courier` or `admin`), the configured `iss` and a future `exp`. The orders service checks them with `internal/auth.Parse` and takes the user ID and role from the token. The JWT secret must have at least 32 characters and must match across both services. Tokens with a different signing algorithm, an unknown role or no expiry are rejected.

`RequireRole("courier")` and `RequireRole("admin")` run after authentication. Admins use their own endpoints; they do not impersonate couriers.

`database/schema.sql` is shared by both services. User IDs in `orders` reference `users.id`; courier accounts have `role='courier'` and `is_active=TRUE`. New orders default to `PENDING` / `UNASSIGNED`. Seeded accounts have a NULL password hash, so they can't log in on the identity service; use the local token helper for them, or register new accounts.

`cmd/devtoken` is a developer CLI with access to the shared secret, not a public login API. Keep the secret out of Git.

## Postman smoke test

Import `postman/Student2.postman_collection.json`. Set `admin_token` from user 1 and `courier_token` from user 2. With fresh seed data, run the collection in order. It covers dispatch, reassignment, decline, acceptance, all three courier transitions, admin override and deletion. Each request checks its expected status.

The collection changes sample orders and deletes order 1. Use a fresh development database for another full run, or adjust the collection IDs to new orders.

## Tests

```powershell
go test ./...
go vet ./...
```

MySQL integration tests create a uniquely named test database, load the schema/seed, and drop that database on completion. Use a test server account with CREATE/DROP DATABASE privileges. They do not reset the database named in the DSN.

For the local Compose MySQL instance:

```powershell
$env:MYSQL_TEST_DSN = 'root:root_dev@tcp(127.0.0.1:3306)/?parseTime=true'
go test -tags=integration ./... -count=1 -v
```

These tests run both services together and exercise registration and login, every route's role guard, ownership, filtering, pagination, responses, reassignment, the full delivery flow, admin overrides, deletion, validation, audit rollback and concurrent duplicate updates.

Library references: [Go HTTP routing](https://pkg.go.dev/net/http), [MySQL driver](https://github.com/go-sql-driver/mysql), [JWT parsing](https://pkg.go.dev/github.com/golang-jwt/jwt/v5).
