package httpapi

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"

	app "github.com/devcldkai229/glitch/services/broadcast/internal/application/live"
	"github.com/devcldkai229/glitch/services/broadcast/internal/auth"
	"github.com/devcldkai229/glitch/services/broadcast/internal/domain/live"
	"github.com/devcldkai229/glitch/services/broadcast/internal/ports"
)

// RegisterLive wires the GLITCH Live routes (GL-ADR-040/041).
func RegisterLive(svc *app.Service) func(mux *http.ServeMux, authMW, internalMW func(http.Handler) http.Handler) {
	return func(mux *http.ServeMux, authMW, internalMW func(http.Handler) http.Handler) {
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
		id := func(w http.ResponseWriter, r *http.Request, name string) (uuid.UUID, bool) {
			v, err := uuid.Parse(r.PathValue(name))
			if err != nil {
				writeError(w, http.StatusBadRequest, "invalid_input", name+" must be a UUID")
				return uuid.Nil, false
			}
			return v, true
		}
		decode := func(w http.ResponseWriter, r *http.Request, v any) bool {
			if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 16<<10)).Decode(v); err != nil {
				writeError(w, http.StatusBadRequest, "invalid_input", "invalid JSON body")
				return false
			}
			return true
		}
		one := func(w http.ResponseWriter, v app.View, err error, status int) {
			if err != nil {
				writeLiveError(w, err)
				return
			}
			writeJSON(w, status, viewJSON(v))
		}
		many := func(w http.ResponseWriter, vs []app.View, err error) {
			if err != nil {
				writeLiveError(w, err)
				return
			}
			items := make([]map[string]any, len(vs))
			for i, v := range vs {
				items[i] = viewJSON(v)
			}
			writeJSON(w, http.StatusOK, map[string]any{"items": items})
		}
		done := func(w http.ResponseWriter, err error) {
			if err != nil {
				writeLiveError(w, err)
				return
			}
			w.WriteHeader(http.StatusNoContent)
		}

		h("POST /v1/broadcasts", func(w http.ResponseWriter, r *http.Request, p app.Principal) {
			var b struct {
				Origin       string     `json:"origin_type"`
				CommunityID  *uuid.UUID `json:"community_id"`
				ChannelID    *uuid.UUID `json:"channel_id"`
				Title        string     `json:"title"`
				Audience     string     `json:"audience"`
				Discoverable bool       `json:"discoverable"`
				Orientation  string     `json:"orientation"`
				GiftsEnabled *bool      `json:"gifts_enabled"`
				Topic        string     `json:"topic_key"`
			}
			if !decode(w, r, &b) {
				return
			}
			v, err := svc.Create(r.Context(), app.CreateInput{Principal: p, Origin: b.Origin, CommunityID: b.CommunityID,
				ChannelID: b.ChannelID, Title: b.Title, Audience: b.Audience, Discoverable: b.Discoverable,
				Orientation: b.Orientation, GiftsEnabled: b.GiftsEnabled, Topic: b.Topic})
			one(w, v, err, http.StatusCreated)
		})
		h("GET /v1/broadcasts/live", func(w http.ResponseWriter, r *http.Request, p app.Principal) {
			limit, _ := strconv.Atoi(r.URL.Query().Get("limit"))
			vs, err := svc.ListLive(r.Context(), p, nil, limit)
			many(w, vs, err)
		})
		h("GET /v1/communities/{id}/broadcasts/live", func(w http.ResponseWriter, r *http.Request, p app.Principal) {
			cid, ok := id(w, r, "id")
			if !ok {
				return
			}
			limit, _ := strconv.Atoi(r.URL.Query().Get("limit"))
			vs, err := svc.ListLive(r.Context(), p, &cid, limit)
			many(w, vs, err)
		})
		h("GET /v1/me/broadcasts", func(w http.ResponseWriter, r *http.Request, p app.Principal) {
			vs, err := svc.Mine(r.Context(), p)
			many(w, vs, err)
		})
		// Discovery thumbnail (GL-ADR-044): who may watch may see it.
		h("GET /v1/broadcasts/{id}/thumbnail", func(w http.ResponseWriter, r *http.Request, p app.Principal) {
			bid, ok := id(w, r, "id")
			if !ok {
				return
			}
			img, at, err := svc.Thumbnail(r.Context(), p, bid)
			if err != nil {
				writeLiveError(w, err)
				return
			}
			etag := `"` + strconv.FormatInt(at.UnixMilli(), 36) + `"`
			w.Header().Set("ETag", etag)
			w.Header().Set("Cache-Control", "private, max-age=15")
			if r.Header.Get("If-None-Match") == etag {
				w.WriteHeader(http.StatusNotModified)
				return
			}
			w.Header().Set("Content-Type", "image/jpeg")
			w.Header().Set("X-Content-Type-Options", "nosniff")
			_, _ = w.Write(img)
		})
		h("GET /v1/broadcasts/{id}", func(w http.ResponseWriter, r *http.Request, p app.Principal) {
			bid, ok := id(w, r, "id")
			if !ok {
				return
			}
			v, err := svc.Get(r.Context(), p, bid)
			one(w, v, err, http.StatusOK)
		})
		h("POST /v1/broadcasts/{id}/stage", func(w http.ResponseWriter, r *http.Request, p app.Principal) {
			bid, ok := id(w, r, "id")
			if !ok {
				return
			}
			var b struct {
				DisplayName string `json:"display_name"`
			}
			if !decode(w, r, &b) {
				return
			}
			seat, err := svc.JoinStage(r.Context(), p, bid, b.DisplayName)
			if err != nil {
				writeLiveError(w, err)
				return
			}
			w.Header().Set("Cache-Control", "no-store")
			writeJSON(w, http.StatusOK, map[string]any{"token": seat.Token, "url": seat.URL, "identity": seat.Identity})
		})
		h("POST /v1/broadcasts/{id}/start", func(w http.ResponseWriter, r *http.Request, p app.Principal) {
			bid, ok := id(w, r, "id")
			if !ok {
				return
			}
			ver, err := strconv.ParseInt(r.Header.Get("If-Match"), 10, 64)
			if err != nil || ver < 1 {
				writeError(w, http.StatusPreconditionRequired, "precondition_required", "If-Match: <version> is required")
				return
			}
			v, err := svc.Start(r.Context(), p, bid, ver)
			one(w, v, err, http.StatusOK)
		})
		h("POST /v1/broadcasts/{id}/end", func(w http.ResponseWriter, r *http.Request, p app.Principal) {
			bid, ok := id(w, r, "id")
			if !ok {
				return
			}
			v, err := svc.End(r.Context(), p, bid)
			one(w, v, err, http.StatusOK)
		})
		h("POST /v1/broadcasts/{id}/playback", func(w http.ResponseWriter, r *http.Request, p app.Principal) {
			bid, ok := id(w, r, "id")
			if !ok {
				return
			}
			pb, err := svc.Playback(r.Context(), p, bid)
			if err != nil {
				writeLiveError(w, err)
				return
			}
			w.Header().Set("Cache-Control", "no-store")
			body := map[string]any{"url": pb.URL, "grant": pb.Grant, "expires_at": pb.ExpiresAt.Format(time.RFC3339)}
			if pb.WebRTC != nil {
				body["webrtc"] = map[string]string{"url": pb.WebRTC.URL, "token": pb.WebRTC.Token}
			}
			writeJSON(w, http.StatusOK, body)
		})
		h("POST /v1/broadcasts/{id}/ticket", func(w http.ResponseWriter, r *http.Request, p app.Principal) {
			bid, ok := id(w, r, "id")
			if !ok {
				return
			}
			t, err := svc.LiveTicket(r.Context(), p, bid)
			if err != nil {
				writeLiveError(w, err)
				return
			}
			w.Header().Set("Cache-Control", "no-store")
			writeJSON(w, http.StatusOK, map[string]any{"ticket": t.Token, "expires_at": t.ExpiresAt.Format(time.RFC3339), "can_chat": t.CanChat,
				"ws_url": svc.LiveWSURL})
		})
		h("POST /v1/broadcasts/{id}/shares", func(w http.ResponseWriter, r *http.Request, p app.Principal) {
			bid, ok := id(w, r, "id")
			if !ok {
				return
			}
			var b struct {
				Channel string `json:"channel"`
			}
			if !decode(w, r, &b) {
				return
			}
			n, err := svc.Share(r.Context(), p, bid, b.Channel)
			if err != nil {
				writeLiveError(w, err)
				return
			}
			writeJSON(w, http.StatusOK, map[string]any{"share_count": n})
		})
		h("POST /v1/broadcasts/{id}/cohosts", func(w http.ResponseWriter, r *http.Request, p app.Principal) {
			bid, ok := id(w, r, "id")
			if !ok {
				return
			}
			var b struct {
				UserID uuid.UUID `json:"user_id"`
			}
			if !decode(w, r, &b) {
				return
			}
			done(w, svc.InviteCohost(r.Context(), p, bid, b.UserID))
		})
		h("POST /v1/broadcasts/{id}/cohost-invitation", func(w http.ResponseWriter, r *http.Request, p app.Principal) {
			bid, ok := id(w, r, "id")
			if !ok {
				return
			}
			var b struct {
				Accept bool `json:"accept"`
			}
			if !decode(w, r, &b) {
				return
			}
			done(w, svc.RespondCohost(r.Context(), p, bid, b.Accept))
		})
		h("POST /v1/broadcasts/{id}/moderation", func(w http.ResponseWriter, r *http.Request, p app.Principal) {
			bid, ok := id(w, r, "id")
			if !ok {
				return
			}
			var b struct {
				Action          string    `json:"action"`
				UserID          uuid.UUID `json:"user_id"`
				Seconds         int       `json:"seconds"`
				DurationSeconds int       `json:"duration_seconds"`
			}
			if !decode(w, r, &b) {
				return
			}
			done(w, svc.Moderate(r.Context(), app.ModerateInput{Principal: p, ID: bid, Action: b.Action, Target: b.UserID,
				Seconds: b.Seconds, Duration: time.Duration(b.DurationSeconds) * time.Second}))
		})

		h("GET /v1/broadcasts/{id}/moderation", func(w http.ResponseWriter, r *http.Request, p app.Principal) {
			bid, ok := id(w, r, "id")
			if !ok {
				return
			}
			st, err := svc.Moderation(r.Context(), p, bid)
			if err != nil {
				writeLiveError(w, err)
				return
			}
			mods := make([]string, len(st.Moderators))
			for i, m := range st.Moderators {
				mods[i] = m.String()
			}
			restricted := make([]map[string]any, len(st.Restrictions))
			for i, x := range st.Restrictions {
				item := map[string]any{"user_id": x.UserID, "kind": x.Kind, "action": x.Action, "by": x.By, "at": x.At.UTC().Format(time.RFC3339)}
				if x.Until != nil {
					item["until"] = x.Until.UTC().Format(time.RFC3339)
				}
				restricted[i] = item
			}
			writeJSON(w, http.StatusOK, map[string]any{"slow_mode_seconds": st.SlowModeSeconds, "gifts_enabled": st.GiftsEnabled,
				"gifts_allowed": st.GiftsAllowed, "moderators": mods, "restricted": restricted})
		})
		h("POST /v1/broadcasts/{id}/moderators", func(w http.ResponseWriter, r *http.Request, p app.Principal) {
			bid, ok := id(w, r, "id")
			if !ok {
				return
			}
			var b struct {
				UserID uuid.UUID `json:"user_id"`
				Active bool      `json:"active"`
			}
			if !decode(w, r, &b) {
				return
			}
			done(w, svc.SetModerator(r.Context(), p, bid, b.UserID, b.Active))
		})

		// MediaMTX authHTTPAddress (never routed from the edge; MediaMTX cannot
		// send our key, so the answer itself is the guard: deny unless proven).
		mux.HandleFunc("POST /internal/v1/origin/auth", func(w http.ResponseWriter, r *http.Request) {
			var b struct {
				User     string `json:"user"`
				Password string `json:"password"`
				Token    string `json:"token"`
				Action   string `json:"action"`
				Path     string `json:"path"`
				Protocol string `json:"protocol"`
				Query    string `json:"query"`
				IP       string `json:"ip"`
			}
			if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 8<<10)).Decode(&b); err != nil {
				w.WriteHeader(http.StatusUnauthorized)
				return
			}
			pass := b.Password
			if pass == "" {
				pass = b.Token
			}
			if svc.AuthorizeOrigin(r.Context(), app.OriginRequest{User: b.User, Password: pass, Action: b.Action, Path: b.Path,
				Protocol: b.Protocol, Query: b.Query, IP: b.IP}) {
				w.WriteHeader(http.StatusOK)
				return
			}
			w.WriteHeader(http.StatusUnauthorized)
		})
		// HLS edge auth_request (nginx, deploy/hls-edge): the edge forwards the
		// viewer's URI; a valid playback grant for that stream answers 204. Like
		// the origin callback it is never routed from the edge (Traefik blocks
		// /broadcast/internal) and the answer itself is the guard.
		mux.HandleFunc("GET /internal/v1/edge/auth", func(w http.ResponseWriter, r *http.Request) {
			u, err := url.ParseRequestURI(r.Header.Get("X-Original-URI"))
			if err != nil {
				w.WriteHeader(http.StatusUnauthorized)
				return
			}
			// /live/<key>/<file> -> the stream path live/<key>
			parts := strings.SplitN(strings.TrimPrefix(u.Path, "/"), "/", 3)
			if len(parts) < 2 || parts[0] != "live" {
				w.WriteHeader(http.StatusUnauthorized)
				return
			}
			if svc.AuthorizeOrigin(r.Context(), app.OriginRequest{Action: "read", Path: parts[0] + "/" + parts[1], Protocol: "hls", Query: u.RawQuery}) {
				w.WriteHeader(http.StatusNoContent)
				return
			}
			w.WriteHeader(http.StatusUnauthorized)
		})
		// The multivariant master for the edge (/live/<key>/master.m3u8): the
		// viewer is authorized like any read, the body carries no grant.
		mux.HandleFunc("GET /internal/v1/edge/master", func(w http.ResponseWriter, r *http.Request) {
			u, err := url.ParseRequestURI(r.Header.Get("X-Original-URI"))
			if err != nil {
				w.WriteHeader(http.StatusUnauthorized)
				return
			}
			parts := strings.SplitN(strings.TrimPrefix(u.Path, "/"), "/", 3)
			if len(parts) != 3 || parts[0] != "live" || parts[2] != "master.m3u8" ||
				!svc.AuthorizeOrigin(r.Context(), app.OriginRequest{Action: "read", Path: "live/" + parts[1], Protocol: "hls", Query: u.RawQuery}) {
				w.WriteHeader(http.StatusUnauthorized)
				return
			}
			body, ok := svc.MasterPlaylist(r.Context(), parts[1])
			if !ok {
				w.WriteHeader(http.StatusNotFound)
				return
			}
			w.Header().Set("Content-Type", "application/vnd.apple.mpegurl")
			w.Header().Set("Cache-Control", "max-age=2")
			_, _ = w.Write([]byte(body))
		})
		// Commerce asks before a gift (internal key).
		mux.Handle("GET /internal/v1/broadcasts/{id}/gift-policy", internalMW(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			bid, ok := id(w, r, "id")
			if !ok {
				return
			}
			sender, err := uuid.Parse(r.URL.Query().Get("sender_id"))
			if err != nil {
				writeError(w, http.StatusBadRequest, "invalid_input", "sender_id must be a UUID")
				return
			}
			gp, err := svc.GiftPolicyFor(r.Context(), bid, sender)
			if err != nil {
				writeLiveError(w, err)
				return
			}
			writeJSON(w, http.StatusOK, map[string]any{"live": gp.Live, "gifts_enabled": gp.GiftsEnabled, "may_watch": gp.MayWatch, "generation": gp.Generation,
				"host_user_id": gp.HostID})
		})))
	}
}

