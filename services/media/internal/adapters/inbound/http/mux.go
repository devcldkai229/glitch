package httpapi

import (
	"encoding/json"
	"errors"
	"io"
	"log"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/devcldkai229/glitch/services/media/internal/application/voice"
	"github.com/devcldkai229/glitch/services/media/internal/auth"
	domain "github.com/devcldkai229/glitch/services/media/internal/domain/voice"
	"github.com/devcldkai229/glitch/services/media/internal/ports"
	"github.com/google/uuid"
	lkproto "github.com/livekit/protocol/livekit"
)

// Webhooks verifies LiveKit webhook signatures.
type Webhooks interface {
	ReceiveWebhook(r *http.Request) (*lkproto.WebhookEvent, error)
}

// Deps wires Media Control HTTP.
type Deps struct {
	Verifier auth.Verifier
	Voice    *voice.Service
	Webhooks Webhooks
	// InternalKey gates /internal/v1 (service-to-service, never routed from the edge).
	InternalKey string
	// Quality rate-limits client WebRTC quality reports (nil: one per 10 s per user).
	Quality *QualityLimiter
}

// NewMux returns the Media Control HTTP handler.
//
//	public (access token):  /v1/voice/...
//	ForwardAuth (Traefik):  GET /internal/rtc/admit   — never routed from the edge
//	LiveKit webhook:        POST /internal/livekit/webhook (signed by LiveKit)
//	internal (shared key):  GET /internal/v1/voice/users/{id} (Cosmetics, GL-ADR-036)
func NewMux(d Deps) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /health/live", func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write([]byte("ok")) })
	authMW := RequireAccessToken(d.Verifier)
	mux.Handle("POST /v1/voice/channels/{id}/join", authMW(http.HandlerFunc(join(d))))
	mux.Handle("POST /v1/voice/leave", authMW(http.HandlerFunc(leave(d))))
	mux.Handle("GET /v1/voice/me", authMW(http.HandlerFunc(me(d))))
	mux.Handle("POST /v1/voice/state", authMW(http.HandlerFunc(selfState(d))))
	mux.Handle("POST /v1/voice/rosters", authMW(http.HandlerFunc(rosters(d))))
	mux.Handle("POST /v1/voice/occupancy", authMW(http.HandlerFunc(occupancy(d))))
	mux.Handle("GET /v1/voice/live", authMW(http.HandlerFunc(liveRooms(d))))
	mux.Handle("POST /v1/voice/publish", authMW(http.HandlerFunc(publish(d, true))))
	mux.Handle("POST /v1/voice/unpublish", authMW(http.HandlerFunc(publish(d, false))))
	mux.Handle("POST /v1/voice/channels/{id}/members/{uid}/{action}", authMW(http.HandlerFunc(moderate(d))))
	lim := d.Quality
	if lim == nil {
		lim = &QualityLimiter{}
	}
	// Client WebRTC getStats summaries (GL-ADR-061): voice and live viewers.
	mux.Handle("POST /v1/voice/quality", authMW(http.HandlerFunc(quality(lim))))
	mux.HandleFunc("GET /internal/rtc/admit", admit(d))
	mux.HandleFunc("POST /internal/livekit/webhook", webhook(d))
	mux.Handle("GET /internal/v1/voice/users/{id}", RequireInternalKey(d.InternalKey)(http.HandlerFunc(voiceOfUser(d))))
	// Live stage (GL-ADR-040): Broadcast Control seats the host / cohosts and closes the stage.
	mux.Handle("POST /internal/v1/stage/{id}/join", RequireInternalKey(d.InternalKey)(http.HandlerFunc(stageJoin(d))))
	mux.Handle("GET /internal/v1/stage/{id}", RequireInternalKey(d.InternalKey)(http.HandlerFunc(stageRoom(d))))
	// AI capture (GL-ADR-062): roster for consent, hidden subscribe-only token.
	mux.Handle("GET /internal/v1/voice/channels/{id}/roster", RequireInternalKey(d.InternalKey)(http.HandlerFunc(roster(d))))
	mux.Handle("POST /internal/v1/voice/channels/{id}/ai-capture", RequireInternalKey(d.InternalKey)(http.HandlerFunc(aiCapture(d))))
	mux.Handle("POST /internal/v1/stage/{id}/watch", RequireInternalKey(d.InternalKey)(http.HandlerFunc(stageWatch(d))))
	mux.Handle("POST /internal/v1/stage/{id}/kick", RequireInternalKey(d.InternalKey)(http.HandlerFunc(stageKick(d))))
	mux.Handle("POST /internal/v1/stage/{id}/close", RequireInternalKey(d.InternalKey)(http.HandlerFunc(stageClose(d))))
	return mux
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func writeError(w http.ResponseWriter, status int, code, msg string) {
	writeJSON(w, status, map[string]string{"error": code, "message": msg})
}

