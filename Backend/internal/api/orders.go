package api

import (
	"database/sql"
	"errors"
	"net/http"
	"unicode/utf8"
)

// Locking the order serializes assignment, response, status and delete requests.
// The history insert and status update share the same transaction.
func (s *Server) changeOrder(w http.ResponseWriter, r *http.Request, change func(*sql.Tx, *Order) error) {
	id, err := orderID(r)
	if err != nil {
		writeError(w, err)
		return
	}
	tx, err := s.DB.BeginTx(r.Context(), nil)
	if err != nil {
		writeError(w, err)
		return
	}
	defer tx.Rollback()
	order, err := scanOrder(tx.QueryRowContext(r.Context(), `SELECT `+orderColumns+` FROM orders WHERE id = ? FOR UPDATE`, id))
	if err == nil {
		err = change(tx, &order)
	}
	if err == nil {
		order, err = scanOrder(tx.QueryRowContext(r.Context(), `SELECT `+orderColumns+` FROM orders WHERE id = ?`, id))
	}
	if err == nil {
		err = tx.Commit()
	}
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"order": order})
}

func ownsOrder(order *Order, user User) error {
	if order.CourierID == nil || *order.CourierID != user.ID {
		return requestError{http.StatusForbidden, "order is not assigned to you"}
	}
	return nil
}

func (s *Server) respondToOrder(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Response string `json:"response"`
	}
	if err := decodeJSON(w, r, &body); err != nil {
		writeError(w, err)
		return
	}
	if body.Response != "accept" && body.Response != "decline" {
		writeError(w, badRequest("response must be accept or decline"))
		return
	}
	s.changeOrder(w, r, func(tx *sql.Tx, order *Order) error {
		if err := ownsOrder(order, currentUser(r)); err != nil {
			return err
		}
		if terminal(order.Status) {
			return conflict("cannot respond to a completed or cancelled order")
		}
		if order.AssignmentStatus != "PENDING" {
			return conflict("assignment has already been answered")
		}
		if body.Response == "accept" {
			_, err := tx.ExecContext(r.Context(), `UPDATE orders SET assignment_status = 'ACCEPTED', updated_at = UTC_TIMESTAMP(6) WHERE id = ?`, order.ID)
			return err
		}
		_, err := tx.ExecContext(r.Context(), `UPDATE orders SET courier_id = NULL, assignment_status = 'UNASSIGNED', updated_at = UTC_TIMESTAMP(6) WHERE id = ?`, order.ID)
		return err
	})
}

type statusRequest struct {
	Status string `json:"status"`
	Note   string `json:"note"`
}

func (s *Server) courierStatus(w http.ResponseWriter, r *http.Request) { s.updateStatus(w, r, false) }
func (s *Server) adminStatus(w http.ResponseWriter, r *http.Request)   { s.updateStatus(w, r, true) }

func (s *Server) updateStatus(w http.ResponseWriter, r *http.Request, admin bool) {
	var body statusRequest
	if err := decodeJSON(w, r, &body); err != nil {
		writeError(w, err)
		return
	}
	if !validStatus(body.Status) {
		writeError(w, badRequest("status must be PENDING, PICKED_UP, IN_TRANSIT, DELIVERED or CANCELLED"))
		return
	}
	if utf8.RuneCountInString(body.Note) > 500 {
		writeError(w, badRequest("note must be at most 500 characters"))
		return
	}
	s.changeOrder(w, r, func(tx *sql.Tx, order *Order) error {
		user := currentUser(r)
		if !admin {
			if err := ownsOrder(order, user); err != nil {
				return err
			}
			if order.AssignmentStatus != "ACCEPTED" {
				return conflict("accept the assignment before updating status")
			}
			if !validTransition(order.Status, body.Status) {
				return conflict("invalid courier status transition")
			}
		}
		if order.Status == body.Status {
			return conflict("order already has this status")
		}
		_, err := tx.ExecContext(r.Context(), `UPDATE orders SET status = ?, updated_at = UTC_TIMESTAMP(6) WHERE id = ?`, body.Status, order.ID)
		if err != nil {
			return err
		}
		_, err = tx.ExecContext(r.Context(), `INSERT INTO order_status_history (order_id, previous_status, new_status, changed_by, note) VALUES (?, ?, ?, ?, ?)`, order.ID, order.Status, body.Status, user.ID, body.Note)
		return err
	})
}

func (s *Server) assignOrder(w http.ResponseWriter, r *http.Request) {
	var body struct {
		CourierID int64 `json:"courier_id"`
	}
	if err := decodeJSON(w, r, &body); err != nil {
		writeError(w, err)
		return
	}
	if body.CourierID <= 0 {
		writeError(w, badRequest("courier_id must be a positive integer"))
		return
	}
	s.changeOrder(w, r, func(tx *sql.Tx, order *Order) error {
		if terminal(order.Status) {
			return conflict("cannot assign a completed or cancelled order")
		}
		if order.CourierID != nil && *order.CourierID == body.CourierID {
			return conflict("order is already assigned to this courier")
		}
		// the identity service owns the users, so ask it whether this is an active courier
		courier, err := s.Users.User(r.Context(), body.CourierID)
		if errors.Is(err, ErrUnknownUser) || (err == nil && (courier.Role != "courier" || !courier.Active)) {
			return badRequest("courier must be an active courier account")
		}
		if err != nil {
			return err
		}
		_, err = tx.ExecContext(r.Context(), `UPDATE orders SET courier_id = ?, assignment_status = 'PENDING', updated_at = UTC_TIMESTAMP(6) WHERE id = ?`, courier.ID, order.ID)
		return err
	})
}

func (s *Server) deleteOrder(w http.ResponseWriter, r *http.Request) {
	id, err := orderID(r)
	if err != nil {
		writeError(w, err)
		return
	}
	// The foreign key removes this order's history along with the order.
	result, err := s.DB.ExecContext(r.Context(), `DELETE FROM orders WHERE id = ?`, id)
	if err != nil {
		writeError(w, err)
		return
	}
	count, err := result.RowsAffected()
	if err != nil {
		writeError(w, err)
		return
	}
	if count == 0 {
		writeError(w, sql.ErrNoRows)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