func rfc(t *time.Time) any {
	if t == nil {
		return nil
	}
	return t.UTC().Format(time.RFC3339Nano)
}

func viewJSON(v app.View) map[string]any {
	b := v.Broadcast
	out := map[string]any{
		"id": b.ID, "host_user_id": b.HostID, "origin_type": b.Origin, "community_id": b.CommunityID, "channel_id": b.ChannelID,
		"title": b.Title, "orientation": b.Orientation, "audience": b.Audience, "discoverable": b.Discoverable,
		"gifts_enabled": b.GiftsOn(), "chat_mode": b.ChatMode, "slow_mode_seconds": b.SlowModeSeconds, "state": b.State,
		"generation": b.Generation, "started_at": rfc(b.StartedAt), "live_at": rfc(b.LiveAt), "ended_at": rfc(b.EndedAt),
		"end_reason": b.EndReason, "peak_viewers": b.PeakViewers, "share_count": b.ShareCount, "created_at": rfc(&b.CreatedAt), "version": b.Version,
		"role": v.Role, "viewers": v.Viewers, "topic_key": b.TopicKey, "thumbnail_at": rfc(v.ThumbAt), "cohosts": v.Cohosts,
	}
	if v.Role == "HOST" {
		roles := make([]map[string]any, 0, len(v.Roles))
		for _, r := range v.Roles {
			roles = append(roles, map[string]any{"user_id": r.UserID, "role": r.Role, "state": r.State})
		}
		out["roles"] = roles
		out["failure_code"] = b.FailureCode
	}
	return out
}