func writeAppError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, voice.ErrInvalidInput):
		writeError(w, http.StatusBadRequest, "invalid_input", "invalid request")
	case errors.Is(err, voice.ErrForbidden):
		writeError(w, http.StatusForbidden, "VOICE_FORBIDDEN", "you cannot do that in this voice channel")
	case errors.Is(err, voice.ErrNotFound):
		writeError(w, http.StatusNotFound, "NOT_FOUND", "voice channel not found")
	case errors.Is(err, voice.ErrRoomFull):
		writeError(w, http.StatusConflict, "ROOM_FULL", "this voice channel is full")
	case errors.Is(err, voice.ErrStaleKey):
		writeError(w, http.StatusConflict, "IDEMPOTENCY_STALE", "join again with a new idempotency key")
	case errors.Is(err, voice.ErrNotConnected):
		writeError(w, http.StatusConflict, "NOT_CONNECTED", "not connected to this voice channel")
	case errors.Is(err, voice.ErrInactive):
		writeError(w, http.StatusForbidden, "FORBIDDEN", "account is not active")
	case errors.Is(err, voice.ErrVideoForbidden):
		writeError(w, http.StatusForbidden, "VIDEO_FORBIDDEN", "you cannot share video in this voice channel")
	case errors.Is(err, voice.ErrSourceFull):
		writeError(w, http.StatusConflict, "SOURCE_FULL", "this voice channel already has the maximum number of streams")
	case errors.Is(err, voice.ErrUnavailable):
		w.Header().Set("Retry-After", "2")
		writeError(w, http.StatusServiceUnavailable, "unavailable", "voice is temporarily unavailable")
	default:
		log.Printf("media: internal error: %v", err)
		writeError(w, http.StatusInternalServerError, "internal_error", "unexpected error")
	}
}

func principal(w http.ResponseWriter, r *http.Request) (auth.Principal, bool) {
	p, ok := auth.PrincipalFrom(r.Context())
	if !ok {
		writeError(w, http.StatusUnauthorized, "unauthorized", "missing principal")
	}
	return p, ok
}

func decode(w http.ResponseWriter, r *http.Request, dst any) bool {
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 16<<10)).Decode(dst); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_input", "invalid JSON body")
		return false
	}
	return true
}

func participantJSON(p ports.Participant) map[string]any {
	out := map[string]any{
		"user_id": p.UserID.String(), "state": p.State, "can_speak": p.CanSpeak,
		"self_mute": p.SelfMute, "self_deaf": p.SelfDeaf, "server_mute": p.ServerMute, "server_deaf": p.ServerDeaf,
		"fence": p.Fence, "camera": p.Camera, "screen": p.Screen,
		"room_active_since": p.RoomActiveSince.UTC().Format(time.RFC3339Nano),
	}
	if p.JoinedAt != nil {
		out["joined_at"] = p.JoinedAt.UTC().Format(time.RFC3339Nano)
	}
	return out
}

func rosterJSON(list []ports.Participant) []map[string]any {
	out := make([]map[string]any, 0, len(list))
	for _, p := range list {
		out = append(out, participantJSON(p))
	}
	return out
}

