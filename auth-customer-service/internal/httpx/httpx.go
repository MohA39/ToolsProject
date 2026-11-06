// Package httpx holds the JSON response envelope, request decoding and the
// single place where errors are turned into HTTP responses.
package httpx

import (
	"context"
	"database/sql/driver"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"

	"package-tracker/auth-customer-service/internal/apperr"
)

// MaxBodyBytes caps request bodies so a client cannot send gigabytes of JSON.
const MaxBodyBytes = 1 << 20 // 1 MiB

type errorBody struct {
	Code    string            `json:"code"`
	Message string            `json:"message"`
	Fields  map[string]string `json:"fields,omitempty"`
}

// envelope is the response format shared by every endpoint:
//
//	{ "success": true,  "data": {...}, "error": null }
//	{ "success": false, "data": null,  "error": { "code", "message", "fields" } }
type envelope struct {
	Success bool       `json:"success"`
	Data    any        `json:"data"`
	Error   *errorBody `json:"error"`
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	body, err := json.Marshal(v)
	if err != nil {
		status = http.StatusInternalServerError
		body = []byte(`{"success":false,"data":null,"error":{"code":"INTERNAL_ERROR","message":"Something went wrong on our side."}}`)
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_, _ = w.Write(append(body, '\n'))
}

// OK writes a successful response.
func OK(w http.ResponseWriter, status int, data any) {
	writeJSON(w, status, envelope{Success: true, Data: data})
}

// Fail writes an error response.
func Fail(w http.ResponseWriter, status int, code, message string, fields map[string]string) {
	writeJSON(w, status, envelope{Error: &errorBody{Code: code, Message: message, Fields: fields}})
}

// DecodeJSON reads exactly one JSON object from the request body into dst and
// returns an *apperr.Error describing what is wrong when it cannot.
func DecodeJSON(w http.ResponseWriter, r *http.Request, dst any) error {
	r.Body = http.MaxBytesReader(w, r.Body, MaxBodyBytes)
	dec := json.NewDecoder(r.Body)
	if err := dec.Decode(dst); err != nil {
		return decodeError(err)
	}
	// Anything after the first JSON value is an error.
	if err := dec.Decode(&struct{}{}); !errors.Is(err, io.EOF) {
		return apperr.BadRequest("INVALID_JSON", "Request body must contain a single JSON object.")
	}
	return nil
}

func decodeError(err error) error {
	var syntaxErr *json.SyntaxError
	var typeErr *json.UnmarshalTypeError
	var tooLarge *http.MaxBytesError
	switch {
	case errors.Is(err, io.EOF):
		return apperr.BadRequest("INVALID_JSON", "Request body is required.")
	case errors.As(err, &syntaxErr), errors.Is(err, io.ErrUnexpectedEOF):
		return apperr.BadRequest("INVALID_JSON", "Request body is not valid JSON.")
	case errors.As(err, &typeErr):
		field := typeErr.Field
		if field == "" {
			field = "body"
		}
		return apperr.Validation(map[string]string{field: "must be of type " + typeErr.Type.String()})
	case errors.As(err, &tooLarge):
		return apperr.New(http.StatusRequestEntityTooLarge, "PAYLOAD_TOO_LARGE", "Request body is too large.")
	default:
		return apperr.BadRequest("INVALID_JSON", "Request body could not be read.")
	}
}

// HandlerFunc is an http handler that returns an error instead of writing it.
type HandlerFunc func(w http.ResponseWriter, r *http.Request) error

// Wrap runs h and converts any returned error into the standard error
// response. This is the one place that decides which status code an error gets:
//
//	*apperr.Error                       -> its own status/code/message
//	context deadline exceeded           -> 503 DATABASE_TIMEOUT
//	database unreachable / bad conn     -> 503 SERVICE_UNAVAILABLE
//	anything else                       -> 500 INTERNAL_ERROR (details only in the log)
func Wrap(log *slog.Logger, h HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		err := h(w, r)
		if err == nil {
			return
		}
		var appErr *apperr.Error
		switch {
		case errors.As(err, &appErr):
			Fail(w, appErr.Status, appErr.Code, appErr.Message, appErr.Fields)
		case errors.Is(err, context.DeadlineExceeded):
			log.Error("database timeout", "method", r.Method, "path", r.URL.Path, "error", err)
			Fail(w, http.StatusServiceUnavailable, "DATABASE_TIMEOUT",
				"The database did not respond in time. Please try again.", nil)
		case errors.Is(err, context.Canceled):
			// The client disconnected; nobody is left to read a response.
		case errors.Is(err, apperr.ErrUnavailable), errors.Is(err, driver.ErrBadConn):
			log.Error("dependency unavailable", "method", r.Method, "path", r.URL.Path, "error", err)
			Fail(w, http.StatusServiceUnavailable, "SERVICE_UNAVAILABLE",
				"The service cannot reach its database right now. Please try again shortly.", nil)
		default:
			log.Error("unhandled error", "method", r.Method, "path", r.URL.Path, "error", err)
			Fail(w, http.StatusInternalServerError, "INTERNAL_ERROR", "Something went wrong on our side.", nil)
		}
	}
}
