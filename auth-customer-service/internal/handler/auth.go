package handler

import (
	"errors"
	"net/http"
	"strings"
	"time"

	"package-tracker/auth-customer-service/internal/apperr"
	"package-tracker/auth-customer-service/internal/httpx"
	"package-tracker/auth-customer-service/internal/model"
	"package-tracker/auth-customer-service/internal/store"
)

// Register implements POST /api/auth/register (feature #1).
func (h *Handler) Register(w http.ResponseWriter, r *http.Request) error {
	var req registerRequest
	if err := httpx.DecodeJSON(w, r, &req); err != nil {
		return err
	}
	in, fields := validateRegister(req)
	if len(fields) > 0 {
		return apperr.Validation(fields)
	}

	hash, err := h.hasher.Hash(in.Password)
	if err != nil {
		return err
	}
	user := &model.User{
		Name:         in.Name,
		Email:        in.Email,
		Phone:        in.Phone,
		Role:         in.Role,
		PasswordHash: hash,
	}
	if err := h.users.Create(r.Context(), user); err != nil {
		if errors.Is(err, store.ErrDuplicateEmail) {
			return &apperr.Error{
				Status:  http.StatusConflict,
				Code:    "EMAIL_ALREADY_EXISTS",
				Message: "An account with this email already exists.",
				Fields:  map[string]string{"email": "is already registered"},
			}
		}
		return err
	}
	httpx.OK(w, http.StatusCreated, user)
	return nil
}

type loginResponse struct {
	Token     string      `json:"token"`
	TokenType string      `json:"token_type"`
	ExpiresAt time.Time   `json:"expires_at"`
	User      *model.User `json:"user"`
}

// Login implements POST /api/auth/login (feature #2).
func (h *Handler) Login(w http.ResponseWriter, r *http.Request) error {
	var req loginRequest
	if err := httpx.DecodeJSON(w, r, &req); err != nil {
		return err
	}
	email := strings.ToLower(strings.TrimSpace(req.Email))
	fields := map[string]string{}
	if email == "" {
		fields["email"] = "is required"
	}
	if req.Password == "" {
		fields["password"] = "is required"
	}
	if len(fields) > 0 {
		return apperr.Validation(fields)
	}

	// The same message is used for "no such email" and "wrong password" so the
	// endpoint cannot be used to find out which emails are registered.
	invalid := apperr.Unauthorized("INVALID_CREDENTIALS", "Invalid email or password.")

	user, err := h.users.GetByEmail(r.Context(), email)
	if errors.Is(err, store.ErrNotFound) {
		h.hasher.Compare(h.dummyHash, req.Password)
		return invalid
	}
	if err != nil {
		return err
	}
	// An empty hash is an account without a password (the team's demo seed) and a
	// disabled account may not log in. Both still cost one hash comparison, so the
	// response time does not reveal which emails exist.
	if user.PasswordHash == "" || user.Disabled {
		h.hasher.Compare(h.dummyHash, req.Password)
		return invalid
	}
	if !h.hasher.Compare(user.PasswordHash, req.Password) {
		return invalid
	}

	token, expiresAt, err := h.tokens.Issue(user.ID, user.Role)
	if err != nil {
		return err
	}
	httpx.OK(w, http.StatusOK, loginResponse{
		Token:     token,
		TokenType: "Bearer",
		ExpiresAt: expiresAt,
		User:      user,
	})
	return nil
}