// POST /v1/voice/channels/{id}/join {idempotency_key, display_name?}
func join(d Deps) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		p, ok := principal(w, r)
		if !ok {
			return
		}
		ch, err := uuid.Parse(r.PathValue("id"))
		if err != nil {
			writeError(w, http.StatusBadRequest, "invalid_input", "id must be a UUID")
			return
		}
		var body struct {
			IdempotencyKey string `json:"idempotency_key"`
			DisplayName    string `json:"display_name"`
		}
		if !decode(w, r, &body) {
			return
		}
		idem, err := uuid.Parse(body.IdempotencyKey)
		if err != nil {
			writeError(w, http.StatusBadRequest, "invalid_input", "idempotency_key must be a UUID")
			return
		}
		name := strings.TrimSpace(body.DisplayName)
		if len([]rune(name)) > 64 {
			name = string([]rune(name)[:64])
		}
		res, err := d.Voice.Join(r.Context(), p.Issuer, p.Subject, ch, idem, name)
		if err != nil {
			writeAppError(w, err)
			return
		}
		w.Header().Set("Cache-Control", "no-store")
		writeJSON(w, http.StatusOK, map[string]any{
			"channel_id": ch.String(), "session_id": res.Session.ID.String(), "room": res.Session.RoomName,
			"url": res.URL, "token": res.Token, "can_speak": res.CanSpeak, "user_limit": res.Session.UserLimit,
			"me": participantJSON(res.Participant), "roster": rosterJSON(res.Roster),
		})
	}
}

// POST /v1/voice/leave → 204
func leave(d Deps) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		p, ok := principal(w, r)
		if !ok {
			return
		}
		if err := d.Voice.Leave(r.Context(), p.Issuer, p.Subject); err != nil {
			writeAppError(w, err)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	}
}

// GET /v1/voice/me → {connected, channel_id?, me?}
func me(d Deps) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		p, ok := principal(w, r)
		if !ok {
			return
		}
		cur, err := d.Voice.Current(r.Context(), p.Issuer, p.Subject)
		if err != nil {
			writeAppError(w, err)
			return
		}
		if cur == nil {
			writeJSON(w, http.StatusOK, map[string]any{"connected": false})
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"connected": true, "channel_id": cur.ChannelID.String(), "me": participantJSON(*cur)})
	}
}

// POST /v1/voice/state {self_mute, self_deaf}
func selfState(d Deps) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		p, ok := principal(w, r)
		if !ok {
			return
		}
		var body struct {
			SelfMute bool `json:"self_mute"`
			SelfDeaf bool `json:"self_deaf"`
		}
		if !decode(w, r, &body) {
			return
		}
		out, err := d.Voice.SetSelfState(r.Context(), p.Issuer, p.Subject, body.SelfMute, body.SelfDeaf)
		if err != nil {
			writeAppError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, participantJSON(out))
	}
}

// POST /v1/voice/rosters {channel_ids:[≤100]} → {items:[{channel_id, participants}]}
func rosters(d Deps) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		p, ok := principal(w, r)
		if !ok {
			return
		}
		var body struct {
			ChannelIDs []string `json:"channel_ids"`
		}
		if !decode(w, r, &body) {
			return
		}
		ids := make([]uuid.UUID, 0, len(body.ChannelIDs))
		for _, s := range body.ChannelIDs {
			id, err := uuid.Parse(s)
			if err != nil {
				writeError(w, http.StatusBadRequest, "invalid_input", "channel_ids must be UUIDs")
				return
			}
			ids = append(ids, id)
		}
		out, err := d.Voice.Rosters(r.Context(), p.Issuer, p.Subject, ids)
		if err != nil {
			writeAppError(w, err)
			return
		}
		items := make([]map[string]any, 0, len(out))
		for ch, list := range out {
			items = append(items, map[string]any{"channel_id": ch.String(), "participants": rosterJSON(list)})
		}
		writeJSON(w, http.StatusOK, map[string]any{"items": items})
	}
}

