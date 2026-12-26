package httpapi

import (
	"encoding/json"
	"net/http"
	"strconv"
	"time"

	"github.com/devcldkai229/glitch/services/identity/internal/application/createblock"
	"github.com/devcldkai229/glitch/services/identity/internal/application/listblocks"
	"github.com/devcldkai229/glitch/services/identity/internal/application/unblock"
	"github.com/devcldkai229/glitch/services/identity/internal/auth"
	"github.com/devcldkai229/glitch/services/identity/internal/domain/userprofile"
	"github.com/google/uuid"
)

type createBlockRequest struct {
	BlockedUserID string  `json:"blocked_user_id"`
	ExpiresAt     *string `json:"expires_at"`
}

type blockResponse struct {
	ID            string  `json:"id"`
	BlockedUserID string  `json:"blocked_user_id"`
	ReasonCode    *string `json:"reason_code,omitempty"`
	ExpiresAt     *string `json:"expires_at,omitempty"`
	CreatedAt     string  `json:"created_at"`
	UpdatedAt     string  `json:"updated_at"`
	Version       int64   `json:"version"`
}

type blockListItemResponse struct {
	ID              string  `json:"id"`
	BlockedUserID   string  `json:"blocked_user_id"`
	Handle          string  `json:"handle,omitempty"`
	DisplayName     string  `json:"display_name,omitempty"`
	AvatarKind      string  `json:"avatar_kind,omitempty"`
	AvatarSeed      *string `json:"avatar_seed,omitempty"`
	AvatarObjectKey *string `json:"avatar_object_key,omitempty"`
	ReasonCode      *string `json:"reason_code,omitempty"`
	ExpiresAt       *string `json:"expires_at,omitempty"`
	CreatedAt       string  `json:"created_at"`
	UpdatedAt       string  `json:"updated_at"`
	Version         int64   `json:"version"`
}

func handlePostBlock(h *createblock.Handler) http.HandlerFunc {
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
		var req createBlockRequest
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20)).Decode(&req); err != nil {
			writeError(w, http.StatusBadRequest, "invalid_input", "invalid JSON body")
			return
		}
		blockedID, err := uuid.Parse(req.BlockedUserID)
		if err != nil {
			writeError(w, http.StatusBadRequest, "invalid_input", "blocked_user_id must be a UUID")
			return
		}
		b, err := h.Handle(r.Context(), createblock.Input{
			Issuer:        p.Issuer,
			Subject:       p.Subject,
			BlockedUserID: blockedID,
			ExpiresAtSet:  req.ExpiresAt != nil,
		})
		if err != nil {
			writeAppError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, toBlockResponse(b))
	}
}

func handleListBlocks(h *listblocks.Handler) http.HandlerFunc {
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
		limit := 0
		if raw := r.URL.Query().Get("limit"); raw != "" {
			n, err := strconv.Atoi(raw)
			if err != nil {
				writeError(w, http.StatusBadRequest, "invalid_input", "limit must be an integer")
				return
			}
			limit = n
		}
		out, err := h.Handle(r.Context(), listblocks.Input{
			Issuer:  p.Issuer,
			Subject: p.Subject,
			Limit:   limit,
			Cursor:  r.URL.Query().Get("cursor"),
		})
		if err != nil {
			writeAppError(w, err)
			return
		}
		items := make([]blockListItemResponse, 0, len(out.Items))
		for _, it := range out.Items {
			items = append(items, toBlockListItem(it))
		}
		body := map[string]any{"items": items}
		if out.NextCursor != "" {
			body["next_cursor"] = out.NextCursor
		}
		writeJSON(w, http.StatusOK, body)
	}
}

func handleDeleteBlock(h *unblock.Handler) http.HandlerFunc {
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
		blockedID, err := uuid.Parse(r.PathValue("userId"))
		if err != nil {
			writeError(w, http.StatusBadRequest, "invalid_input", "userId must be a UUID")
			return
		}
		if err := h.Handle(r.Context(), unblock.Input{
			Issuer:        p.Issuer,
			Subject:       p.Subject,
			BlockedUserID: blockedID,
		}); err != nil {
			writeAppError(w, err)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	}
}

func toBlockResponse(b userprofile.Block) blockResponse {
	var reason *string
	if b.ReasonCode != nil {
		s := string(*b.ReasonCode)
		reason = &s
	}
	var exp *string
	if b.ExpiresAt != nil {
		s := b.ExpiresAt.UTC().Format(time.RFC3339)
		exp = &s
	}
	return blockResponse{
		ID:            b.ID.String(),
		BlockedUserID: b.BlockedUserID.String(),
		ReasonCode:    reason,
		ExpiresAt:     exp,
		CreatedAt:     b.CreatedAt.UTC().Format(time.RFC3339),
		UpdatedAt:     b.UpdatedAt.UTC().Format(time.RFC3339),
		Version:       b.Version,
	}
}

func toBlockListItem(it listblocks.Item) blockListItemResponse {
	b := toBlockResponse(it.Block)
	return blockListItemResponse{
		ID:              b.ID,
		BlockedUserID:   b.BlockedUserID,
		Handle:          it.Handle,
		DisplayName:     it.DisplayName,
		AvatarKind:      string(it.AvatarKind),
		AvatarSeed:      it.AvatarSeed,
		AvatarObjectKey: it.AvatarObjectKey,
		ReasonCode:      b.ReasonCode,
		ExpiresAt:       b.ExpiresAt,
		CreatedAt:       b.CreatedAt,
		UpdatedAt:       b.UpdatedAt,
		Version:         b.Version,
	}
}
