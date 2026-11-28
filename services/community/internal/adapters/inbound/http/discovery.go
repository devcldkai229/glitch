package httpapi

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strconv"
	"strings"

	"github.com/devcldkai229/glitch/services/community/internal/adapters/outbound/postgres"
	"github.com/devcldkai229/glitch/services/community/internal/adapters/outbound/s3store"
	"github.com/devcldkai229/glitch/services/community/internal/application/apperrors"
	"github.com/devcldkai229/glitch/services/community/internal/application/discovery"
	"github.com/devcldkai229/glitch/services/community/internal/auth"
	domain "github.com/devcldkai229/glitch/services/community/internal/domain/discovery"
	"github.com/google/uuid"
)

// AssetReader streams community images from object storage.
type AssetReader interface {
	GetObject(ctx context.Context, objectKey string) (io.ReadCloser, string, int64, error)
}

// registerDiscovery mounts the Home & Discover reads (GL-ADR-033).
func registerDiscovery(mux *http.ServeMux, deps Deps, authMW, optAuthMW, internalMW func(http.Handler) http.Handler) {
	q := deps.Discovery
	if q == nil {
		return
	}
	mux.Handle("GET /v1/discovery/communities", optAuthMW(http.HandlerFunc(handleDiscoveryCommunities(q))))
	mux.Handle("GET /v1/discovery/pulse", optAuthMW(http.HandlerFunc(handleDiscoveryPulse(q))))
	mux.Handle("GET /v1/discovery/discussions", optAuthMW(http.HandlerFunc(handleDiscoveryDiscussions(q))))
	mux.Handle("GET /v1/discovery/languages", optAuthMW(http.HandlerFunc(handleDiscoveryLanguages(q))))
	mux.Handle("POST /v1/discovery/channels", optAuthMW(http.HandlerFunc(handleDiscoveryChannels(q))))
	mux.Handle("GET /v1/me/home-index", authMW(http.HandlerFunc(handleHomeIndex(q))))
	mux.Handle("GET /v1/communities/{id}/assets/{kind}", optAuthMW(http.HandlerFunc(handleCommunityAsset(q, deps.Assets))))
	mux.Handle("POST /internal/v1/channels/guest-visible", internalMW(http.HandlerFunc(handleGuestVisible(q))))
}

func splitCSV(v string, max int) []string {
	if v == "" {
		return nil
	}
	var out []string
	for _, p := range strings.Split(v, ",") {
		if p = strings.TrimSpace(p); p != "" {
			out = append(out, p)
		}
		if len(out) >= max {
			break
		}
	}
	return out
}

func parseIDs(v string, max int) ([]uuid.UUID, bool) {
	var out []uuid.UUID
	for _, s := range splitCSV(v, max) {
		id, err := uuid.Parse(s)
		if err != nil {
			return nil, false
		}
		out = append(out, id)
	}
	return out, true
}

// assetVersion is a short content-addressed token for an object key: the
// image URL changes when the image does, so it can be cached forever.
func assetVersion(key *string) any {
	if key == nil || *key == "" {
		return nil
	}
	h := sha256.Sum256([]byte(*key))
	return hex.EncodeToString(h[:6])
}

func cardJSON(c postgres.Card) map[string]any {
	stats := map[string]any{"authors_7d": nil, "messages_7d": nil, "growth_pct": nil}
	if c.Authors7d >= domain.MinRisingAuthors {
		stats["authors_7d"] = c.Authors7d
	}
	if c.Messages7d > 0 {
		stats["messages_7d"] = c.Messages7d
	}
	if g := domain.GrowthPct(c.Activity7d, c.ActivityPrev7d); g != nil {
		stats["growth_pct"] = *g
	}
	topics := c.TopicKeys
	if topics == nil {
		topics = []string{}
	}
	return map[string]any{
		"id": c.ID.String(), "slug": c.Slug, "name": c.Name, "description": c.Description,
		"member_count": c.MemberCount, "topic_keys": topics, "primary_language": c.Language, "join_policy": c.JoinPolicy,
		"created_at": c.CreatedAt.UTC().Format("2006-01-02T15:04:05Z07:00"),
		"icon_v":     assetVersion(c.IconObjectKey), "banner_v": assetVersion(c.BannerObjectKey),
		"stats": stats,
	}
}