// POST /v1/voice/channels/{id}/members/{uid}/{mute|unmute|deafen|undeafen|disconnect}
func moderate(d Deps) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		p, ok := principal(w, r)
		if !ok {
			return
		}
		ch, err1 := uuid.Parse(r.PathValue("id"))
		uid, err2 := uuid.Parse(r.PathValue("uid"))
		if err1 != nil || err2 != nil {
			writeError(w, http.StatusBadRequest, "invalid_input", "ids must be UUIDs")
			return
		}
		out, err := d.Voice.Moderate(r.Context(), p.Issuer, p.Subject, ch, uid, r.PathValue("action"))
		if err != nil {
			writeAppError(w, err)
			return
		}
		if out == nil {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		writeJSON(w, http.StatusOK, participantJSON(*out))
	}
}

// GET /internal/rtc/admit — Traefik ForwardAuth in front of LiveKit signaling.
// The participant token arrives as ?access_token= on the original URI
// (X-Forwarded-Uri) or as a Bearer header. 200 allows the upgrade; anything
// else (bad token, stale fence, store error) is 401: fail closed. The token
// is never logged.
func admit(d Deps) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		token := ""
		if u, err := url.Parse(r.Header.Get("X-Forwarded-Uri")); err == nil {
			token = u.Query().Get("access_token")
		}
		if token == "" {
			token = strings.TrimSpace(strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer "))
		}
		if d.Voice.Admit(r.Context(), token) {
			w.WriteHeader(http.StatusOK)
			return
		}
		writeError(w, http.StatusUnauthorized, "rtc_denied", "voice admission is not valid")
	}
}

// POST /internal/livekit/webhook — LiveKit signs the body; unsigned → 401.
func webhook(d Deps) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		r.Body = http.MaxBytesReader(w, r.Body, 256<<10)
		ev, err := d.Webhooks.ReceiveWebhook(r)
		if err != nil {
			_, _ = io.Copy(io.Discard, r.Body)
			writeError(w, http.StatusUnauthorized, "unauthorized", "invalid webhook signature")
			return
		}
		in := voice.WebhookEvent{ID: ev.GetId(), Event: ev.GetEvent()}
		if ev.Room != nil {
			in.Room = ev.Room.Name
		}
		if ev.Participant != nil {
			in.Identity, in.SID = ev.Participant.Identity, ev.Participant.Sid
		}
		if ev.Track != nil {
			in.TrackSource = videoSource(ev.Track.Source)
		}
		if ev.CreatedAt > 0 {
			in.CreatedAt = time.Unix(ev.CreatedAt, 0).UTC()
		}
		if err := d.Voice.HandleWebhook(r.Context(), in); err != nil {
			log.Printf("media: webhook %s: %v", in.Event, err)
			writeError(w, http.StatusInternalServerError, "internal_error", "retry")
			return
		}
		w.WriteHeader(http.StatusOK)
	}
}

// POST /v1/voice/publish|unpublish {source: "CAMERA"|"SCREEN"}
func publish(d Deps, on bool) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		p, ok := principal(w, r)
		if !ok {
			return
		}
		var body struct {
			Source string `json:"source"`
		}
		if !decode(w, r, &body) {
			return
		}
		source := strings.ToUpper(strings.TrimSpace(body.Source))
		if on {
			out, err := d.Voice.Publish(r.Context(), p.Issuer, p.Subject, source)
			if err != nil {
				writeAppError(w, err)
				return
			}
			writeJSON(w, http.StatusOK, participantJSON(out))
			return
		}
		out, err := d.Voice.Unpublish(r.Context(), p.Issuer, p.Subject, source)
		if err != nil {
			writeAppError(w, err)
			return
		}
		if out == nil {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		writeJSON(w, http.StatusOK, participantJSON(*out))
	}
}

// videoSource maps a LiveKit track source to a publish slot source ("" for
// the microphone and screen-share audio, which rides on the screen slot).
func videoSource(src lkproto.TrackSource) string {
	switch src {
	case lkproto.TrackSource_CAMERA:
		return domain.SourceCamera
	case lkproto.TrackSource_SCREEN_SHARE:
		return domain.SourceScreen
	}
	return ""
}

