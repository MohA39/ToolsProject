# Frontend integration notes

This Angular frontend contains the five assigned pages:
- User Registration (#1)
- User Login (#2)
- Create Order (#3)
- My Orders (#5)
- Manage Orders (#9)

## Before running

1. Install dependencies with `npm install`.
2. Set the Go backend URL in `src/app/services/api.config.ts`.
3. Start the backend and Angular app.

The current API base URL is `http://localhost:8080/api`. This is a configuration assumption, not a value stated in the project specification.

## Expected API contract

The frontend currently expects these REST endpoints. Coordinate these paths and JSON shapes with the backend teammates before integration.

| Method | Endpoint | Purpose |
|---|---|---|
| POST | `/auth/register` | Register a user |
| POST | `/auth/login` | Login |
| POST | `/orders` | Create an order |
| GET | `/orders/my` | Get the logged-in user's orders |
| GET | `/orders` | Admin: get all orders |
| PUT | `/orders/:id/status` | Admin: update order status |
| DELETE | `/orders/:id` | Admin: delete an order |

### Registration request

```json
{
  "name": "Example User",
  "email": "user@example.com",
  "phone": "01000000000",
  "password": "password"
}
```

### Login request and response

```json
{
  "email": "user@example.com",
  "password": "password"
}
```

Expected response:

```json
{
  "token": "JWT_TOKEN",
  "user": {
    "id": 1,
    "name": "Example User",
    "email": "user@example.com",
    "role": "user"
  }
}
```

The role must be `user`, `admin`, or `courier` so the frontend can choose the correct navigation.

### Create order request

```json
{
  "pickupLocation": "Pickup address",
  "dropoffLocation": "Drop-off address",
  "packageDetails": "Package description",
  "deliveryTime": "2026-11-07T12:30"
}
```

### Order response

```json
{
  "id": 1,
  "pickupLocation": "Pickup address",
  "dropoffLocation": "Drop-off address",
  "packageDetails": "Package description",
  "deliveryTime": "2026-11-07T12:30",
  "status": "Pending"
}
```

The list endpoints should return arrays of these order objects.

## Integration notes

- The HTTP interceptor sends `Authorization: Bearer <token>` when a token exists.
- The frontend stores the JWT and basic user information after login. It does not store passwords or mock accounts.
- The backend must enforce authentication and authorization. Frontend route guards are only navigation protection, not security.
- The backend should return useful error responses, preferably with a JSON `message` field.
- Confirm the exact field names, endpoint paths, status values, token format, and response shapes with the backend team. If the Go API uses snake_case or different routes, update the service layer rather than changing every page.
- CORS must allow the Angular development origin.
- The courier redirect is intentionally not implemented here because courier pages belong to the other frontend teammate.
