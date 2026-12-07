package onlineproxy

import (
	"encoding/json"
	"strconv"
)

// APIError: the API answered with an error — a non-2xx status with a JSON body, or a 2xx body that is only
// `{"error": "..."}` (billing errors of Sale().OrderMany, Sale().BatchOrder, Account().CheckBalance).
// Branch on the type or Status, never on Message (it is localized).
//
// The status-specific errors (*AuthError, *BannedError, *NotFoundError, *ValidationError, *RateLimitError)
// embed it: errors.As(err, &apiErr) with apiErr *APIError matches every one of them.
type APIError struct {
	// Status is the HTTP status (200 for the billing quirk).
	Status int
	// Message is the server's `message` (or `error`), else the HTTP reason.
	Message string
	// Errors maps a field path (dot notation, e.g. `filters.type`) to messages; empty unless the server sent them.
	Errors map[string][]string
	// Body is the raw JSON body.
	Body json.RawMessage
}

func (e *APIError) Error() string {
	return "onlineproxy: HTTP " + strconv.Itoa(e.Status) + ": " + e.Message
}

// AuthError: 401 or 403 — missing or wrong token, API access disabled, IP not allowed, or another account's resource.
type AuthError struct{ APIError }

// Unwrap exposes the embedded *APIError to errors.As.
func (e *AuthError) Unwrap() error { return &e.APIError }

// BannedError: 456 — the account is banned.
type BannedError struct{ APIError }

// Unwrap exposes the embedded *APIError to errors.As.
func (e *BannedError) Unwrap() error { return &e.APIError }

// NotFoundError: 404 — the id in the path does not exist.
type NotFoundError struct{ APIError }

// Unwrap exposes the embedded *APIError to errors.As.
func (e *NotFoundError) Unwrap() error { return &e.APIError }

// ValidationError: 422 — validation failed; see Errors.
type ValidationError struct{ APIError }

// Unwrap exposes the embedded *APIError to errors.As.
func (e *ValidationError) Unwrap() error { return &e.APIError }

// RateLimitError: 429 — the rate limit (60/min Client API, 120/min v1) or a per-proxy cooldown.
type RateLimitError struct {
	APIError
	// RetryAfter is the seconds from the `Retry-After` header; nil when the server sent none (e.g. the
	// subscription limit).
	RetryAfter *int
}

// Unwrap exposes the embedded *APIError to errors.As.
func (e *RateLimitError) Unwrap() error { return &e.APIError }

// TransportError: network failure, request timeout, or a response that is not JSON where JSON was expected.
type TransportError struct {
	// Status is the HTTP status, 0 when no response arrived (network error, timeout).
	Status int
	// Body is the start of the response body (up to 500 bytes), empty when none.
	Body string
	// Err is the underlying error (net error, context.DeadlineExceeded, context.Canceled, JSON error), nil otherwise.
	Err error

	msg string
}

func (e *TransportError) Error() string { return "onlineproxy: " + e.msg }

// Unwrap returns the underlying error, so errors.Is(err, context.Canceled) works.
func (e *TransportError) Unwrap() error { return e.Err }
