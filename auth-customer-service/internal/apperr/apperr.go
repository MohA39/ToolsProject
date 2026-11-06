// Package apperr defines errors that know how they should look to an API client.
package apperr

import (
	"errors"
	"net/http"
)

// Error carries everything the HTTP layer needs to build an error response.
type Error struct {
	Status  int
	Code    string
	Message string
	Fields  map[string]string // per-field validation messages (optional)
}

func (e *Error) Error() string { return e.Code + ": " + e.Message }

// ErrUnavailable marks a failure to reach a dependency, e.g. the database is
// down or the connection dropped. The HTTP layer turns it into a 503.
var ErrUnavailable = errors.New("dependency unavailable")

func New(status int, code, message string) *Error {
	return &Error{Status: status, Code: code, Message: message}
}

func Validation(fields map[string]string) *Error {
	return &Error{
		Status:  http.StatusBadRequest,
		Code:    "VALIDATION_ERROR",
		Message: "One or more fields are invalid.",
		Fields:  fields,
	}
}

func BadRequest(code, message string) *Error   { return New(http.StatusBadRequest, code, message) }
func Unauthorized(code, message string) *Error { return New(http.StatusUnauthorized, code, message) }
func Forbidden(message string) *Error          { return New(http.StatusForbidden, "FORBIDDEN", message) }
func NotFound(code, message string) *Error     { return New(http.StatusNotFound, code, message) }
func Conflict(code, message string) *Error     { return New(http.StatusConflict, code, message) }
