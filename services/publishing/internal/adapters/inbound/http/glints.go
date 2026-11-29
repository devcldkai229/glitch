package httpapi

import (
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"

	app "github.com/devcldkai229/glitch/services/publishing/internal/application/glints"
	"github.com/devcldkai229/glitch/services/publishing/internal/auth"
	"github.com/devcldkai229/glitch/services/publishing/internal/domain/glint"
	"github.com/devcldkai229/glitch/services/publishing/internal/ports"
	"github.com/google/uuid"
)

// RegisterGlints mounts the Glint routes (all behind a verified access token).
func RegisterGlints(svc *app.Service) func(mux *http.ServeMux, authMW, internalMW func(http.Handler) http.Handler) {
	return func(mux *http.ServeMux, authMW, _ func(http.Handler) http.Handler) {
		h := func(pattern string, fn func(http.ResponseWriter, *http.Request, app.Principal)) {
			mux.Handle(pattern, authMW(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				p, ok := auth.PrincipalFrom(r.Context())
				if !ok {
					writeError(w, http.StatusUnauthorized, "unauthorized", "missing principal")
					return
				}
				fn(w, r, app.Principal{Issuer: p.Issuer, Subject: p.Subject})
			})))
		}
		registerCollections(h, svc)
		h("GET /v1/meta", func(w http.ResponseWriter, _ *http.Request, _ app.Principal) {
			writeJSON(w, http.StatusOK, map[string]any{"reaction_keys": glint.ReactionKeys(), "max_caption": glint.MaxCaption,
				"max_gallery": glint.MaxGallery, "max_video_seconds": glint.MaxVideoSeconds, "max_topics": glint.MaxTopics})
		})
		h("POST /v1/uploads", func(w http.ResponseWriter, r *http.Request, p app.Principal) {
			var body struct {
				ContentType string `json:"content_type"`
				Size        int64  `json:"size"`
			}
			if !decode(w, r, &body) {
				return
			}
			out, err := svc.StartUpload(r.Context(), p, body.ContentType, body.Size)
			if err != nil {
				writeAppError(w, err)
				return
			}
			writeJSON(w, http.StatusCreated, map[string]any{"asset_id": out.AssetID, "upload_url": out.UploadURL,
				"headers": map[string]string{"Content-Type": out.ContentType}})
		})
		h("POST /v1/uploads/{id}/complete", func(w http.ResponseWriter, r *http.Request, p app.Principal) {
			id, ok := pathID(w, r, "id")
			if !ok {
				return
			}
			a, err := svc.CompleteUpload(r.Context(), p, id)
			if err != nil {
				writeAppError(w, err)
				return
			}
			writeJSON(w, http.StatusOK, assetJSON(a))
		})
		h("GET /v1/uploads/{id}", func(w http.ResponseWriter, r *http.Request, p app.Principal) {
			id, ok := pathID(w, r, "id")
			if !ok {
				return
			}
			a, err := svc.GetUpload(r.Context(), p, id)
			if err != nil {
				writeAppError(w, err)
				return
			}
			writeJSON(w, http.StatusOK, assetJSON(a))
		})
		h("POST /v1/glints", func(w http.ResponseWriter, r *http.Request, p app.Principal) {
			var body struct {
				Origin        string     `json:"origin_type"`
				CommunityID   *uuid.UUID `json:"community_id"`
				ChannelID     *uuid.UUID `json:"channel_id"`
				Format        string     `json:"format"`
				Title         string     `json:"title"`
				Caption       string     `json:"caption"`
				Audience      string     `json:"audience"`
				Discoverable  bool       `json:"discoverable"`
				AllowComments *bool      `json:"allow_comments"`
				ExpiresAt     *time.Time `json:"expires_at"`
				Topics        []string   `json:"topics"`
				Media         []struct {
					AssetID uuid.UUID `json:"asset_id"`
					AltText *string   `json:"alt_text"`
				} `json:"media"`
				Poll       []string   `json:"poll_options"`
				Publish    bool       `json:"publish"`
				ParentID   *uuid.UUID `json:"parent_glint_id"`
				RelayKind  string     `json:"relay_kind"`
				AllowRelay bool       `json:"allow_relay"`
				AllowRemix bool       `json:"allow_remix"`
				CTA        *struct {
					Type     string     `json:"type"`
					TargetID *uuid.UUID `json:"target_id"`
				} `json:"cta"`
			}
			if !decode(w, r, &body) {
				return
			}
			in := app.CreateInput{Principal: p, Origin: body.Origin, CommunityID: body.CommunityID, ChannelID: body.ChannelID,
				Format: body.Format, Title: body.Title, Caption: body.Caption, Audience: body.Audience, Discoverable: body.Discoverable,
				AllowComments: body.AllowComments, ExpiresAt: body.ExpiresAt, Topics: body.Topics, Poll: body.Poll,
				ParentID: body.ParentID, RelayKind: body.RelayKind, AllowRelay: body.AllowRelay, AllowRemix: body.AllowRemix}
			if body.CTA != nil {
				in.CTAType, in.CTATarget = body.CTA.Type, body.CTA.TargetID
			}
			for _, m := range body.Media {
				in.Media = append(in.Media, ports.NewMedia{AssetID: m.AssetID, AltText: m.AltText})
			}
			v, err := svc.Create(r.Context(), in)
			if err == nil && body.Publish {
				v, err = svc.Publish(r.Context(), p, v.Glint.ID, v.Glint.Version)
			}
			if err != nil {
				writeAppError(w, err)
				return
			}
			writeJSON(w, http.StatusCreated, viewJSON(v))
		})
		h("GET /v1/glints/{id}", func(w http.ResponseWriter, r *http.Request, p app.Principal) {
			id, ok := pathID(w, r, "id")
			if !ok {
				return
			}
			v, err := svc.Get(r.Context(), p, id)
			if err != nil {
				writeAppError(w, err)
				return
			}
			writeJSON(w, http.StatusOK, viewJSON(v))
		})
		h("PATCH /v1/glints/{id}", func(w http.ResponseWriter, r *http.Request, p app.Principal) {
			id, ok := pathID(w, r, "id")
			if !ok {
				return
			}
			ver, ok := ifMatch(w, r)
			if !ok {
				return
			}
			var body struct {
				Title         *string  `json:"title"`
				Caption       *string  `json:"caption"`
				Topics        []string `json:"topics"`
				Discoverable  *bool    `json:"discoverable"`
				AllowComments *bool    `json:"allow_comments"`
				AllowRelay    *bool    `json:"allow_relay"`
				AllowRemix    *bool    `json:"allow_remix"`
			}
			if !decode(w, r, &body) {
				return
			}
			v, err := svc.Patch(r.Context(), app.PatchInput{Principal: p, ID: id, Version: ver, Patch: ports.GlintPatch{
				Title: body.Title, Caption: body.Caption, Topics: body.Topics, Discoverable: body.Discoverable, AllowComments: body.AllowComments,
				AllowRelay: body.AllowRelay, AllowRemix: body.AllowRemix}})
			if err != nil {
				writeAppError(w, err)
				return
			}
			writeJSON(w, http.StatusOK, viewJSON(v))
		})
		h("POST /v1/glints/{id}/publish", func(w http.ResponseWriter, r *http.Request, p app.Principal) {
			id, ok := pathID(w, r, "id")
			if !ok {
				return
			}
			ver, ok := ifMatch(w, r)
			if !ok {
				return
			}
			v, err := svc.Publish(r.Context(), p, id, ver)
			if err != nil {
				writeAppError(w, err)
				return
			}
			writeJSON(w, http.StatusOK, viewJSON(v))
		})
		h("DELETE /v1/glints/{id}", func(w http.ResponseWriter, r *http.Request, p app.Principal) {
			id, ok := pathID(w, r, "id")
			if !ok {
				return
			}
			if err := svc.Delete(r.Context(), p, id); err != nil {
				writeAppError(w, err)
				return
			}
			w.WriteHeader(http.StatusNoContent)
		})

		// Lists.
		list := func(pattern string, fn func(r *http.Request, in app.ListInput) (app.Page, error)) {
			h(pattern, func(w http.ResponseWriter, r *http.Request, p app.Principal) {
				in, ok := listInput(w, r, p)
				if !ok {
					return
				}
				pg, err := fn(r, in)
				if err != nil {
					writeAppError(w, err)
					return
				}
				writeJSON(w, http.StatusOK, pageJSON(pg))
			})
		}
		list("GET /v1/flow", func(r *http.Request, in app.ListInput) (app.Page, error) {
			switch r.URL.Query().Get("mode") {
			case "", "latest":
				return svc.Flow(r.Context(), in)
			case "trending":
				return svc.Trending(r.Context(), in)
			case "following":
				return svc.Following(r.Context(), in)
			}
			return app.Page{}, app.ErrInvalid
		})
		list("GET /v1/me/glints", func(r *http.Request, in app.ListInput) (app.Page, error) {
			var states []string
			if s := r.URL.Query().Get("state"); s != "" {
				states = strings.Split(strings.ToUpper(s), ",")
			}
			return svc.Studio(r.Context(), in, states)
		})
		list("GET /v1/glints/{id}/relays", func(r *http.Request, in app.ListInput) (app.Page, error) {
			id, err := uuid.Parse(r.PathValue("id"))
			if err != nil {
				return app.Page{}, app.ErrInvalid
			}
			return svc.Relays(r.Context(), in, id)
		})
		list("GET /v1/me/bookmarks", func(r *http.Request, in app.ListInput) (app.Page, error) { return svc.Bookmarks(r.Context(), in) })
		list("GET /v1/users/{id}/glints", func(r *http.Request, in app.ListInput) (app.Page, error) {
			id, err := uuid.Parse(r.PathValue("id"))
			if err != nil {
				return app.Page{}, app.ErrInvalid
			}
			return svc.ListUser(r.Context(), in, id)
		})
		list("GET /v1/communities/{id}/glints", func(r *http.Request, in app.ListInput) (app.Page, error) {
			id, err := uuid.Parse(r.PathValue("id"))
			if err != nil {
				return app.Page{}, app.ErrInvalid
			}
			return svc.ListCommunity(r.Context(), in, id)
		})
		list("GET /v1/channels/{id}/glints", func(r *http.Request, in app.ListInput) (app.Page, error) {
			id, err := uuid.Parse(r.PathValue("id"))
			if err != nil {
				return app.Page{}, app.ErrInvalid
			}
			return svc.ListChannel(r.Context(), in, id)
		})
		list("GET /v1/communities/{id}/categories/{cat}/glints", func(r *http.Request, in app.ListInput) (app.Page, error) {
			id, err1 := uuid.Parse(r.PathValue("id"))
			cat, err2 := uuid.Parse(r.PathValue("cat"))
			if err1 != nil || err2 != nil {
				return app.Page{}, app.ErrInvalid
			}
			return svc.ListCategory(r.Context(), in, id, cat)
		})

		// Interactions.
		react := func(on bool) func(http.ResponseWriter, *http.Request, app.Principal) {
			return func(w http.ResponseWriter, r *http.Request, p app.Principal) {
				id, ok := pathID(w, r, "id")
				if !ok {
					return
				}
				n, err := svc.React(r.Context(), p, id, r.PathValue("key"), on)
				if err != nil {
					writeAppError(w, err)
					return
				}
				writeJSON(w, http.StatusOK, map[string]any{"reaction_count": n})
			}
		}
		h("PUT /v1/glints/{id}/reactions/{key}", react(true))
		h("DELETE /v1/glints/{id}/reactions/{key}", react(false))
		mark := func(on bool) func(http.ResponseWriter, *http.Request, app.Principal) {
			return func(w http.ResponseWriter, r *http.Request, p app.Principal) {
				id, ok := pathID(w, r, "id")
				if !ok {
					return
				}
				if err := svc.Bookmark(r.Context(), p, id, on); err != nil {
					writeAppError(w, err)
					return
				}
				w.WriteHeader(http.StatusNoContent)
			}
		}
		h("PUT /v1/glints/{id}/bookmark", mark(true))
		h("DELETE /v1/glints/{id}/bookmark", mark(false))
		h("POST /v1/glints/{id}/vote", func(w http.ResponseWriter, r *http.Request, p app.Principal) {
			id, ok := pathID(w, r, "id")
			if !ok {
				return
			}
			var body struct {
				Position int `json:"position"`
			}
			if !decode(w, r, &body) {
				return
			}
			v, err := svc.Vote(r.Context(), p, id, body.Position)
			if err != nil {
				writeAppError(w, err)
				return
			}
			writeJSON(w, http.StatusOK, viewJSON(v))
		})
		h("POST /v1/glints/{id}/not-interested", func(w http.ResponseWriter, r *http.Request, p app.Principal) {
			id, ok := pathID(w, r, "id")
			if !ok {
				return
			}
			var body struct {
				Author bool `json:"author"`
			}
			if !decode(w, r, &body) {
				return
			}
			if err := svc.Hide(r.Context(), p, id, body.Author); err != nil {
				writeAppError(w, err)
				return
			}
			w.WriteHeader(http.StatusNoContent)
		})

		// Comments.
		h("GET /v1/glints/{id}/comments", func(w http.ResponseWriter, r *http.Request, p app.Principal) {
			id, ok := pathID(w, r, "id")
			if !ok {
				return
			}
			in, ok := listInput(w, r, p)
			if !ok {
				return
			}
			var parent *uuid.UUID
			if s := r.URL.Query().Get("parent"); s != "" {
				pid, err := uuid.Parse(s)
				if err != nil {
					writeError(w, http.StatusBadRequest, "invalid_input", "parent must be a UUID")
					return
				}
				parent = &pid
			}
			pg, err := svc.Comments(r.Context(), in, id, parent)
			if err != nil {
				writeAppError(w, err)
				return
			}
			items := make([]map[string]any, len(pg.Items))
			for i, c := range pg.Items {
				items[i] = commentJSON(c)
			}
			body := map[string]any{"items": items}
			if pg.NextCursor != "" {
				body["next_cursor"] = pg.NextCursor
			}
			writeJSON(w, http.StatusOK, body)
		})
		h("POST /v1/glints/{id}/comments", func(w http.ResponseWriter, r *http.Request, p app.Principal) {
			id, ok := pathID(w, r, "id")
			if !ok {
				return
			}
			var body struct {
				Body     string     `json:"body"`
				ParentID *uuid.UUID `json:"parent_id"`
			}
			if !decode(w, r, &body) {
				return
			}
			c, err := svc.Comment(r.Context(), p, id, body.ParentID, body.Body)
			if err != nil {
				writeAppError(w, err)
				return
			}
			writeJSON(w, http.StatusCreated, commentJSON(c))
		})
		h("DELETE /v1/comments/{id}", func(w http.ResponseWriter, r *http.Request, p app.Principal) {
			id, ok := pathID(w, r, "id")
			if !ok {
				return
			}
			if err := svc.DeleteComment(r.Context(), p, id); err != nil {
				writeAppError(w, err)
				return
			}
			w.WriteHeader(http.StatusNoContent)
		})

		// Placements.
		place := func(surface, param string, put bool) func(http.ResponseWriter, *http.Request, app.Principal) {
			return func(w http.ResponseWriter, r *http.Request, p app.Principal) {
				sid, ok := pathID(w, r, param)
				if !ok {
					return
				}
				gid, ok := pathID(w, r, "glintId")
				if !ok {
					return
				}
				if !put {
					if err := svc.Unplace(r.Context(), p, surface, sid, gid); err != nil {
						writeAppError(w, err)
						return
					}
					w.WriteHeader(http.StatusNoContent)
					return
				}
				var body struct {
					Rank int `json:"rank"`
				}
				if r.ContentLength > 0 && !decode(w, r, &body) {
					return
				}
				pl, err := svc.Place(r.Context(), p, surface, sid, gid, body.Rank)
				if err != nil {
					writeAppError(w, err)
					return
				}
				writeJSON(w, http.StatusOK, placementJSON(&pl))
			}
		}
		h("PUT /v1/communities/{id}/featured/{glintId}", place(app.SurfaceCommunity, "id", true))
		h("DELETE /v1/communities/{id}/featured/{glintId}", place(app.SurfaceCommunity, "id", false))
		h("PUT /v1/channels/{id}/pinned/{glintId}", place(app.SurfaceChannel, "id", true))
		h("DELETE /v1/channels/{id}/pinned/{glintId}", place(app.SurfaceChannel, "id", false))
		h("PUT /v1/users/{id}/pinned/{glintId}", place(app.SurfaceProfile, "id", true))
		h("DELETE /v1/users/{id}/pinned/{glintId}", place(app.SurfaceProfile, "id", false))
	}
}

