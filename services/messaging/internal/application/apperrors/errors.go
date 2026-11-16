package apperrors

import "errors"

var (
	ErrInvalidInput        = errors.New("invalid input")
	ErrForbidden           = errors.New("forbidden")
	ErrNotFound            = errors.New("not found")
	ErrInactive            = errors.New("inactive")
	ErrUnavailable         = errors.New("unavailable")
	ErrIdempotencyMismatch = errors.New("idempotency mismatch")
	ErrVersionConflict     = errors.New("version conflict")
	ErrAttachmentInvalid   = errors.New("attachment invalid")
	ErrSlowmode            = errors.New("slowmode")
	ErrRateLimited         = errors.New("rate limited")
	// ErrReactionLimit: the message already has the maximum number of distinct reactions.
	ErrReactionLimit = errors.New("reaction limit reached")
	// ErrUnsupported: valid input for a feature that is not enabled yet (e.g. custom emoji).
	ErrUnsupported = errors.New("unsupported")
	// ErrUploadIncomplete: complete was called before the object reached storage.
	ErrUploadIncomplete = errors.New("upload incomplete")
	// ErrScanPending: the attachment is still being checked (only its uploader may view it).
	ErrScanPending = errors.New("scan pending")
)