func handleDiscoveryCommunities(q *discovery.Query) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		v := r.URL.Query()
		ids, ok := parseIDs(v.Get("ids"), 60)
		if !ok {
			writeError(w, http.StatusBadRequest, "invalid_input", "ids must be UUIDs")
			return
		}
		limit, _ := strconv.Atoi(v.Get("limit"))
		offset, _ := strconv.Atoi(v.Get("offset"))
		f := postgres.ListFilter{
			Sort: v.Get("sort"), Topics: splitCSV(v.Get("topic"), 60), Language: strings.ToLower(v.Get("lang")),
			Query: v.Get("q"), IDs: ids, Limit: limit, Offset: offset,
		}
		if intent := v.Get("intent"); intent != "" {
			in, ok := domain.Intents[intent]
			if !ok {
				writeError(w, http.StatusBadRequest, "invalid_input", "unknown intent")
				return
			}
			f.Topics = in.TopicKeys(domain.CatalogKeys())
		}
		cards, err := q.Communities(r.Context(), f)
		if err != nil {
			writeAppError(w, err)
			return
		}
		items := make([]map[string]any, 0, len(cards))
		for _, c := range cards {
			items = append(items, cardJSON(c))
		}
		w.Header().Set("Cache-Control", "private, max-age=30")
		writeJSON(w, http.StatusOK, map[string]any{"items": items})
	}
}

func handleDiscoveryPulse(q *discovery.Query) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		pulse, err := q.Pulse(r.Context())
		if err != nil {
			writeAppError(w, err)
			return
		}
		items := make([]map[string]any, 0, len(pulse))
		for _, p := range pulse {
			top := make([]string, 0, len(p.Top))
			for _, id := range p.Top {
				top = append(top, id.String())
			}
			items = append(items, map[string]any{
				"topic_key": p.TopicKey, "category": domain.Category(p.TopicKey), "communities": p.Communities,
				"active_communities_24h": p.ActiveCommunities, "activity_24h": p.Activity24h, "activity_7d": p.Activity7d,
				"spark": p.Spark, "top_community_ids": top,
			})
		}
		w.Header().Set("Cache-Control", "private, max-age=60")
		writeJSON(w, http.StatusOK, map[string]any{"items": items})
	}
}

func handleDiscoveryDiscussions(q *discovery.Query) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		v := r.URL.Query()
		ids, ok := parseIDs(v.Get("community_ids"), 60)
		if !ok {
			writeError(w, http.StatusBadRequest, "invalid_input", "community_ids must be UUIDs")
			return
		}
		limit, _ := strconv.Atoi(v.Get("limit"))
		ds, err := q.Discussions(r.Context(), splitCSV(v.Get("topic"), 60), ids, limit)
		if err != nil {
			writeAppError(w, err)
			return
		}
		items := make([]map[string]any, 0, len(ds))
		for _, d := range ds {
			var creator any
			if d.CreatedBy != nil {
				creator = d.CreatedBy.String() // the BFF filters blocked authors, never shown
			}
			items = append(items, map[string]any{
				"thread_id": d.ThreadID.String(), "community_id": d.CommunityID.String(), "channel_id": d.ChannelID.String(),
				"name": d.Name, "reply_count": d.ReplyCount, "last_activity_at": d.LastActivityAt.UTC().Format("2006-01-02T15:04:05Z07:00"),
				"community_slug": d.CommunitySlug, "community_name": d.CommunityName, "topic_keys": d.TopicKeys,
				"created_by": creator,
			})
		}
		w.Header().Set("Cache-Control", "private, max-age=30")
		writeJSON(w, http.StatusOK, map[string]any{"items": items})
	}
}

func handleDiscoveryLanguages(q *discovery.Query) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		langs, err := q.Languages(r.Context())
		if err != nil {
			writeAppError(w, err)
			return
		}
		items := make([]map[string]any, 0, len(langs))
		for _, l := range langs {
			items = append(items, map[string]any{"language": l.Language, "communities": l.Communities})
		}
		writeJSON(w, http.StatusOK, map[string]any{"items": items})
	}
}

func handleDiscoveryChannels(q *discovery.Query) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			CommunityIDs []string `json:"community_ids"`
		}
		r.Body = http.MaxBytesReader(w, r.Body, 16<<10)
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			writeError(w, http.StatusBadRequest, "invalid_input", "invalid JSON")
			return
		}
		ids, ok := parseIDs(strings.Join(body.CommunityIDs, ","), 50)
		if !ok {
			writeError(w, http.StatusBadRequest, "invalid_input", "community_ids must be UUIDs")
			return
		}
		chans, err := q.PublicChannels(r.Context(), ids)
		if err != nil {
			writeAppError(w, err)
			return
		}
		items := make([]map[string]any, 0, len(chans))
		for _, c := range chans {
			items = append(items, map[string]any{
				"id": c.ID.String(), "community_id": c.CommunityID.String(), "name": c.Name, "channel_type": c.Type,
				"topic": c.Topic, "user_limit": c.UserLimit,
			})
		}
		writeJSON(w, http.StatusOK, map[string]any{"items": items})
	}
}

