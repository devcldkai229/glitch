package httpapi

import (
	"encoding/json"
	"errors"
	"net/http"

	"github.com/devcldkai229/glitch/services/messaging/internal/application/apperrors"
)

type errorBody struct {
	Error   string `json:"error"`
	Message string `json:"message"`
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func writeError(w http.ResponseWriter, status int, code, message string) {
	writeJSON(w, status, errorBody{Error: code, Message: message})
}

func writeAppError(w http.ResponseWriter, err error) {
	var dm *apperrors.DMDeniedError
	if errors.As(err, &dm) {
		// The composer shows why: the sender blocked them, DMs are friends-only,
		// or the user is unavailable (one code for "blocked you" and inactive).
		writeError(w, http.StatusForbidden, "DM_"+dm.Reason, "you cannot send messages to this user")
		return
	}
	var quota *apperrors.QuotaError
	if errors.As(err, &quota) {
		writeJSON(w, http.StatusConflict, map[string]any{
			"error": "QUOTA_EXCEEDED", "message": "plan limit reached", "feature": quota.Feature, "limit": quota.Limit,
		})
		return
	}
	switch {
	case errors.Is(err, apperrors.ErrInvalidInput):
		writeError(w, http.StatusBadRequest, "invalid_input", "invalid request")
	case errors.Is(err, apperrors.ErrForbidden):
		writeError(w, http.StatusForbidden, "FORBIDDEN", "forbidden")
	case errors.Is(err, apperrors.ErrNotFound):
		writeError(w, http.StatusNotFound, "NOT_FOUND", "resource not found")
	case errors.Is(err, apperrors.ErrInactive):
		writeError(w, http.StatusForbidden, "FORBIDDEN", "account is not active")
	case errors.Is(err, apperrors.ErrUnavailable):
		writeError(w, http.StatusServiceUnavailable, "unavailable", "dependency temporarily unavailable")
	case errors.Is(err, apperrors.ErrIdempotencyMismatch):
		writeError(w, http.StatusConflict, "IDEMPOTENCY_MISMATCH", "client_message_id reused with different body")
	case errors.Is(err, apperrors.ErrVersionConflict):
		writeError(w, http.StatusPreconditionFailed, "VERSION_CONFLICT", "resource was updated concurrently")
	case errors.Is(err, apperrors.ErrAttachmentInvalid):
		writeError(w, http.StatusUnprocessableEntity, "ATTACHMENT_INVALID", "attachments must be your own completed uploads in this community")
	case errors.Is(err, apperrors.ErrSlowmode):
		writeError(w, http.StatusTooManyRequests, "SLOWMODE", "slowmode active for this channel")
	case errors.Is(err, apperrors.ErrRateLimited):
		writeError(w, http.StatusTooManyRequests, "RATE_LIMITED", "rate limit exceeded")
	case errors.Is(err, apperrors.ErrReactionLimit):
		writeError(w, http.StatusUnprocessableEntity, "REACTION_LIMIT", "too many distinct reactions on this message")
	case errors.Is(err, apperrors.ErrUnsupported):
		writeError(w, http.StatusUnprocessableEntity, "UNSUPPORTED", "not available in this release")
	case errors.Is(err, apperrors.ErrUploadIncomplete):
		writeError(w, http.StatusConflict, "UPLOAD_INCOMPLETE", "object not found in storage; upload it first")
	case errors.Is(err, apperrors.ErrScanPending):
		writeError(w, http.StatusConflict, "SCAN_PENDING", "attachment is still being processed")
	case errors.Is(err, apperrors.ErrThreadClosed):
		writeError(w, http.StatusConflict, "THREAD_CLOSED", "thread is locked or archived")
	case errors.Is(err, apperrors.ErrStickerInvalid):
		writeError(w, http.StatusUnprocessableEntity, "STICKER_INVALID", "sticker_id must name an available sticker and cannot be combined with attachments")
	case errors.Is(err, apperrors.ErrNotEditable):
		writeError(w, http.StatusConflict, "NOT_EDITABLE", "sticker messages cannot be edited")
	case errors.Is(err, apperrors.ErrReplyInvalid):
		writeError(w, http.StatusUnprocessableEntity, "REPLY_INVALID", "reply_to_id must be a message of this channel")
	case errors.Is(err, apperrors.ErrNotThreadable):
		writeError(w, http.StatusUnprocessableEntity, "NOT_THREADABLE", "a thread reply cannot start a thread")
	case errors.Is(err, apperrors.ErrPinLimit):
		writeError(w, http.StatusUnprocessableEntity, "PIN_LIMIT", "this channel already has the maximum number of pins")
	default:
		writeError(w, http.StatusInternalServerError, "internal_error", "unexpected error")
	}
}
