package httpapi

import (
	"context"
	"net/http"
	"strconv"
	"time"

	"github.com/devcldkai229/glitch/services/community/internal/application/internalauthz"
	"github.com/google/uuid"
)

// PublicCommunityReader filters community ids to ACTIVE, PUBLIC ones.
type PublicCommunityReader interface {
	PublicCommunities(ctx context.Context, ids []uuid.UUID) ([]uuid.UUID, error)
}

// maxPublicCommunities bounds one POST /internal/v1/communities/public.
const maxPublicCommunities = 200

// POST /internal/v1/channels/readable {user_id, community_id, category_id?, need?}
// → {channel_ids, policy_version, ttl_ms}. Publishing category and channel
// lists (GL-ADR-038); same evaluator as authz/check.
func handleInternalReadable(h *internalauthz.ReadableHandler) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if h == nil {
			writeError(w, http.StatusServiceUnavailable, "unavailable", "handler not configured")
			return
		}
		var body struct {
			UserID      string   `json:"user_id"`
			CommunityID string   `json:"community_id"`
			CategoryID  string   `json:"category_id"`
			Need        []string `json:"need"`
		}
		if !decodeInternalJSON(w, r, &body) {
			return
		}
		userID, err1 := uuid.Parse(body.UserID)
		communityID, err2 := uuid.Parse(body.CommunityID)
		if err1 != nil || err2 != nil {
			writeError(w, http.StatusBadRequest, "invalid_input", "user_id and community_id must be UUIDs")
			return
		}
		in := internalauthz.ReadableInput{UserID: userID, CommunityID: communityID, Need: body.Need}
		if body.CategoryID != "" {
			cat, err := uuid.Parse(body.CategoryID)
			if err != nil {
				writeError(w, http.StatusBadRequest, "invalid_input", "category_id must be a UUID")
				return
			}
			in.CategoryID = &cat
		}
		out, err := h.Handle(r.Context(), in)
		if err != nil {
			writeAppError(w, err)
			return
		}
		ids := make([]string, len(out.ChannelIDs))
		for i, id := range out.ChannelIDs {
			ids[i] = id.String()
		}
		writeJSON(w, http.StatusOK, map[string]any{
			"channel_ids": ids, "policy_version": out.PolicyVersion, "ttl_ms": out.TTLMS,
		})
	}
}

// POST /internal/v1/communities/public {community_ids} → {community_ids}: the
// ACTIVE, PUBLIC ones (COMMUNITY Glints with audience PUBLIC, guest reads).
func handleInternalPublicCommunities(repo PublicCommunityReader) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if repo == nil {
			writeError(w, http.StatusServiceUnavailable, "unavailable", "handler not configured")
			return
		}
		var body struct {
			CommunityIDs []string `json:"community_ids"`
		}
		if !decodeInternalJSON(w, r, &body) {
			return
		}
		if len(body.CommunityIDs) == 0 || len(body.CommunityIDs) > maxPublicCommunities {
			writeError(w, http.StatusBadRequest, "invalid_input", "community_ids must hold 1..200 ids")
			return
		}
		ids := make([]uuid.UUID, len(body.CommunityIDs))
		for i, raw := range body.CommunityIDs {
			id, err := uuid.Parse(raw)
			if err != nil {
				writeError(w, http.StatusBadRequest, "invalid_input", "community_ids must be UUIDs")
				return
			}
			ids[i] = id
		}
		out, err := repo.PublicCommunities(r.Context(), ids)
		if err != nil {
			writeAppError(w, err)
			return
		}
		strs := make([]string, len(out))
		for i, id := range out {
			strs[i] = id.String()
		}
		writeJSON(w, http.StatusOK, map[string]any{"community_ids": strs})
	}
}

// TrendingGlintReader ranks eligible Glint ids (discovery read model).
type TrendingGlintReader interface {
	TrendingGlints(ctx context.Context, limit int, now time.Time) ([]uuid.UUID, error)
}

// GET /internal/v1/discovery/trending-glints?limit=1..100 → {glint_ids}.
// Ids only: Publishing re-checks each one against the viewer.
func handleInternalTrendingGlints(repo TrendingGlintReader) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if repo == nil {
			writeError(w, http.StatusServiceUnavailable, "unavailable", "handler not configured")
			return
		}
		limit := 50
		if raw := r.URL.Query().Get("limit"); raw != "" {
			n, err := strconv.Atoi(raw)
			if err != nil || n < 1 || n > 100 {
				writeError(w, http.StatusBadRequest, "invalid_input", "limit must be 1..100")
				return
			}
			limit = n
		}
		ids, err := repo.TrendingGlints(r.Context(), limit, time.Now().UTC())
		if err != nil {
			writeAppError(w, err)
			return
		}
		strs := make([]string, len(ids))
		for i, id := range ids {
			strs[i] = id.String()
		}
		writeJSON(w, http.StatusOK, map[string]any{"glint_ids": strs})
	}
}
