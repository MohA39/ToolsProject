package identity

import (
	"crypto/subtle"
	"net/http"
	"strconv"
)

// what the orders service gets to know about a user
type person struct {
	ID     int64  `json:"id"`
	Name   string `json:"name"`
	Email  string `json:"email"`
	Phone  string `json:"phone"`
	Role   string `json:"role"`
	Active bool   `json:"is_active"`
}

// only requests with the shared X-Internal-Key header get through
func (s *Server) internalOnly(h http.HandlerFunc) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		key := r.Header.Get("X-Internal-Key")
		if s.InternalKey == "" || subtle.ConstantTimeCompare([]byte(key), []byte(s.InternalKey)) != 1 {
			writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "internal key required"})
			return
		}
		h(w, r)
	})
}

// GET /internal/users/{id}: the orders service uses it for the courier's name and
// phone, and to check a courier before assigning an order
func (s *Server) userByID(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || id <= 0 {
		writeError(w, badRequest("user ID must be a positive integer"))
		return
	}
	var p person
	err = s.DB.QueryRowContext(r.Context(), `SELECT id, name, email, phone, role, is_active FROM users WHERE id = ?`, id).
		Scan(&p.ID, &p.Name, &p.Email, &p.Phone, &p.Role, &p.Active)
	if err != nil {
		writeError(w, err) // no row -> 404
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"user": p})
}

// GET /internal/couriers: active couriers, for the admin's courier list
func (s *Server) activeCouriers(w http.ResponseWriter, r *http.Request) {
	rows, err := s.DB.QueryContext(r.Context(), `SELECT id, name, email, phone, role, is_active FROM users WHERE role = 'courier' AND is_active = TRUE ORDER BY id`)
	if err != nil {
		writeError(w, err)
		return
	}
	defer rows.Close()
	couriers := []person{}
	for rows.Next() {
		var p person
		if err := rows.Scan(&p.ID, &p.Name, &p.Email, &p.Phone, &p.Role, &p.Active); err != nil {
			writeError(w, err)
			return
		}
		couriers = append(couriers, p)
	}
	if err := rows.Err(); err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"couriers": couriers})
}
