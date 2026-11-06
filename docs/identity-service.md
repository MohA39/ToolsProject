# Identity service

Go service for features #1 and #2: registration and login. It runs on port **8081**, owns the `users` table, and is the only service that reads or writes it. The orders service (port 8080, features #4 to #10) gets user details from this service's `/internal` endpoints. See "Services in this repository" in the README for how the two fit together.

| Endpoint | Who | What |
|---|---|---|
| `POST /api/auth/register` | anyone | create an account (#1) |
| `POST /api/auth/login` | anyone | get a token (#2) |
| `GET /health` | anyone | is the service and its database up |
| `GET /internal/users/{id}` | orders service only | one user's id, name, email, phone, role, is_active |
| `GET /internal/couriers` | orders service only | the active couriers |

## Run it

`docker compose up --build -d` starts MySQL, this service and the orders service. Put `JWT_SECRET` and `INTERNAL_API_KEY` in `.env` first (see `.env.example`). Then `curl http://localhost:8081/health`.

Without Docker for the service (MySQL still in Docker), set the variables in your shell and run `go run ./cmd/identity-service`.

| Variable | Default | Notes |
|---|---|---|
| `MYSQL_DSN` | required | same database as the orders service |
| `JWT_SECRET` | required | 32+ characters, same in both services |
| `JWT_ISSUER` | `package-tracker` | same in both services |
| `INTERNAL_API_KEY` | required | 16+ characters, same in both services; protects `/internal` |
| `IDENTITY_HTTP_ADDR` | `:8081` | |
| `CORS_ALLOWED_ORIGINS` | `http://localhost:4200` | comma-separated, for the Angular app |
| `ADMIN_EMAIL` / `ADMIN_PASSWORD` / `ADMIN_NAME` / `ADMIN_PHONE` | unset | optional admin account created at startup; don't use `admin@example.com`, `seed.sql` already has it without a password |

## Requests and responses

JSON bodies, unknown fields are rejected. Errors look like the orders service's: `{"error":"message"}`.

**Register** `POST /api/auth/register`
```json
{ "name": "Sara Ahmed", "email": "sara@example.com", "phone": "01012345678", "password": "Passw0rd123", "role": "user" }
```
Name 2–100 characters, a valid email (saved in lower case), phone 8–15 digits (may start with `+`), password 8–72 characters with a letter and a number. `role` is `user` (default) or `courier`; `admin` is refused. **201** `{"user": {"id", "name", "email", "phone", "role", "created_at"}}`, never the password hash. **409** if the email is taken.

**Login** `POST /api/auth/login` with `{"email", "password"}`. **200** `{"token", "token_type": "Bearer", "expires_at", "user"}`. The token is valid for 24 hours and has the user's id (`sub`) and `role`, so the orders service can use it without calling this service. **401** `invalid email or password` for a wrong email, a wrong password, a demo account without a password or a disabled account, so nobody can tell which emails exist.

**Internal** endpoints need the header `X-Internal-Key: <INTERNAL_API_KEY>`, otherwise **401**. `GET /internal/users/{id}` returns `{"user": {...}}` or **404**. `GET /internal/couriers` returns `{"couriers": [...]}`, active couriers ordered by id.

## Tests

```bash
go test ./...
MYSQL_TEST_DSN='root:root_dev@tcp(127.0.0.1:3307)/?parseTime=true' go test -tags=integration ./... -count=1
```

`internal/identity/identity_integration_test.go` covers registration, login, the token's role, the internal endpoints and the admin account. `internal/api/customer_integration_test.go` runs both services together: it registers and logs in on this service and then creates, lists, opens and cancels orders on the orders service with that token. Use the MySQL port from your `.env` in `MYSQL_TEST_DSN`.

## Code

```
cmd/identity-service/main.go        settings, database, admin account, graceful shutdown
internal/identity/server.go         routes, CORS, JSON helpers
internal/identity/accounts.go       register, login, admin account
internal/identity/internal.go       /internal endpoints for the orders service
internal/auth/token.go              token format, shared with the orders service
internal/api/users.go               the orders service's client for /internal
Dockerfile.identity                 image for this service
```
