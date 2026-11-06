package identity

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"net/http"
	"regexp"
	"strings"
	"sync"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/go-sql-driver/mysql"
	"golang.org/x/crypto/bcrypt"

	"package-tracker/internal/auth"
)

// how long a login token is valid. A disabled account can't log in again,
// but a token it already has keeps working until it expires
const tokenLifetime = 24 * time.Hour

var (
	emailPattern = regexp.MustCompile(`^[^@\s]+@[^@\s]+\.[^@\s]+$`)
	phonePattern = regexp.MustCompile(`^\+?[0-9]{8,15}$`)
	phoneCleaner = strings.NewReplacer(" ", "", "-", "", "(", "", ")", "")
)

// compared when the email doesn't exist, so that takes as long as a wrong password
var dummyHash = sync.OnceValue(func() []byte {
	hash, _ := bcrypt.GenerateFromPassword([]byte("not-a-real-password-1"), bcrypt.DefaultCost)
	return hash
})

// what the API sends back about a user (never the password hash)
type Account struct {
	ID        int64     `json:"id"`
	Name      string    `json:"name"`
	Email     string    `json:"email"`
	Phone     string    `json:"phone"`
	Role      string    `json:"role"`
	CreatedAt time.Time `json:"created_at"`
}

type registerRequest struct {
	Name     string `json:"name"`
	Email    string `json:"email"`
	Phone    string `json:"phone"`
	Password string `json:"password"`
	Role     string `json:"role"`
}

// trims the input and returns the first problem
func (req *registerRequest) clean() error {
	req.Name = strings.TrimSpace(req.Name)
	req.Email = strings.ToLower(strings.TrimSpace(req.Email))
	req.Phone = phoneCleaner.Replace(strings.TrimSpace(req.Phone))
	req.Role = strings.ToLower(strings.TrimSpace(req.Role))
	if req.Role == "" {
		req.Role = "user"
	}
	if n := utf8.RuneCountInString(req.Name); n < 2 || n > 100 {
		return badRequest("name must be 2 to 100 characters")
	}
	if len(req.Email) > 255 || !emailPattern.MatchString(req.Email) {
		return badRequest("email must be a valid email address")
	}
	if !phonePattern.MatchString(req.Phone) {
		return badRequest("phone must be 8 to 15 digits, optionally starting with +")
	}
	// admins can't sign up, they come from ADMIN_EMAIL / ADMIN_PASSWORD
	if req.Role != "user" && req.Role != "courier" {
		return badRequest("role must be user or courier")
	}
	return checkPassword(req.Password)
}

// bcrypt only uses the first 72 bytes
func checkPassword(password string) error {
	if len(password) < 8 || len(password) > 72 {
		return badRequest("password must be 8 to 72 characters")
	}
	var letter, digit bool
	for _, c := range password {
		letter = letter || unicode.IsLetter(c)
		digit = digit || unicode.IsDigit(c)
	}
	if !letter || !digit {
		return badRequest("password must contain a letter and a number")
	}
	return nil
}

// POST /api/auth/register (#1)
func (s *Server) register(w http.ResponseWriter, r *http.Request) {
	var body registerRequest
	if err := decodeJSON(w, r, &body); err != nil {
		writeError(w, err)
		return
	}
	if err := body.clean(); err != nil {
		writeError(w, err)
		return
	}
	id, err := s.createAccount(r.Context(), body)
	if err != nil {
		writeError(w, err)
		return
	}
	account, err := s.account(r.Context(), id)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{"user": account})
}

func (s *Server) createAccount(ctx context.Context, req registerRequest) (int64, error) {
	hash, err := bcrypt.GenerateFromPassword([]byte(req.Password), bcrypt.DefaultCost)
	if err != nil {
		return 0, err
	}
	result, err := s.DB.ExecContext(ctx, `INSERT INTO users (name, email, phone, password_hash, role) VALUES (?, ?, ?, ?, ?)`,
		req.Name, req.Email, req.Phone, string(hash), req.Role)
	var mysqlErr *mysql.MySQLError
	if errors.As(err, &mysqlErr) && mysqlErr.Number == 1062 { // duplicate email
		return 0, conflict("an account with this email already exists")
	}
	if err != nil {
		return 0, err
	}
	return result.LastInsertId()
}

func (s *Server) account(ctx context.Context, id int64) (Account, error) {
	var a Account
	err := s.DB.QueryRowContext(ctx, `SELECT id, name, email, phone, role, created_at FROM users WHERE id = ?`, id).
		Scan(&a.ID, &a.Name, &a.Email, &a.Phone, &a.Role, &a.CreatedAt)
	return a, err
}

// POST /api/auth/login (#2)
func (s *Server) login(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Email    string `json:"email"`
		Password string `json:"password"`
	}
	if err := decodeJSON(w, r, &body); err != nil {
		writeError(w, err)
		return
	}
	email := strings.ToLower(strings.TrimSpace(body.Email))
	if email == "" || body.Password == "" {
		writeError(w, badRequest("email and password are required"))
		return
	}
	var (
		id     int64
		role   string
		hash   sql.NullString // NULL for the demo users
		active bool
	)
	err := s.DB.QueryRowContext(r.Context(), `SELECT id, role, password_hash, is_active FROM users WHERE email = ?`, email).
		Scan(&id, &role, &hash, &active)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		writeError(w, err)
		return
	}
	// same answer for a wrong email, a wrong password, no password or a disabled
	// account, so nobody can find out which emails are registered
	invalid := requestError{http.StatusUnauthorized, "invalid email or password"}
	if err != nil || !hash.Valid || !active {
		_ = bcrypt.CompareHashAndPassword(dummyHash(), []byte(body.Password))
		writeError(w, invalid)
		return
	}
	if bcrypt.CompareHashAndPassword([]byte(hash.String), []byte(body.Password)) != nil {
		writeError(w, invalid)
		return
	}
	// the role goes into the token, so the orders service doesn't need the users table
	token, err := auth.NewToken(id, role, s.JWTSecret, s.JWTIssuer, tokenLifetime)
	if err != nil {
		writeError(w, err)
		return
	}
	account, err := s.account(r.Context(), id)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"token":      token,
		"token_type": "Bearer",
		"expires_at": time.Now().UTC().Add(tokenLifetime),
		"user":       account,
	})
}

// makes the admin account from ADMIN_EMAIL / ADMIN_PASSWORD if it doesn't exist yet
func (s *Server) EnsureAdmin(ctx context.Context, name, email, phone, password string) error {
	email = strings.ToLower(strings.TrimSpace(email))
	if email == "" || password == "" {
		return nil
	}
	var count int
	err := s.DB.QueryRowContext(ctx, `SELECT COUNT(*) FROM users WHERE email = ?`, email).Scan(&count)
	if err != nil || count > 0 {
		return err
	}
	if err := checkPassword(password); err != nil {
		return fmt.Errorf("ADMIN_PASSWORD: %w", err)
	}
	_, err = s.createAccount(ctx, registerRequest{Name: name, Email: email, Phone: phone, Password: password, Role: "admin"})
	return err
}