func occupancyJSON(list []ports.Occupancy) []map[string]any {
	out := make([]map[string]any, 0, len(list))
	for _, o := range list {
		out = append(out, map[string]any{
			"channel_id": o.ChannelID.String(), "community_id": o.CommunityID.String(), "participants": o.Participants,
			"cameras": o.Cameras, "screens": o.Screens, "user_limit": o.UserLimit,
			"full":         o.UserLimit > 0 && o.Participants >= o.UserLimit,
			"active_since": o.ActiveSince.UTC().Format(time.RFC3339Nano),
		})
	}
	return out
}

// POST /v1/voice/occupancy {channel_ids:[≤200]} → {items:[…]} for viewable rooms.
func occupancy(d Deps) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		p, ok := principal(w, r)
		if !ok {
			return
		}
		var body struct {
			ChannelIDs []uuid.UUID `json:"channel_ids"`
		}
		if !decode(w, r, &body) {
			return
		}
		out, err := d.Voice.Occupancy(r.Context(), p.Issuer, p.Subject, body.ChannelIDs)
		if err != nil {
			writeAppError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"items": occupancyJSON(out)})
	}
}

// GET /v1/voice/live?limit= → public open rooms (counts only).
func liveRooms(d Deps) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if _, ok := principal(w, r); !ok {
			return
		}
		limit, _ := strconv.Atoi(r.URL.Query().Get("limit"))
		out, err := d.Voice.Live(r.Context(), limit)
		if err != nil {
			writeAppError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"items": occupancyJSON(out)})
	}
}

// GET /internal/v1/voice/users/{id} → the user's active voice admission
// (Cosmetics checks it before playing a voice-join entrance, GL-ADR-036).
func voiceOfUser(d Deps) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		id, err := uuid.Parse(r.PathValue("id"))
		if err != nil {
			writeError(w, http.StatusBadRequest, "invalid_input", "id must be a UUID")
			return
		}
		p, err := d.Voice.ActiveOf(r.Context(), id)
		if err != nil {
			writeAppError(w, err)
			return
		}
		w.Header().Set("Cache-Control", "no-store")
		if p == nil {
			writeJSON(w, http.StatusOK, map[string]any{"connected": false})
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"connected": true, "channel_id": p.ChannelID.String(), "state": p.State})
	}
}

// POST /internal/v1/stage/{id}/join {user_id, display_name, idempotency_key}
// → {token, url, room, identity}. Broadcast Control decided the role.
func stageJoin(d Deps) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		id, err := uuid.Parse(r.PathValue("id"))
		if err != nil {
			writeError(w, http.StatusBadRequest, "invalid_input", "id must be a UUID")
			return
		}
		var body struct {
			UserID         uuid.UUID `json:"user_id"`
			DisplayName    string    `json:"display_name"`
			IdempotencyKey uuid.UUID `json:"idempotency_key"`
		}
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4<<10)).Decode(&body); err != nil {
			writeError(w, http.StatusBadRequest, "invalid_input", "invalid JSON body")
			return
		}
		res, err := d.Voice.JoinStage(r.Context(), body.UserID, id, body.IdempotencyKey, body.DisplayName)
		if err != nil {
			writeAppError(w, err)
			return
		}
		w.Header().Set("Cache-Control", "no-store")
		writeJSON(w, http.StatusOK, map[string]any{"token": res.Token, "url": res.URL, "room": res.Session.RoomName,
			"identity": res.Participant.Identity})
	}
}

// GET /internal/v1/stage/{id} → {room, seated}: the open stage room, if any.
func stageRoom(d Deps) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		id, err := uuid.Parse(r.PathValue("id"))
		if err != nil {
			writeError(w, http.StatusBadRequest, "invalid_input", "id must be a UUID")
			return
		}
		room, n, err := d.Voice.StageRoom(r.Context(), id)
		if err != nil {
			writeAppError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"room": room, "seated": n})
	}
}

// POST /internal/v1/stage/{id}/close → 204: every seat ends, the room is dropped.
func stageClose(d Deps) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		id, err := uuid.Parse(r.PathValue("id"))
		if err != nil {
			writeError(w, http.StatusBadRequest, "invalid_input", "id must be a UUID")
			return
		}
		if err := d.Voice.CloseStage(r.Context(), id); err != nil {
			writeAppError(w, err)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	}
}

