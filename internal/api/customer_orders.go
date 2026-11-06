package api

import (
	"database/sql"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"
	"unicode/utf8"
)

type orderRequest struct {
	PickupLocation  string `json:"pickup_location"`
	DropoffLocation string `json:"dropoff_location"`
	PackageDetails  string `json:"package_details"`
	DeliveryTime    string `json:"delivery_time"`
}

// trims the input and returns the delivery time in UTC, or the first problem
func (req *orderRequest) clean(now time.Time) (time.Time, error) {
	req.PickupLocation = strings.TrimSpace(req.PickupLocation)
	req.DropoffLocation = strings.TrimSpace(req.DropoffLocation)
	req.PackageDetails = strings.TrimSpace(req.PackageDetails)
	for _, field := range []struct {
		name, value string
		max         int
	}{
		{"pickup_location", req.PickupLocation, 255},
		{"dropoff_location", req.DropoffLocation, 255},
		{"package_details", req.PackageDetails, 500},
	} {
		if n := utf8.RuneCountInString(field.value); n < 3 || n > field.max {
			return time.Time{}, badRequest(fmt.Sprintf("%s must be 3 to %d characters", field.name, field.max))
		}
	}
	deliveryTime, err := time.Parse(time.RFC3339, strings.TrimSpace(req.DeliveryTime))
	if err != nil {
		return time.Time{}, badRequest("delivery_time must be a date with a timezone, like 2026-11-10T14:30:00Z")
	}
	if !deliveryTime.After(now) {
		return time.Time{}, badRequest("delivery_time must be in the future")
	}
	return deliveryTime.UTC(), nil
}

// POST /api/orders (#4)
func (s *Server) createOrder(w http.ResponseWriter, r *http.Request) {
	var body orderRequest
	if err := decodeJSON(w, r, &body); err != nil {
		writeError(w, err)
		return
	}
	deliveryTime, err := body.clean(time.Now())
	if err != nil {
		writeError(w, err)
		return
	}
	// the owner comes from the token, never from the body
	result, err := s.DB.ExecContext(r.Context(), `INSERT INTO orders (user_id, pickup_location, dropoff_location, package_details, delivery_time) VALUES (?, ?, ?, ?, ?)`,
		currentUser(r).ID, body.PickupLocation, body.DropoffLocation, body.PackageDetails, deliveryTime)
	if err != nil {
		writeError(w, err)
		return
	}
	id, err := result.LastInsertId()
	if err != nil {
		writeError(w, err)
		return
	}
	order, err := scanOrder(s.DB.QueryRowContext(r.Context(), `SELECT `+orderColumns+` FROM orders WHERE id = ?`, id))
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{"order": order})
}

// GET /api/orders/my-orders (#5), newest first, same paging as the other lists
func (s *Server) myOrders(w http.ResponseWriter, r *http.Request) {
	page, err := positiveQuery(r, "page", 1, 1000000)
	if err != nil {
		writeError(w, err)
		return
	}
	limit, err := positiveQuery(r, "limit", 20, 100)
	if err != nil {
		writeError(w, err)
		return
	}
	userID := currentUser(r).ID
	var total int64
	if err := s.DB.QueryRowContext(r.Context(), `SELECT COUNT(*) FROM orders WHERE user_id = ?`, userID).Scan(&total); err != nil {
		writeError(w, err)
		return
	}
	rows, err := s.DB.QueryContext(r.Context(), `SELECT `+orderColumns+` FROM orders WHERE user_id = ? ORDER BY id DESC LIMIT ? OFFSET ?`,
		userID, limit, (page-1)*limit)
	if err != nil {
		writeError(w, err)
		return
	}
	defer rows.Close()
	orders := []Order{}
	for rows.Next() {
		order, err := scanOrder(rows)
		if err != nil {
			writeError(w, err)
			return
		}
		orders = append(orders, order)
	}
	if err := rows.Err(); err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"orders": orders, "page": page, "limit": limit, "total": total})
}

type courierInfo struct {
	ID    int64  `json:"id"`
	Name  string `json:"name"`
	Phone string `json:"phone"`
}

// GET /api/orders/{id} (#6), with the courier's name and phone
func (s *Server) orderDetails(w http.ResponseWriter, r *http.Request) {
	id, err := orderID(r)
	if err != nil {
		writeError(w, err)
		return
	}
	order, err := scanOrder(s.DB.QueryRowContext(r.Context(), `SELECT `+orderColumns+` FROM orders WHERE id = ?`, id))
	if err != nil {
		writeError(w, err) // no row -> 404
		return
	}
	if !canView(currentUser(r), order) {
		writeError(w, requestError{http.StatusForbidden, "you cannot view this order"})
		return
	}
	details := struct {
		Order
		Courier *courierInfo `json:"courier"`
	}{Order: order}
	// the courier's name and phone come from the identity service
	if order.CourierID != nil {
		person, err := s.Users.User(r.Context(), *order.CourierID)
		if err != nil && !errors.Is(err, ErrUnknownUser) {
			writeError(w, err)
			return
		}
		if err == nil {
			details.Courier = &courierInfo{ID: person.ID, Name: person.Name, Phone: person.Phone}
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"order": details})
}

// the owner, the courier it's assigned to, and admins can see an order
func canView(user User, order Order) bool {
	switch {
	case user.Role == "admin":
		return true
	case order.UserID == user.ID:
		return true
	case user.Role == "courier" && order.CourierID != nil && *order.CourierID == user.ID:
		return true
	}
	return false
}

// POST /api/orders/{id}/cancel (#6). changeOrder locks the order row, so a
// courier can't pick it up at the same moment
func (s *Server) cancelOrder(w http.ResponseWriter, r *http.Request) {
	s.changeOrder(w, r, func(tx *sql.Tx, order *Order) error {
		user := currentUser(r)
		if order.UserID != user.ID {
			return requestError{http.StatusForbidden, "you can only cancel your own orders"}
		}
		if order.Status != Pending {
			return conflict("only PENDING orders can be cancelled")
		}
		_, err := tx.ExecContext(r.Context(), `UPDATE orders SET status = ?, updated_at = UTC_TIMESTAMP(6) WHERE id = ?`, Cancelled, order.ID)
		if err != nil {
			return err
		}
		_, err = tx.ExecContext(r.Context(), `INSERT INTO order_status_history (order_id, previous_status, new_status, changed_by, note) VALUES (?, ?, ?, ?, ?)`,
			order.ID, order.Status, Cancelled, user.ID, "cancelled by the customer")
		return err
	})
}
