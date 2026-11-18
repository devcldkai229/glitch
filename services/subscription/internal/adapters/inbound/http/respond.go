package httpapi

import (
	"encoding/json"
	"errors"
	"net/http"

	"github.com/devcldkai229/glitch/services/subscription/internal/application/apperrors"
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

const maxBody = 1 << 20

func decodeJSON(w http.ResponseWriter, r *http.Request, dst any) bool {
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxBody))
	dec.DisallowUnknownFields()
	if err := dec.Decode(dst); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_input", "invalid JSON body")
		return false
	}
	return true
}

func writeAppError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, apperrors.ErrInvalidInput):
		writeError(w, http.StatusBadRequest, "invalid_input", "invalid request")
	case errors.Is(err, apperrors.ErrNotFound):
		writeError(w, http.StatusNotFound, "NOT_FOUND", "resource not found")
	case errors.Is(err, apperrors.ErrForbidden):
		writeError(w, http.StatusForbidden, "FORBIDDEN", "forbidden")
	case errors.Is(err, apperrors.ErrInactive):
		writeError(w, http.StatusForbidden, "FORBIDDEN", "account is not active")
	case errors.Is(err, apperrors.ErrUnavailable):
		writeError(w, http.StatusServiceUnavailable, "unavailable", "dependency temporarily unavailable")
	case errors.Is(err, apperrors.ErrAlreadyCurrent):
		writeError(w, http.StatusConflict, "ALREADY_SUBSCRIBED", "subscriber already has a current subscription")
	case errors.Is(err, apperrors.ErrConflict):
		writeError(w, http.StatusConflict, "CONFLICT", "the subscription cannot do that in its current state")
	case errors.Is(err, apperrors.ErrVersion):
		writeError(w, http.StatusPreconditionFailed, "VERSION_CONFLICT", "resource was updated concurrently")
	case errors.Is(err, apperrors.ErrIdempotencyMismatch):
		writeError(w, http.StatusConflict, "IDEMPOTENCY_MISMATCH", "Idempotency-Key reused for a different request")
	case errors.Is(err, apperrors.ErrQuotaExceeded):
		writeError(w, http.StatusConflict, "QUOTA_EXCEEDED", "quota exceeded")
	case errors.Is(err, apperrors.ErrDisabled):
		writeError(w, http.StatusNotFound, "NOT_FOUND", "resource not found")
	default:
		writeError(w, http.StatusInternalServerError, "internal_error", "unexpected error")
	}
}
