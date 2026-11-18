package httpapi

import (
	"encoding/base64"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/devcldkai229/glitch/services/notification/internal/application/inbox"
	"github.com/devcldkai229/glitch/services/notification/internal/application/prefs"
	"github.com/devcldkai229/glitch/services/notification/internal/ports"
	"github.com/google/uuid"
)

type errorBody struct {
	Error   string `json:"error"`
	Message string `json:"message"`
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func writeError(w http.ResponseWriter, status int, code, message string) {
	writeJSON(w, status, errorBody{Error: code, Message: message})
}

const maxBody = 64 << 10

func decodeJSON(w http.ResponseWriter, r *http.Request, dst any) bool {
	if r.Body == nil || r.ContentLength == 0 {
		return true // empty body = all defaults
	}
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxBody))
	dec.DisallowUnknownFields()
	if err := dec.Decode(dst); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_input", "invalid JSON body")
		return false
	}
	return true
}

// writeAppError maps use-case errors; SQL/HTTP details never reach clients.
func writeAppError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, inbox.ErrInvalidInput), errors.Is(err, prefs.ErrInvalidInput):
		writeError(w, http.StatusBadRequest, "invalid_input", "invalid request")
	case errors.Is(err, inbox.ErrNotFound), errors.Is(err, ports.ErrNotFound):
		writeError(w, http.StatusNotFound, "NOT_FOUND", "notification not found")
	case errors.Is(err, inbox.ErrInactive):
		writeError(w, http.StatusForbidden, "FORBIDDEN", "account is not active")
	case errors.Is(err, inbox.ErrUnavailable), errors.Is(err, ports.ErrUnavailable):
		writeError(w, http.StatusServiceUnavailable, "unavailable", "dependency temporarily unavailable")
	case errors.Is(err, prefs.ErrVersion):
		writeError(w, http.StatusPreconditionFailed, "VERSION_CONFLICT", "preference was changed; reload it")
	case errors.Is(err, prefs.ErrLimit):
		writeError(w, http.StatusConflict, "LIMIT_REACHED", "too many preference overrides")
	default:
		writeError(w, http.StatusInternalServerError, "internal_error", "unexpected error")
	}
}

// Cursor: base64url("<unix nanos>.<uuid>"), opaque to clients.
func encodeCursor(c *ports.Cursor) *string {
	if c == nil {
		return nil
	}
	s := base64.RawURLEncoding.EncodeToString([]byte(c.CreatedAt.UTC().Format(time.RFC3339Nano) + "|" + c.ID.String()))
	return &s
}

func decodeCursor(raw string) (*ports.Cursor, bool) {
	if raw == "" {
		return nil, true
	}
	b, err := base64.RawURLEncoding.DecodeString(raw)
	if err != nil {
		return nil, false
	}
	at, id, ok := strings.Cut(string(b), "|")
	if !ok {
		return nil, false
	}
	t, err := time.Parse(time.RFC3339Nano, at)
	if err != nil {
		return nil, false
	}
	u, err := uuid.Parse(id)
	if err != nil {
		return nil, false
	}
	return &ports.Cursor{CreatedAt: t, ID: u}, true
}

func optUUID(raw string) (*uuid.UUID, bool) {
	if raw == "" {
		return nil, true
	}
	id, err := uuid.Parse(raw)
	if err != nil {
		return nil, false
	}
	return &id, true
}