// ---------------------------------------------------------------------------

func decode(w http.ResponseWriter, r *http.Request, v any) bool {
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, 64<<10))
	dec.DisallowUnknownFields()
	if err := dec.Decode(v); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_input", "invalid JSON body")
		return false
	}
	return true
}

func pathID(w http.ResponseWriter, r *http.Request, name string) (uuid.UUID, bool) {
	id, err := uuid.Parse(r.PathValue(name))
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid_input", name+" must be a UUID")
		return uuid.Nil, false
	}
	return id, true
}

func ifMatch(w http.ResponseWriter, r *http.Request) (int64, bool) {
	raw := strings.Trim(strings.TrimPrefix(r.Header.Get("If-Match"), "W/"), `"`)
	v, err := strconv.ParseInt(raw, 10, 64)
	if err != nil || v < 1 {
		writeError(w, http.StatusPreconditionRequired, "if_match_required", "If-Match with the Glint version is required")
		return 0, false
	}
	return v, true
}

func listInput(w http.ResponseWriter, r *http.Request, p app.Principal) (app.ListInput, bool) {
	in := app.ListInput{Principal: p, Cursor: r.URL.Query().Get("cursor")}
	if raw := r.URL.Query().Get("limit"); raw != "" {
		n, err := strconv.Atoi(raw)
		if err != nil {
			writeError(w, http.StatusBadRequest, "invalid_input", "limit must be an integer")
			return in, false
		}
		in.Limit = n
	}
	return in, true
}

