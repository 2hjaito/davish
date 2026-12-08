package api

import (
	"errors"
	"fmt"
	"regexp"
	"time"
)

// Error is a refusal from the API: the HTTP status and the stable code of
// spec section 12. It never carries the server's message, which the client
// must not show (the app maps codes to its own translated words), and which a
// hostile server could fill with anything.
type Error struct {
	Status int
	Code   string
	// RetryAfter is the wait the server asked for with a 429, or zero.
	RetryAfter time.Duration
}

func (e *Error) Error() string {
	if e.Code == "" {
		return fmt.Sprintf("sync api: HTTP %d", e.Status)
	}
	return fmt.Sprintf("sync api: HTTP %d %s", e.Status, e.Code)
}

// Is matches by code, so errors.Is(err, ErrStaleEpoch) works whatever the
// status was.
func (e *Error) Is(target error) bool {
	t, ok := target.(*Error) //nolint:errorlint // Is compares one level, as errors.Is expects
	return ok && t.Code != "" && t.Code == e.Code
}

// The codes the client acts on. Compare with errors.Is.
var (
	ErrInvalidRequest       = &Error{Code: "invalid_request"}
	ErrUnauthorized         = &Error{Code: "unauthorized"}
	ErrInvalidToken         = &Error{Code: "invalid_token"}
	ErrDeviceRevoked        = &Error{Code: "device_revoked"}
	ErrNotFound             = &Error{Code: "not_found"}
	ErrRateLimited          = &Error{Code: "rate_limited"}
	ErrTooLarge             = &Error{Code: "too_large"}
	ErrAuthorizationPending = &Error{Code: "authorization_pending"}
	ErrSlowDown             = &Error{Code: "slow_down"}
	ErrExpired              = &Error{Code: "expired"}
	ErrDenied               = &Error{Code: "denied"}
	ErrTooManyDevices       = &Error{Code: "too_many_devices"}
	ErrEmailNotVerified     = &Error{Code: "email_not_verified"}
	ErrNoKeys               = &Error{Code: "no_keys"}
	ErrConflict             = &Error{Code: "conflict"}
	ErrStaleEpoch           = &Error{Code: "stale_epoch"}
	ErrRekeyIncomplete      = &Error{Code: "rekey_incomplete"}
	ErrCursorExpired        = &Error{Code: "cursor_expired"}
	ErrOpIDReused           = &Error{Code: "op_id_reused"}
)

var (
	// ErrBadResponse means the server answered with something that is not the
	// API's shape: wrong JSON, a field out of range, a redirect. The client
	// treats it like a network failure and never acts on the content.
	ErrBadResponse = errors.New("sync api: unexpected response")
	// ErrResponseTooLarge means the answer passed the size the client accepts
	// for that route (spec section 9, rule 7).
	ErrResponseTooLarge = errors.New("sync api: response too large")
)

// codeShape is what a code may look like; anything else is dropped so a
// strange string never travels further into the app.
var codeShape = regexp.MustCompile(`^[a-z_]{1,40}$`)