func handleHomeIndex(q *discovery.Query) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		p, ok := auth.PrincipalFrom(r.Context())
		if !ok {
			writeError(w, http.StatusUnauthorized, "unauthorized", "missing principal")
			return
		}
		home, err := q.HomeIndex(r.Context(), p.Issuer, p.Subject)
		if err != nil {
			writeAppError(w, err)
			return
		}
		items := make([]map[string]any, 0, len(home))
		for _, h := range home {
			card := cardJSON(h.Card)
			chans := make([]map[string]any, 0, len(h.Channels))
			for _, c := range h.Channels {
				chans = append(chans, map[string]any{
					"id": c.ID.String(), "name": c.Name, "channel_type": c.ChannelType, "state": c.State,
					"user_limit": c.UserLimit, "nsfw": c.NSFW,
				})
			}
			card["channels"] = chans
			items = append(items, card)
		}
		w.Header().Set("Cache-Control", "private, no-store")
		writeJSON(w, http.StatusOK, map[string]any{"items": items})
	}
}

func handleCommunityAsset(q *discovery.Query, store AssetReader) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		id, err := uuid.Parse(r.PathValue("id"))
		if err != nil || store == nil {
			writeError(w, http.StatusNotFound, "not_found", "no image")
			return
		}
		issuer, subject := "", ""
		if p, ok := auth.PrincipalFrom(r.Context()); ok {
			issuer, subject = p.Issuer, p.Subject
		}
		a, err := q.AssetFor(r.Context(), id, r.PathValue("kind"), issuer, subject)
		if err != nil {
			if errors.Is(err, apperrors.ErrInvalidInput) || errors.Is(err, apperrors.ErrNotFound) {
				writeError(w, http.StatusNotFound, "not_found", "no image")
				return
			}
			writeAppError(w, err)
			return
		}
		etag := `"` + assetVersion(&a.ObjectKey).(string) + `"`
		if r.Header.Get("If-None-Match") == etag {
			w.WriteHeader(http.StatusNotModified)
			return
		}
		body, ct, size, err := store.GetObject(r.Context(), a.ObjectKey)
		if err != nil {
			if errors.Is(err, s3store.ErrNotFound) {
				writeError(w, http.StatusNotFound, "not_found", "image missing in storage")
				return
			}
			writeError(w, http.StatusBadGateway, "unavailable", "storage unavailable")
			return
		}
		defer body.Close()
		if !strings.HasPrefix(ct, "image/") || ct == "image/svg+xml" {
			ct = "application/octet-stream" // never render scriptable or unknown content as an image
		}
		w.Header().Set("Content-Type", ct)
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("ETag", etag)
		if size > 0 {
			w.Header().Set("Content-Length", strconv.FormatInt(size, 10))
		}
		if a.Public && r.URL.Query().Get("v") != "" {
			w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
		} else {
			w.Header().Set("Cache-Control", "private, max-age=300")
		}
		_, _ = io.Copy(w, body)
	}
}

func handleGuestVisible(q *discovery.Query) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			Channels []struct {
				ChannelID   uuid.UUID `json:"channel_id"`
				CommunityID uuid.UUID `json:"community_id"`
			} `json:"channels"`
		}
		r.Body = http.MaxBytesReader(w, r.Body, 64<<10)
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil || len(body.Channels) > 300 {
			writeError(w, http.StatusBadRequest, "invalid_input", "invalid body")
			return
		}
		pairs := make(map[uuid.UUID]uuid.UUID, len(body.Channels))
		for _, c := range body.Channels {
			pairs[c.ChannelID] = c.CommunityID
		}
		vis, err := q.GuestVisible(r.Context(), pairs)
		if err != nil {
			writeAppError(w, err)
			return
		}
		ids := make([]string, 0, len(vis))
		for _, id := range vis {
			ids = append(ids, id.String())
		}
		writeJSON(w, http.StatusOK, map[string]any{"channel_ids": ids})
	}
}