// writeAppError maps application errors; nothing from SQL or S3 is echoed.
func writeAppError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, app.ErrInvalid):
		msg := "invalid request"
		for _, e := range []error{glint.ErrOrigin, glint.ErrAudience, glint.ErrFormat, glint.ErrMedia, glint.ErrCaption,
			glint.ErrTopics, glint.ErrPoll, glint.ErrExpiry, glint.ErrState} {
			if errors.Is(err, e) {
				msg = strings.TrimPrefix(e.Error(), "glint: ")
			}
		}
		writeError(w, http.StatusBadRequest, "invalid_input", msg)
	case errors.Is(err, app.ErrNotFound):
		writeError(w, http.StatusNotFound, "not_found", "not found")
	case errors.Is(err, app.ErrForbidden):
		writeError(w, http.StatusForbidden, "forbidden", "you cannot do this here")
	case errors.Is(err, app.ErrConflict):
		writeError(w, http.StatusConflict, "version_conflict", "the Glint changed; reload and retry")
	case errors.Is(err, app.ErrLimit):
		writeError(w, http.StatusConflict, "limit_reached", "a limit was reached (10 pins, 50 collection items or 20 contributors)")
	case errors.Is(err, app.ErrNotReady):
		writeError(w, http.StatusConflict, "media_failed", "a media file failed processing; replace it")
	case errors.Is(err, app.ErrUnavailable):
		writeError(w, http.StatusServiceUnavailable, "unavailable", "a dependency is unavailable; retry")
	default:
		writeError(w, http.StatusInternalServerError, "internal", "internal error")
	}
}

