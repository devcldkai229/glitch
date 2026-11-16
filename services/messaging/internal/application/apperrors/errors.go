package apperrors

import "errors"

var (
	ErrInvalidInput           = errors.New("invalid input")
	ErrForbidden              = errors.New("forbidden")
	ErrNotFound               = errors.New("not found")
	ErrInactive               = errors.New("inactive")
	ErrUnavailable            = errors.New("unavailable")
	ErrIdempotencyMismatch    = errors.New("idempotency mismatch")
	ErrVersionConflict        = errors.New("version conflict")
	ErrAttachmentsUnsupported = errors.New("attachments unsupported")
	ErrSlowmode               = errors.New("slowmode")
	ErrRateLimited            = errors.New("rate limited")
)
