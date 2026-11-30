# Frontend integration

The Angular app uses the Go customer service on port 8081 for registration,
login, and customer orders, and the courier/admin service on port 8080 for
admin orders. Both services use the same database, JWT secret, and issuer.

## Run locally

1. Configure `.env` in the repository root using `.env.example`.
2. Start MySQL and both Go services. See the root README and
   `docs/customer-service.md`. Docker users can run `docker compose up --build -d`.
3. In this folder, run `npm ci`, then `npm start` using Node
   `^22.22.3`, `^24.15.0`, or `>=26.0.0`.
4. Open `http://localhost:4200` and register an account, then log in.

For native Go processes, load the `.env` values into the process environment;
the executables do not read the file themselves. On this machine, the project
MySQL instance runs on `127.0.0.1:13306`, with its files in `.tools/mysql-data`.
The ignored root `.env` contains the matching connection settings.

## API routing

`src/app/services/api.config.ts` uses the relative `/api` base URL.
`proxy.conf.json`, configured in `angular.json`, routes `/api/admin/**` and
`/api/courier/**` to port 8080 and other `/api/**` requests to port 8081.
Restart `npm start` after changing the proxy. This keeps browser requests on
the frontend origin. Production hosting must provide equivalent `/api` routing.

| Method | Endpoint | Purpose |
| --- | --- | --- |
| POST | `/api/auth/register` | Register |
| POST | `/api/auth/login` | Log in |
| POST | `/api/orders` | Create order |
| GET | `/api/orders/my-orders` | Customer orders |
| GET | `/api/admin/orders` | Admin orders |
| PATCH | `/api/admin/orders/:id/status` | Admin status update |
| DELETE | `/api/admin/orders/:id` | Admin deletion |

The order service converts the form's camelCase fields to the API's snake_case
fields, converts local delivery times to ISO timestamps with a timezone, unwraps
`{ order }` and paginated `{ orders, page, limit, total }` responses, and maps
API status codes to display labels. Lists load all pages. Assignment is a
separate backend field, so `Assigned` is not a delivery-status option.

The API reports validation failures in an `error` field, which forms display.
Registration requires a password of 8–72 bytes with a letter and a number.
Seeded accounts have no passwords; register a new user or configure the optional
`ADMIN_EMAIL` and `ADMIN_PASSWORD` before starting the customer service for an
admin login. Avoid `admin@example.com`, which is already a seeded account.

JWTs are stored in local storage and attached by the HTTP interceptor. The
backend enforces authorization; route guards only control navigation. Courier
pages are not implemented in this frontend.
