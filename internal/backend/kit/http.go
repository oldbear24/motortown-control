package kit

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"

	"github.com/pocketbase/pocketbase/apis"
	"github.com/pocketbase/pocketbase/core"
	"github.com/pocketbase/pocketbase/tools/security"

	"github.com/oldbear24/motortown-control/internal/shared/protocol"
)

// Prefix of all custom endpoints.
const Prefix = "/api/fleet/v1"

// Error is a failure that is safe to show to the client.
type Error struct {
	Status     int
	Code       string
	Message    string
	RetryAfter string
}

func (e *Error) Error() string { return e.Code + ": " + e.Message }

// Fail creates a client-safe error.
func Fail(status int, code, message string) *Error {
	return &Error{Status: status, Code: code, Message: message}
}

// Common errors. NotFound is also used when a record exists in another company.
var (
	ErrNotFound     = Fail(http.StatusNotFound, "not_found", "The requested item does not exist or you cannot access it.")
	ErrForbidden    = Fail(http.StatusForbidden, "forbidden", "Your role does not allow this action.")
	ErrUnauthorized = Fail(http.StatusUnauthorized, "unauthorized", "Sign in to continue.")
	ErrRateLimited  = &Error{Status: http.StatusTooManyRequests, Code: "rate_limited", Message: "Too many requests. Try again shortly.", RetryAfter: "10"}
)

// BadRequest is a validation failure.
func BadRequest(message string) *Error {
	return Fail(http.StatusBadRequest, "invalid_request", message)
}

// Handle wraps a handler so that every failure uses the documented error format.
// Unexpected errors are logged with the request ID and hidden from the client.
func Handle(fn func(e *core.RequestEvent) error) func(e *core.RequestEvent) error {
	return func(e *core.RequestEvent) error {
		requestID := security.RandomString(12)
		e.Response.Header().Set("X-Request-Id", requestID)
		e.Response.Header().Set("Cache-Control", "no-store")
		err := fn(e)
		if err == nil {
			return nil
		}
		var fail *Error
		if !errors.As(err, &fail) {
			e.App.Logger().Error("request failed", "requestId", requestID, "path", e.Request.URL.Path, "error", err.Error())
			fail = Fail(http.StatusInternalServerError, "internal", "Something went wrong. Use the request ID when reporting this.")
		}
		if fail.RetryAfter != "" {
			e.Response.Header().Set("Retry-After", fail.RetryAfter)
		}
		return e.JSON(fail.Status, protocol.ErrorBody{Code: fail.Code, Message: fail.Message, RequestID: requestID})
	}
}

// Decode reads one JSON object strictly: unknown fields, trailing data and bodies above
// limit are rejected.
func Decode(e *core.RequestEvent, limit int64, dst any) error {
	dec := json.NewDecoder(http.MaxBytesReader(e.Response, e.Request.Body, limit))
	dec.DisallowUnknownFields()
	if err := dec.Decode(dst); err != nil {
		var tooBig *http.MaxBytesError
		if errors.As(err, &tooBig) {
			return Fail(http.StatusRequestEntityTooLarge, "payload_too_large", "The request is too large.")
		}
		return BadRequest("The request body is not valid.")
	}
	if _, err := dec.Token(); !errors.Is(err, io.EOF) {
		return BadRequest("The request body contains unexpected trailing data.")
	}
	return nil
}

// NoActivityLog skips the success log entry of high-frequency agent requests.
func NoActivityLog() func(e *core.RequestEvent) error { return apis.SkipSuccessActivityLog().Func }
