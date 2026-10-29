package httpapi

import (
	"encoding/json"
	"net/http"
	"strconv"
	"time"

	"github.com/devcldkai229/glitch/services/community/internal/application/banhistory"
	"github.com/devcldkai229/glitch/services/community/internal/application/banmember"
	"github.com/devcldkai229/glitch/services/community/internal/application/listbans"
	"github.com/devcldkai229/glitch/services/community/internal/application/unbanmember"
	"github.com/devcldkai229/glitch/services/community/internal/auth"
	"github.com/devcldkai229/glitch/services/community/internal/ports"
	"github.com/google/uuid"
)

type banBody struct {
	Reason          *string `json:"reason"`
	DurationSeconds *int64  `json:"duration_seconds"`
}

func banRecordJSON(r ports.BanRecordRow) map[string]any {
	body := map[string]any{
		"id":            r.ID.String(),
		"user_id":       r.UserID.String(),
		"actor_user_id": r.ActorUserID.String(),
		"starts_at":     r.StartsAt.UTC().Format(time.RFC3339),
		"status":        r.Status,
		"version":       r.Version,
	}
	if r.Reason != nil {
		body["reason"] = *r.Reason
	}
	if r.EndsAt != nil {
		body["ends_at"] = r.EndsAt.UTC().Format(time.RFC3339)
	}
	if r.RevokedAt != nil {
		body["revoked_at"] = r.RevokedAt.UTC().Format(time.RFC3339)
	}
	return body
}

func handleBanMember(h *banmember.Handler) http.HandlerFunc {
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
		id, err := uuid.Parse(r.PathValue("id"))
		if err != nil {
			writeError(w, http.StatusBadRequest, "invalid_input", "id must be a UUID")
			return
		}
		uid, err := uuid.Parse(r.PathValue("userId"))
		if err != nil {
			writeError(w, http.StatusBadRequest, "invalid_input", "userId must be a UUID")
			return
		}
		var req banBody
		_ = json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20)).Decode(&req)
		out, err := h.Handle(r.Context(), banmember.Input{
			Issuer: p.Issuer, Subject: p.Subject, CommunityID: id, TargetUserID: uid,
			Reason: req.Reason, DurationSeconds: req.DurationSeconds,
		})
		if err != nil {
			writeAppError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, banRecordJSON(out))
	}
}

func handleUnbanMember(h *unbanmember.Handler) http.HandlerFunc {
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
		id, err := uuid.Parse(r.PathValue("id"))
		if err != nil {
			writeError(w, http.StatusBadRequest, "invalid_input", "id must be a UUID")
			return
		}
		uid, err := uuid.Parse(r.PathValue("userId"))
		if err != nil {
			writeError(w, http.StatusBadRequest, "invalid_input", "userId must be a UUID")
			return
		}
		if err := h.Handle(r.Context(), unbanmember.Input{
			Issuer: p.Issuer, Subject: p.Subject, CommunityID: id, TargetUserID: uid,
		}); err != nil {
			writeAppError(w, err)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	}
}

func handleListBans(h *listbans.Handler) http.HandlerFunc {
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
		id, err := uuid.Parse(r.PathValue("id"))
		if err != nil {
			writeError(w, http.StatusBadRequest, "invalid_input", "id must be a UUID")
			return
		}
		limit := 50
		if raw := r.URL.Query().Get("limit"); raw != "" {
			n, err := strconv.Atoi(raw)
			if err != nil || n < 1 {
				writeError(w, http.StatusBadRequest, "invalid_input", "limit must be a positive integer")
				return
			}
			limit = n
		}
		out, err := h.Handle(r.Context(), listbans.Input{
			Issuer: p.Issuer, Subject: p.Subject, CommunityID: id,
			Cursor: r.URL.Query().Get("cursor"), Limit: limit,
		})
		if err != nil {
			writeAppError(w, err)
			return
		}
		items := make([]map[string]any, 0, len(out.Items))
		for _, it := range out.Items {
			row := map[string]any{
				"user_id":       it.UserID.String(),
				"actor_user_id": it.ActorUserID.String(),
				"starts_at":     it.StartsAt.UTC().Format(time.RFC3339),
				"version":       it.Version,
			}
			if it.Reason != nil {
				row["reason"] = *it.Reason
			}
			if it.EndsAt != nil {
				row["ends_at"] = it.EndsAt.UTC().Format(time.RFC3339)
			}
			items = append(items, row)
		}
		body := map[string]any{"items": items}
		if out.NextCursor != "" {
			body["next_cursor"] = out.NextCursor
		}
		writeJSON(w, http.StatusOK, body)
	}
}

func handleBanHistory(h *banhistory.Handler) http.HandlerFunc {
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
		id, err := uuid.Parse(r.PathValue("id"))
		if err != nil {
			writeError(w, http.StatusBadRequest, "invalid_input", "id must be a UUID")
			return
		}
		uid, err := uuid.Parse(r.PathValue("userId"))
		if err != nil {
			writeError(w, http.StatusBadRequest, "invalid_input", "userId must be a UUID")
			return
		}
		limit := 50
		if raw := r.URL.Query().Get("limit"); raw != "" {
			n, err := strconv.Atoi(raw)
			if err != nil || n < 1 {
				writeError(w, http.StatusBadRequest, "invalid_input", "limit must be a positive integer")
				return
			}
			limit = n
		}
		out, err := h.Handle(r.Context(), banhistory.Input{
			Issuer: p.Issuer, Subject: p.Subject, CommunityID: id, TargetUserID: uid,
			Cursor: r.URL.Query().Get("cursor"), Limit: limit,
		})
		if err != nil {
			writeAppError(w, err)
			return
		}
		items := make([]map[string]any, 0, len(out.Items))
		for _, it := range out.Items {
			row := map[string]any{
				"id":            it.ID.String(),
				"actor_user_id": it.ActorUserID.String(),
				"starts_at":     it.StartsAt.UTC().Format(time.RFC3339),
				"status":        it.Status,
				"version":       it.Version,
			}
			if it.Reason != nil {
				row["reason"] = *it.Reason
			}
			if it.EndsAt != nil {
				row["ends_at"] = it.EndsAt.UTC().Format(time.RFC3339)
			}
			if it.RevokedAt != nil {
				row["revoked_at"] = it.RevokedAt.UTC().Format(time.RFC3339)
			}
			items = append(items, row)
		}
		body := map[string]any{"items": items}
		if out.NextCursor != "" {
			body["next_cursor"] = out.NextCursor
		}
		writeJSON(w, http.StatusOK, body)
	}
}
