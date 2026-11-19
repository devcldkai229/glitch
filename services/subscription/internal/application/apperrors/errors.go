// Package apperrors holds the Subscription use-case errors mapped to HTTP.
package apperrors

import "errors"

var (
	ErrInvalidInput   = errors.New("invalid input")
	ErrNotFound       = errors.New("not found")
	ErrForbidden      = errors.New("forbidden")
	ErrInactive       = errors.New("inactive")
	ErrUnavailable    = errors.New("unavailable")
	ErrConflict       = errors.New("conflict")
	ErrVersion        = errors.New("version conflict")
	ErrAlreadyCurrent = errors.New("already subscribed")
	ErrQuotaExceeded  = errors.New("quota exceeded")
	ErrDisabled       = errors.New("disabled")
	// ErrIdempotencyMismatch: the Idempotency-Key was used for another request.
	ErrIdempotencyMismatch = errors.New("idempotency mismatch")
)
