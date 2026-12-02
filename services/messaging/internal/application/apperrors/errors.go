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
	// ErrThreadClosed: the thread is LOCKED or ARCHIVED; replies are refused.
	ErrThreadClosed = errors.New("thread closed")
	// ErrReplyInvalid: reply_to_id is not a message of the same channel.
	ErrReplyInvalid = errors.New("reply target invalid")
	// ErrStickerInvalid: sticker_id is unknown, hidden, or combined with attachments.
	ErrStickerInvalid = errors.New("sticker invalid")
	// ErrNotEditable: sticker messages cannot be edited.
	ErrNotEditable = errors.New("not editable")
	// ErrNotThreadable: a thread reply cannot root another thread.
	ErrNotThreadable = errors.New("not threadable")
	// ErrPinLimit: the channel already has the maximum number of pins.
	ErrPinLimit = errors.New("pin limit reached")
)

// ErrQuotaExceeded is a plan limit (see QuotaError).
var ErrQuotaExceeded = errors.New("quota exceeded")

// QuotaError carries the plan feature and limit for an upgrade prompt.
type QuotaError struct {
	Feature string
	Limit   int64
}

func (e *QuotaError) Error() string { return "quota exceeded: " + e.Feature }

// Unwrap keeps errors.Is(err, ErrQuotaExceeded) working.
func (e *QuotaError) Unwrap() error { return ErrQuotaExceeded }

// ErrDMDenied: a DM send was refused by the DM rule (GL-ADR-031).
var ErrDMDenied = errors.New("dm denied")

// DMDeniedError carries Identity's reason: BLOCKING | DM_CLOSED | UNAVAILABLE.
type DMDeniedError struct{ Reason string }

func (e *DMDeniedError) Error() string { return "dm denied: " + e.Reason }

// Unwrap keeps errors.Is(err, ErrDMDenied) working.
func (e *DMDeniedError) Unwrap() error { return ErrDMDenied }
