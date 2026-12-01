package httpapi

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"time"

	"github.com/devcldkai229/glitch/services/identity/internal/application/canceldeletion"
	"github.com/devcldkai229/glitch/services/identity/internal/application/getdeletion"
	"github.com/devcldkai229/glitch/services/identity/internal/application/requestdeletion"
	"github.com/devcldkai229/glitch/services/identity/internal/auth"
	"github.com/devcldkai229/glitch/services/identity/internal/domain/accountdeletion"
	"github.com/google/uuid"
)

type deletionRequestResponse struct {
	ID           string  `json:"id"`
	State        string  `json:"state"`
	ScheduledFor *string `json:"scheduled_for,omitempty"`
	RequestedAt  string  `json:"requested_at"`
	LegalHold    bool    `json:"legal_hold"`
	Version      int64   `json:"version"`
}

func handlePostDeletionRequest(h *requestdeletion.Handler) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if h == nil {
			writeError(w, http.StatusServiceUnavailable, "unavailable", "handler not configured")
			return
		}
		p, ok := auth.PrincipalFrom(r.Context())
		if !ok {
			writeError(w, http.StatusUnauthorized, "unauthorized", "missing principal")
			return
		}
		keyRaw := r.Header.Get("Idempotency-Key")
		key, err := uuid.Parse(keyRaw)
		if err != nil || key == uuid.Nil {
			writeError(w, http.StatusBadRequest, "invalid_input", "Idempotency-Key must be a UUID")
			return
		}
		body := http.MaxBytesReader(w, r.Body, 1<<20)
		defer body.Close()
		raw, err := io.ReadAll(body)
		if err != nil {
			writeError(w, http.StatusBadRequest, "invalid_input", "invalid body")
			return
		}
		if len(raw) > 0 {
			var probe map[string]json.RawMessage
			if err := json.Unmarshal(raw, &probe); err != nil {
				writeError(w, http.StatusBadRequest, "invalid_input", "invalid JSON body")
				return
			}
			for k := range probe {
				switch k {
				case "user_id", "legal_hold", "scheduled_for", "processed_at", "failure_code", "state":
					writeError(w, http.StatusBadRequest, "invalid_input", "client cannot set "+k)
					return
				}
			}
		}

		out, err := h.Handle(r.Context(), requestdeletion.Input{
			Issuer:         p.Issuer,
			Subject:        p.Subject,
			IdempotencyKey: key,
		})
		var owns *requestdeletion.OwnsCommunitiesError
		if errors.As(err, &owns) {
			writeOwnsCommunities(w, owns)
			return
		}
		if err != nil {
			writeAppError(w, err)
			return
		}
		status := http.StatusAccepted
		if !out.Created {
			status = http.StatusOK
		}
		writeJSON(w, status, toDeletionResponse(out.Request))
	}
}

func toDeletionResponse(req accountdeletion.Request) deletionRequestResponse {
	var scheduled *string
	if req.ScheduledFor != nil {
		s := req.ScheduledFor.UTC().Format(time.RFC3339)
		scheduled = &s
	}
	return deletionRequestResponse{
		ID:           req.ID.String(),
		State:        string(req.State),
		ScheduledFor: scheduled,
		RequestedAt:  req.RequestedAt.UTC().Format(time.RFC3339),
		LegalHold:    req.LegalHold,
		Version:      req.Version,
	}
}

func handleGetDeletionRequest(h *getdeletion.Handler) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if h == nil {
			writeError(w, http.StatusServiceUnavailable, "unavailable", "handler not configured")
			return
		}
		p, ok := auth.PrincipalFrom(r.Context())
		if !ok {
			writeError(w, http.StatusUnauthorized, "unauthorized", "missing principal")
			return
		}
		out, err := h.Handle(r.Context(), getdeletion.Input{Issuer: p.Issuer, Subject: p.Subject})
		if errors.Is(err, getdeletion.ErrNotFound) {
			// No open request is a normal state, not a missing resource: 200 null.
			writeJSON(w, http.StatusOK, nil)
			return
		}
		if err != nil {
			writeAppError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, toDeletionResponse(out))
	}
}

func handleCancelDeletionRequest(h *canceldeletion.Handler) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if h == nil {
			writeError(w, http.StatusServiceUnavailable, "unavailable", "handler not configured")
			return
		}
		p, ok := auth.PrincipalFrom(r.Context())
		if !ok {
			writeError(w, http.StatusUnauthorized, "unauthorized", "missing principal")
			return
		}
		out, err := h.Handle(r.Context(), canceldeletion.Input{Issuer: p.Issuer, Subject: p.Subject})
		if err != nil {
			writeAppError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, toDeletionResponse(out))
	}
}

// writeOwnsCommunities answers 409 with the communities to hand over first.
func writeOwnsCommunities(w http.ResponseWriter, e *requestdeletion.OwnsCommunitiesError) {
	writeJSON(w, http.StatusConflict, map[string]any{
		"error":       "owns_communities",
		"message":     "transfer ownership or archive these communities before deleting the account",
		"communities": e.Communities,
	})
}
