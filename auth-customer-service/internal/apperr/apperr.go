// errors with a status code and message for the client
package apperr

import (
	"errors"
	"net/http"
)

// an error that knows its http status and code
type Error struct {
	Status  int
	Code    string
	Message string
	Fields  map[string]string // messages per field (optional)
}

func (e *Error) Error() string { return e.Code + ": " + e.Message }

// can't reach the database or something else we depend on (becomes a 503)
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