func writeLiveError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, app.ErrInvalid):
		msg := "invalid request"
		for _, e := range []error{live.ErrOrigin, live.ErrAudience, live.ErrTitle} {
			if errors.Is(err, e) {
				msg = e.Error()
			}
		}
		writeError(w, http.StatusBadRequest, "invalid_input", msg)
	case errors.Is(err, app.ErrNotFound), errors.Is(err, ports.ErrNotFound):
		writeError(w, http.StatusNotFound, "not_found", "not found")
	case errors.Is(err, app.ErrForbidden):
		writeError(w, http.StatusForbidden, "forbidden", "you cannot do this here")
	case errors.Is(err, app.ErrHostBusy):
		writeError(w, http.StatusConflict, "host_busy", "you already have a broadcast running")
	case errors.Is(err, app.ErrCapacity):
		w.Header().Set("Retry-After", "60")
		writeError(w, http.StatusServiceUnavailable, "capacity", "too many live broadcasts right now; try again in a minute")
	case errors.Is(err, app.ErrNotReady):
		writeError(w, http.StatusConflict, "stage_empty", "join the stage before going live")
	case errors.Is(err, app.ErrConflict):
		writeError(w, http.StatusConflict, "conflict", "the broadcast changed; reload and retry")
	case errors.Is(err, app.ErrInactive):
		writeError(w, http.StatusForbidden, "inactive", "account not active")
	case errors.Is(err, app.ErrUnavailable):
		writeError(w, http.StatusServiceUnavailable, "unavailable", "a dependency is unavailable; retry")
	default:
		writeError(w, http.StatusInternalServerError, "internal", "internal error")
	}
}