func rfc(t *time.Time) any {
	if t == nil {
		return nil
	}
	return t.UTC().Format(time.RFC3339Nano)
}

func assetJSON(a ports.Asset) map[string]any {
	return map[string]any{"asset_id": a.ID, "kind": a.Kind, "state": a.State, "content_type": a.ContentType,
		"size": a.SizeBytes, "width": a.Width, "height": a.Height, "duration_ms": a.DurationMS, "failure_code": a.FailureCode}
}

func placementJSON(p *ports.Placement) any {
	if p == nil {
		return nil
	}
	return map[string]any{"id": p.ID, "glint_id": p.GlintID, "surface_type": p.SurfaceType, "surface_id": p.SurfaceID,
		"placed_by": p.PlacedBy, "rank": p.Rank, "placed_at": rfc(&p.PlacedAt)}
}

func viewJSON(v app.View) map[string]any {
	g := v.Glint
	media := make([]map[string]any, 0, len(v.Media))
	for _, m := range v.Media {
		media = append(media, map[string]any{"position": m.Position, "asset_id": m.AssetID, "kind": m.Kind, "state": m.State,
			"alt_text": m.AltText, "width": m.Width, "height": m.Height, "duration_ms": m.DurationMS,
			"urls": m.URLs, "poster_url": m.PosterURL})
	}
	poll := make([]map[string]any, 0, len(g.Poll))
	for _, o := range g.Poll {
		poll = append(poll, map[string]any{"position": o.Position, "label": o.Label, "votes": o.Votes})
	}
	return map[string]any{
		"id": g.ID, "author_user_id": g.AuthorID, "origin_type": g.Origin, "community_id": g.CommunityID, "channel_id": g.ChannelID,
		"format": g.Format, "title": g.Title, "caption": g.Caption, "audience": g.Audience, "discoverable": g.Discoverable,
		"allow_comments": g.AllowComments, "state": g.State, "published_at": rfc(g.PublishedAt), "expires_at": rfc(g.ExpiresAt),
		"reaction_count": g.ReactionCount, "comment_count": g.CommentCount, "created_at": rfc(&g.CreatedAt), "updated_at": rfc(&g.UpdatedAt),
		"version": g.Version, "topics": g.Topics, "media": media, "poll": poll,
		"my_reactions": v.MyReacts, "bookmarked": v.Bookmarked, "my_vote": v.MyVote, "placement": placementJSON(v.Placement),
		"can_manage":      v.CanManage,
		"parent_glint_id": g.ParentID, "root_glint_id": g.RootID, "relay_kind": g.RelayKind, "relay_depth": g.RelayDepth,
		"allow_relay": g.AllowRelay, "allow_remix": g.AllowRemix, "cta": ctaJSON(g),
		"parent": parentJSON(v), "parent_unavailable": v.ParentUnavailable,
	}
}

func ctaJSON(g glint.Glint) any {
	if g.CTAType == nil || g.CTATarget == nil {
		return nil
	}
	return map[string]any{"type": *g.CTAType, "target_id": *g.CTATarget}
}

// parentJSON embeds the relayed Glint only when the viewer may see it.
func parentJSON(v app.View) any {
	if v.Parent == nil {
		return nil
	}
	return viewJSON(*v.Parent)
}

func pageJSON(p app.Page) map[string]any {
	items := make([]map[string]any, len(p.Items))
	for i, v := range p.Items {
		items[i] = viewJSON(v)
	}
	pinned := make([]map[string]any, len(p.Pinned))
	for i, v := range p.Pinned {
		pinned[i] = viewJSON(v)
	}
	out := map[string]any{"items": items, "pinned": pinned}
	if p.NextCursor != "" {
		out["next_cursor"] = p.NextCursor
	}
	return out
}

func commentJSON(c app.CommentView) map[string]any {
	return map[string]any{"id": c.ID, "glint_id": c.GlintID, "author_user_id": c.AuthorID, "parent_id": c.ParentID,
		"body": c.Body, "state": c.State, "reply_count": c.ReplyCount, "created_at": rfc(&c.CreatedAt), "mine": c.Mine}
}
