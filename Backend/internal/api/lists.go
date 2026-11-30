package api

import (
	"net/http"
	"strconv"
	"strings"
)

func positiveQuery(r *http.Request, name string, defaultValue, max int) (int, error) {
	values, present := r.URL.Query()[name]
	if !present {
		return defaultValue, nil
	}
	if len(values) != 1 {
		return 0, badRequest(name + " must appear once")
	}
	value, err := strconv.Atoi(values[0])
	if err != nil || value < 1 || value > max {
		return 0, badRequest(name + " is outside the allowed range")
	}
	return value, nil
}

func (s *Server) courierOrders(w http.ResponseWriter, r *http.Request) { s.listOrders(w, r, false) }
func (s *Server) adminOrders(w http.ResponseWriter, r *http.Request)   { s.listOrders(w, r, true) }

func (s *Server) listOrders(w http.ResponseWriter, r *http.Request, admin bool) {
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
	conditions := []string{"1 = 1"}
	args := []any{}
	if !admin {
		conditions = append(conditions, "courier_id = ?")
		args = append(args, currentUser(r).ID)
	}
	if values, present := r.URL.Query()["status"]; present {
		if len(values) != 1 || !validStatus(values[0]) {
			writeError(w, badRequest("invalid status filter"))
			return
		}
		conditions = append(conditions, "status = ?")
		args = append(args, values[0])
	}
	if admin {
		for _, field := range []string{"courier_id", "user_id"} {
			values, present := r.URL.Query()[field]
			if !present {
				continue
			}
			if len(values) != 1 {
				writeError(w, badRequest(field+" must appear once"))
				return
			}
			id, err := strconv.ParseInt(values[0], 10, 64)
			if err != nil || id <= 0 {
				writeError(w, badRequest(field+" must be a positive integer"))
				return
			}
			conditions = append(conditions, field+" = ?")
			args = append(args, id)
		}
	}
	where := " WHERE " + strings.Join(conditions, " AND ")
	var total int64
	err = s.DB.QueryRowContext(r.Context(), `SELECT COUNT(*) FROM orders`+where, args...).Scan(&total)
	if err != nil {
		writeError(w, err)
		return
	}
	args = append(args, limit, (page-1)*limit)
	rows, err := s.DB.QueryContext(r.Context(), `SELECT `+orderColumns+` FROM orders`+where+` ORDER BY id DESC LIMIT ? OFFSET ?`, args...)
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

// the couriers come from the identity service, the order counts from this service's orders table
func (s *Server) listCouriers(w http.ResponseWriter, r *http.Request) {
	people, err := s.Users.ActiveCouriers(r.Context())
	if err != nil {
		writeError(w, err)
		return
	}
	rows, err := s.DB.QueryContext(r.Context(), `SELECT courier_id, COUNT(*) FROM orders
		WHERE courier_id IS NOT NULL AND status NOT IN ('DELIVERED', 'CANCELLED') GROUP BY courier_id`)
	if err != nil {
		writeError(w, err)
		return
	}
	defer rows.Close()
	activeOrders := map[int64]int64{}
	for rows.Next() {
		var id, count int64
		if err := rows.Scan(&id, &count); err != nil {
			writeError(w, err)
			return
		}
		activeOrders[id] = count
	}
	if err := rows.Err(); err != nil {
		writeError(w, err)
		return
	}
	type courier struct {
		ID           int64  `json:"id"`
		Name         string `json:"name"`
		Email        string `json:"email"`
		Phone        string `json:"phone"`
		ActiveOrders int64  `json:"active_orders"`
	}
	couriers := []courier{}
	for _, p := range people {
		couriers = append(couriers, courier{ID: p.ID, Name: p.Name, Email: p.Email, Phone: p.Phone, ActiveOrders: activeOrders[p.ID]})
	}
	writeJSON(w, http.StatusOK, map[string]any{"couriers": couriers})
}