// POST /internal/v1/stage/{id}/kick {user_id} → 204: the viewer's WebRTC
// connections are dropped and its open viewer tokens refused.
func stageKick(d Deps) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		id, err := uuid.Parse(r.PathValue("id"))
		if err != nil {
			writeError(w, http.StatusBadRequest, "invalid_input", "id must be a UUID")
			return
		}
		var body struct {
			UserID uuid.UUID `json:"user_id"`
		}
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4<<10)).Decode(&body); err != nil {
			writeError(w, http.StatusBadRequest, "invalid_input", "invalid JSON body")
			return
		}
		if err := d.Voice.KickViewer(r.Context(), id, body.UserID); err != nil {
			writeAppError(w, err)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	}
}

// POST /internal/v1/stage/{id}/watch {user_id} → {url, token, room}: a hidden,
// subscribe-only WebRTC viewer token for the open stage (404: not live).
func stageWatch(d Deps) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		id, err := uuid.Parse(r.PathValue("id"))
		if err != nil {
			writeError(w, http.StatusBadRequest, "invalid_input", "id must be a UUID")
			return
		}
		var body struct {
			UserID uuid.UUID `json:"user_id"`
		}
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4<<10)).Decode(&body); err != nil {
			writeError(w, http.StatusBadRequest, "invalid_input", "invalid JSON body")
			return
		}
		res, err := d.Voice.WatchStage(r.Context(), id, body.UserID)
		if err != nil {
			writeAppError(w, err)
			return
		}
		w.Header().Set("Cache-Control", "no-store")
		writeJSON(w, http.StatusOK, map[string]any{"url": res.URL, "token": res.Token, "room": res.Room})
	}
}

func captureRosterJSON(ps []ports.Participant) []map[string]any {
	out := make([]map[string]any, 0, len(ps))
	for _, p := range ps {
		out = append(out, map[string]any{
			"user_id": p.UserID.String(), "identity": p.Identity, "state": p.State, "can_speak": p.CanSpeak,
			"self_mute": p.SelfMute, "server_mute": p.ServerMute,
		})
	}
	return out
}

// GET /internal/v1/voice/channels/{id}/roster → {room, participants}: who is
// admitted in the channel's open room (empty when none). AI services use it
// to know whose consent a capture needs (GL-ADR-062).
func roster(d Deps) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		id, err := uuid.Parse(r.PathValue("id"))
		if err != nil {
			writeError(w, http.StatusBadRequest, "invalid_input", "id must be a UUID")
			return
		}
		ps, err := d.Voice.Roster(r.Context(), id)
		if err != nil {
			writeAppError(w, err)
			return
		}
		room := ""
		if len(ps) > 0 {
			room = ps[0].RoomName
		}
		w.Header().Set("Cache-Control", "no-store")
		writeJSON(w, http.StatusOK, map[string]any{"room": room, "participants": captureRosterJSON(ps)})
	}
}

// POST /internal/v1/voice/channels/{id}/ai-capture {speech_session_id, purpose}
// → {url, token, room, identity, participants}: a hidden, subscribe-only,
// no-publish SFU token for an AI capture worker (404: no open room).
func aiCapture(d Deps) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		id, err := uuid.Parse(r.PathValue("id"))
		if err != nil {
			writeError(w, http.StatusBadRequest, "invalid_input", "id must be a UUID")
			return
		}
		var body struct {
			SpeechSessionID uuid.UUID `json:"speech_session_id"`
			Purpose         string    `json:"purpose"`
		}
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4<<10)).Decode(&body); err != nil {
			writeError(w, http.StatusBadRequest, "invalid_input", "invalid JSON body")
			return
		}
		g, err := d.Voice.AICapture(r.Context(), id, body.SpeechSessionID, body.Purpose)
		if err != nil {
			writeAppError(w, err)
			return
		}
		w.Header().Set("Cache-Control", "no-store")
		writeJSON(w, http.StatusOK, map[string]any{"url": g.URL, "token": g.Token, "room": g.Room,
			"identity": g.Identity, "participants": captureRosterJSON(g.Participants)})
	}
}
