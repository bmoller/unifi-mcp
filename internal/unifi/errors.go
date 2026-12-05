package unifi

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"strings"

	"github.com/bmoller/unifi-mcp/internal/transport"
)

// Category is the error category reported to MCP clients.
type Category string

// Error categories (data-model.md § 2.12).
const (
	CategoryConfiguration   Category = "configuration"
	CategoryConnection      Category = "connection"
	CategoryAuthentication  Category = "authentication"
	CategoryAuthorization   Category = "authorization"
	CategoryValidation      Category = "validation"
	CategoryNotFound        Category = "not_found"
	CategoryUnsupported     Category = "unsupported"
	CategoryControllerError Category = "controller_error"
)

// Error is a categorized error with a message written by this program. The message never
// contains controller response text, secrets, or stack traces.
type Error struct {
	Category Category
	Message  string
	err      error
}

func (e *Error) Error() string { return e.Message }

// Unwrap returns the underlying error for errors.Is and errors.As. Callers must not show it to
// MCP clients.
func (e *Error) Unwrap() error { return e.err }

// NewError returns an Error with the given category and message.
func NewError(c Category, msg string) *Error {
	return &Error{Category: c, Message: msg}
}

// apiError is the controller error body. statusCode and code are kept raw because the type of
// these fields is not consistent across sources (research R9); statusName is ignored.
type apiError struct {
	StatusCode json.RawMessage `json:"statusCode"`
	Code       json.RawMessage `json:"code"`
	RequestID  string          `json:"requestId"`
}

// rawString returns r as a string when it is a JSON string, or "" otherwise.
func rawString(r json.RawMessage) string {
	var s string
	if json.Unmarshal(r, &s) == nil {
		return s
	}
	return ""
}

// classifyStatus maps an HTTP error response to an Error. HTTP status decides first, except
// that an authentication code wins, because the controller can send 400 for missing
// credentials.
func classifyStatus(status int, body []byte, logger *slog.Logger) *Error {
	var ae apiError
	_ = json.Unmarshal(body, &ae)
	code := rawString(ae.Code)
	logger.Debug("controller error response", "status", status, "code", truncate(code, maxLoggedValue),
		"requestId", truncate(ae.RequestID, maxLoggedValue))

	switch {
	case status == http.StatusUnauthorized || strings.HasPrefix(code, "api.authentication."):
		return NewError(CategoryAuthentication, "the controller rejected the API key")
	case status == http.StatusForbidden:
		return NewError(CategoryAuthorization, "the API key does not have permission for this request")
	case status == http.StatusBadRequest || status == http.StatusUnprocessableEntity:
		return NewError(CategoryValidation, "the controller rejected the request as invalid")
	case status == http.StatusNotFound:
		return NewError(CategoryNotFound, "the requested item does not exist")
	default:
		return NewError(CategoryControllerError, fmt.Sprintf("the controller returned an error (HTTP %d)", status))
	}
}

func classifyTransport(err error) *Error {
	var pe *transport.PinMismatchError
	switch {
	case errors.As(err, &pe):
		return &Error{Category: CategoryConnection, Message: "connection refused: " + pe.Error(), err: err}
	case errors.Is(err, transport.ErrMethodNotAllowed):
		return &Error{Category: CategoryControllerError, Message: "request refused: only read requests are allowed", err: err}
	case errors.Is(err, context.DeadlineExceeded):
		return &Error{Category: CategoryConnection, Message: "the controller did not respond in time", err: err}
	case errors.Is(err, context.Canceled):
		return &Error{Category: CategoryConnection, Message: "the request was cancelled", err: err}
	default:
		return &Error{Category: CategoryConnection, Message: "cannot connect to the controller", err: err}
	}
}

func invalidResponse(err error) *Error {
	return &Error{Category: CategoryControllerError, Message: "the controller returned an invalid response", err: err}
}
