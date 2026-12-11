// Package voice holds the Media Control use cases for community voice
// channels (GL-ADR-032, design Rev3 §5): join/switch, leave, self state,
// rosters, moderation, the RTC edge check, LiveKit webhooks and the
// reconciler. Community decides who may connect; LiveKit carries the audio;
// this package keeps the two consistent and never holds a DB transaction
// across a LiveKit call.
package voice

import (
	"context"
	"errors"
	"sync"
	"time"

	"github.com/devcldkai229/glitch/services/media/internal/domain/voice"
	"github.com/devcldkai229/glitch/services/media/internal/ports"
	"github.com/google/uuid"

	"github.com/devcldkai229/glitch/libs/go/platform/obs"
)

// Errors mapped to HTTP by the adapter.
var (
	ErrInvalidInput = errors.New("voice: invalid input")
	ErrForbidden    = errors.New("voice: forbidden")   // not allowed to connect / moderate
	ErrNotFound     = errors.New("voice: not found")   // not a visible voice channel
	ErrRoomFull     = errors.New("voice: room full")   // ROOM_FULL
	ErrUnavailable  = errors.New("voice: unavailable") // Community/Identity/SFU down (fail closed)
	ErrInactive     = errors.New("voice: inactive")    // account not ACTIVE
	ErrStaleKey     = errors.New("voice: idempotency key reused")
	ErrNotConnected = errors.New("voice: not connected")
	// ErrVideoForbidden: no STREAM (camera) / SHARE_SCREEN permission here.
	ErrVideoForbidden = errors.New("voice: video forbidden")
	// ErrSourceFull: the room already has the maximum cameras / screen shares.
	ErrSourceFull = errors.New("voice: video source full")
)

// Permission names (Community role.NameToBit).
const (
	PermView    = "VIEW_CHANNEL"
	PermConnect = "CONNECT_VOICE"
	PermSpeak   = "SPEAK"
	PermMute    = "MUTE_MEMBERS"
	PermDeafen  = "DEAFEN_MEMBERS"
	PermMove    = "MOVE_MEMBERS"
	PermStream  = "STREAM"       // camera / live video
	PermScreen  = "SHARE_SCREEN" // screen share (+ its audio)
)

// TokenTTL is the participant token lifetime: long enough to connect,
// short enough that a stolen token is useless soon. A connected client gets
// refreshed tokens from LiveKit with the same identity.
const TokenTTL = 2 * time.Minute

// Service wires the ports.
type Service struct {
	Users     ports.UserResolver
	Authz     ports.Authz
	Store     ports.Store
	Rooms     ports.Rooms
	Tokens    ports.Tokens
	Publisher ports.Publisher
	// PublicURL is the browser-facing LiveKit signaling URL (through the RTC edge).
	PublicURL string
	// InternalURL is the SFU signaling URL on loopback, for server-side AI
	// capture workers (never handed to a browser).
	InternalURL string
	Now         func() time.Time
	// MaxCamera / MaxScreen are the per-room video caps (0 = domain default).
	MaxCamera int
	MaxScreen int

	kicked kickList
}

func (s *Service) limitFor(source string) int {
	if source == voice.SourceScreen {
		if s.MaxScreen > 0 {
			return s.MaxScreen
		}
		return voice.DefaultMaxScreen
	}
	if s.MaxCamera > 0 {
		return s.MaxCamera
	}
	return voice.DefaultMaxCamera
}

// grantsOf is the SFU permission set an admission must have: server mute only
// takes the microphone, server deafen only takes subscribing, and video
// sources follow the publish slots.
func grantsOf(p ports.Participant) ports.Grants {
	return ports.Grants{Speak: p.CanSpeak && !p.ServerMute, Hear: !p.ServerDeaf, Camera: p.Camera, Screen: p.Screen}
}

func (s *Service) now() time.Time {
	if s.Now != nil {
		return s.Now().UTC()
	}
	return time.Now().UTC()
}

func (s *Service) actor(ctx context.Context, issuer, subject string) (uuid.UUID, error) {
	if issuer == "" || subject == "" {
		return uuid.Nil, ErrInvalidInput
	}
	id, err := s.Users.Resolve(ctx, issuer, subject)
	if errors.Is(err, ports.ErrInactive) {
		return uuid.Nil, ErrInactive
	}
	if err != nil {
		return uuid.Nil, ErrUnavailable
	}
	return id, nil
}

func event(p ports.Participant) ports.RosterEvent {
	return ports.RosterEvent{
		ChannelID: p.ChannelID, UserID: p.UserID, State: p.State, CanSpeak: p.CanSpeak,
		SelfMute: p.SelfMute, SelfDeaf: p.SelfDeaf, ServerMute: p.ServerMute, ServerDeaf: p.ServerDeaf,
		Camera: p.Camera, Screen: p.Screen, Fence: p.Fence, RoomActiveSince: p.RoomActiveSince,
	}
}

// JoinResult is what the browser needs to connect.
type JoinResult struct {
	Participant ports.Participant
	Session     ports.Session
	Token       string
	URL         string
	CanSpeak    bool
	Roster      []ports.Participant
}

// Join admits the caller to a VOICE channel (switching from any other room).
func (s *Service) Join(ctx context.Context, issuer, subject string, channelID, idem uuid.UUID, displayName string) (JoinResult, error) {
	if channelID == uuid.Nil || idem == uuid.Nil {
		return JoinResult{}, ErrInvalidInput
	}
	userID, err := s.actor(ctx, issuer, subject)
	if err != nil {
		return JoinResult{}, err
	}
	d, err := s.Authz.Check(ctx, userID, channelID, []string{PermView, PermConnect})
	if err != nil {
		return JoinResult{}, ErrUnavailable
	}
	if d.ChannelType != "VOICE" || d.State != "ACTIVE" {
		return JoinResult{}, ErrNotFound
	}
	if !d.Allowed {
		if len(d.Missing) == 1 && d.Missing[0] == PermConnect {
			return JoinResult{}, ErrForbidden // sees the channel, may not connect
		}
		return JoinResult{}, ErrNotFound
	}
	speak, err := s.Authz.Check(ctx, userID, channelID, []string{PermSpeak})
	if err != nil {
		return JoinResult{}, ErrUnavailable
	}
	limit, err := s.Authz.UserLimit(ctx, channelID, false)
	if err != nil {
		return JoinResult{}, ErrUnavailable
	}
	in := ports.JoinInput{
		UserID: userID, ChannelID: channelID, CommunityID: d.CommunityID, UserLimit: voice.EffectiveLimit(limit),
		CanSpeak: speak.Allowed, IdempotencyKey: idem, Now: s.now(),
	}
	res, err := s.Store.Join(ctx, in)
	if errors.Is(err, ports.ErrRoomFull) {
		// The cached limit may be older than an admin's change: re-read once.
		if fresh, ferr := s.Authz.UserLimit(ctx, channelID, true); ferr == nil && voice.EffectiveLimit(fresh) != in.UserLimit {
			in.UserLimit = voice.EffectiveLimit(fresh)
			res, err = s.Store.Join(ctx, in)
		}
	}
	switch {
	case errors.Is(err, ports.ErrRoomFull):
		return JoinResult{}, ErrRoomFull
	case errors.Is(err, ports.ErrStaleIdempotency):
		return JoinResult{}, ErrStaleKey
	case err != nil:
		return JoinResult{}, err
	}
	// After commit, outside any transaction: SFU work and roster fan-out.
	if res.Replaced != nil {
		old := *res.Replaced
		if err := s.Rooms.RemoveParticipant(ctx, old.RoomName, old.Identity); err != nil {
			obs.Logf(ctx, "media: remove replaced participant: %v", err) // the edge check already rejects it
		}
		s.Publisher.Publish(ctx, event(old))
	}
	// LiveKit auto-creates a room on first join too; creating it here sets the
	// seat cap at the SFU as a second guard and surfaces an SFU outage early.
	if res.NewSession {
		if err := s.Rooms.EnsureRoom(ctx, res.Session.RoomName, voice.MaxUserLimit); err != nil {
			// Undo the seat so a dead SFU never strands users in CONNECTING.
			_, _ = s.Store.EndByIdentity(ctx, res.Session.RoomName, res.Participant.Identity, voice.StateExpired, "SFU_UNAVAILABLE", s.now())
			return JoinResult{}, ErrUnavailable
		}
	}
	token, err := s.Tokens.Participant(res.Session.RoomName, res.Participant.Identity, displayName, res.Participant.CanSpeak, TokenTTL)
	if err != nil {
		return JoinResult{}, err
	}
	if !res.Replayed {
		s.Publisher.Publish(ctx, event(res.Participant))
	}
	rosters, err := s.Store.Rosters(ctx, []uuid.UUID{channelID})
	if err != nil {
		return JoinResult{}, err
	}
	return JoinResult{
		Participant: res.Participant, Session: res.Session, Token: token, URL: s.PublicURL,
		CanSpeak: res.Participant.CanSpeak, Roster: rosters[channelID],
	}, nil
}

// Leave ends the caller's voice connection (idempotent).
func (s *Service) Leave(ctx context.Context, issuer, subject string) error {
	userID, err := s.actor(ctx, issuer, subject)
	if err != nil {
		return err
	}
	p, err := s.Store.Leave(ctx, userID, voice.StateLeft, "LEFT", s.now())
	if err != nil || p == nil {
		return err
	}
	if err := s.Rooms.RemoveParticipant(ctx, p.RoomName, p.Identity); err != nil {
		obs.Logf(ctx, "media: remove on leave: %v", err)
	}
	s.Publisher.Publish(ctx, event(*p))
	return nil
}

// SetSelfState records the caller's own mute/deafen for the roster.
func (s *Service) SetSelfState(ctx context.Context, issuer, subject string, mute, deaf bool) (ports.Participant, error) {
	userID, err := s.actor(ctx, issuer, subject)
	if err != nil {
		return ports.Participant{}, err
	}
	p, err := s.Store.SetSelfState(ctx, userID, mute || deaf, deaf) // deafen implies mute (Discord)
	if errors.Is(err, ports.ErrNotFound) {
		return ports.Participant{}, ErrNotConnected
	}
	if err != nil {
		return ports.Participant{}, err
	}
	s.Publisher.Publish(ctx, event(*p))
	return *p, nil
}

// Current is the caller's active admission (nil when not connected).
func (s *Service) Current(ctx context.Context, issuer, subject string) (*ports.Participant, error) {
	userID, err := s.actor(ctx, issuer, subject)
	if err != nil {
		return nil, err
	}
	return s.Store.ActiveByUser(ctx, userID)
}

// ActiveOf is a user's active admission by id (internal callers that already
// identified the user; nil when not connected).
func (s *Service) ActiveOf(ctx context.Context, userID uuid.UUID) (*ports.Participant, error) {
	p, err := s.Store.ActiveByUser(ctx, userID)
	if err != nil {
		return nil, ErrUnavailable
	}
	return p, nil
}

// MaxRosterChannels bounds one roster request (sidebar of one community).
const MaxRosterChannels = 100

// Rosters returns who is in each voice channel the caller can see.
func (s *Service) Rosters(ctx context.Context, issuer, subject string, channelIDs []uuid.UUID) (map[uuid.UUID][]ports.Participant, error) {
	if len(channelIDs) == 0 || len(channelIDs) > MaxRosterChannels {
		return nil, ErrInvalidInput
	}
	userID, err := s.actor(ctx, issuer, subject)
	if err != nil {
		return nil, err
	}
	allowed, err := s.Authz.CheckBatch(ctx, userID, channelIDs, []string{PermView})
	if err != nil {
		return nil, ErrUnavailable
	}
	visible := make([]uuid.UUID, 0, len(channelIDs))
	for _, id := range channelIDs {
		if allowed[id] {
			visible = append(visible, id)
		}
	}
	return s.Store.Rosters(ctx, visible)
}

// Moderation actions.
const (
	ActMute       = "mute"
	ActUnmute     = "unmute"
	ActDeafen     = "deafen"
	ActUndeafen   = "undeafen"
	ActDisconnect = "disconnect"
	ActStopCamera = "stop-camera"
	ActStopScreen = "stop-screen"
)

// Moderate applies a server action on another member's voice connection.
func (s *Service) Moderate(ctx context.Context, issuer, subject string, channelID, targetID uuid.UUID, action string) (*ports.Participant, error) {
	need := map[string]string{ActMute: PermMute, ActUnmute: PermMute, ActDeafen: PermDeafen, ActUndeafen: PermDeafen,
		ActDisconnect: PermMove, ActStopCamera: PermMute, ActStopScreen: PermMute}[action]
	if need == "" || channelID == uuid.Nil || targetID == uuid.Nil {
		return nil, ErrInvalidInput
	}
	actorID, err := s.actor(ctx, issuer, subject)
	if err != nil {
		return nil, err
	}
	d, err := s.Authz.Check(ctx, actorID, channelID, []string{PermView, need})
	if err != nil {
		return nil, ErrUnavailable
	}
	if d.ChannelType != "VOICE" {
		return nil, ErrNotFound
	}
	if !d.Allowed {
		return nil, ErrForbidden
	}
	// The permission bit is not enough: a moderator may not act on the owner
	// or on someone whose role is at or above theirs (security review 2026-12-06).
	if targetID != actorID {
		ok, err := s.Authz.CanModerate(ctx, actorID, targetID, d.CommunityID)
		if err != nil {
			return nil, ErrUnavailable
		}
		if !ok {
			return nil, ErrForbidden
		}
	}
	sess, err := s.Store.OpenSession(ctx, channelID)
	if err != nil {
		return nil, err
	}
	if sess == nil {
		return nil, ErrNotConnected
	}
	now := s.now()
	if action == ActStopCamera || action == ActStopScreen {
		source, audit := voice.SourceCamera, "STOP_CAMERA"
		if action == ActStopScreen {
			source, audit = voice.SourceScreen, "STOP_SCREEN"
		}
		p, err := s.Store.StopSource(ctx, sess.ID, actorID, targetID, source, audit, now)
		if errors.Is(err, ports.ErrNotFound) {
			return nil, ErrNotConnected
		}
		if err != nil {
			return nil, err
		}
		if err := s.Rooms.SetPermission(ctx, p.RoomName, p.Identity, grantsOf(*p)); err != nil {
			obs.Logf(ctx, "media: stop source at SFU: %v", err)
			return nil, ErrUnavailable
		}
		s.Publisher.Publish(ctx, event(*p))
		return p, nil
	}
	if action == ActDisconnect {
		p, err := s.endTarget(ctx, sess, targetID, "DISCONNECTED_BY_MODERATOR", now)
		if err != nil || p == nil {
			return p, err
		}
		if err := s.Store.RecordDisconnect(ctx, sess.ID, actorID, targetID, now); err != nil {
			obs.Logf(ctx, "media: audit disconnect: %v", err)
		}
		return p, nil
	}
	t, f := true, false
	var mute, deaf *bool
	audit := map[string]string{ActMute: "SERVER_MUTE", ActUnmute: "SERVER_UNMUTE", ActDeafen: "SERVER_DEAFEN", ActUndeafen: "SERVER_UNDEAFEN"}[action]
	switch action {
	case ActMute:
		mute = &t
	case ActUnmute:
		mute = &f
	case ActDeafen:
		deaf = &t
	case ActUndeafen:
		deaf = &f
	}
	p, err := s.Store.SetServerState(ctx, sess.ID, actorID, targetID, mute, deaf, audit, now)
	if errors.Is(err, ports.ErrNotFound) {
		return nil, ErrNotConnected
	}
	if err != nil {
		return nil, err
	}
	if err := s.Rooms.SetPermission(ctx, p.RoomName, p.Identity, grantsOf(*p)); err != nil {
		obs.Logf(ctx, "media: apply server state at SFU: %v", err)
		return nil, ErrUnavailable
	}
	s.Publisher.Publish(ctx, event(*p))
	return p, nil
}

// OpsDisconnect removes people from a voice channel for the platform
// (operator, GL-ADR-068): users, or everyone when users is empty. Returns
// who left.
func (s *Service) OpsDisconnect(ctx context.Context, channelID uuid.UUID, users []uuid.UUID) ([]uuid.UUID, error) {
	sess, err := s.Store.OpenSession(ctx, channelID)
	if err != nil {
		return nil, err
	}
	if sess == nil {
		return nil, ErrNotConnected
	}
	if len(users) == 0 {
		rosters, err := s.Store.Rosters(ctx, []uuid.UUID{channelID})
		if err != nil {
			return nil, err
		}
		for _, p := range rosters[channelID] {
			users = append(users, p.UserID)
		}
	}
	var out []uuid.UUID
	for _, u := range users {
		p, err := s.endTarget(ctx, sess, u, "DISCONNECTED_BY_PLATFORM", s.now())
		if errors.Is(err, ErrNotConnected) {
			continue
		}
		if err != nil {
			return out, err
		}
		if p != nil {
			out = append(out, u)
		}
	}
	if len(out) == 0 {
		return nil, ErrNotConnected
	}
	return out, nil
}

func (s *Service) endTarget(ctx context.Context, sess *ports.Session, targetID uuid.UUID, reason string, now time.Time) (*ports.Participant, error) {
	rosters, err := s.Store.Rosters(ctx, []uuid.UUID{sess.ChannelID})
	if err != nil {
		return nil, err
	}
	for _, p := range rosters[sess.ChannelID] {
		if p.UserID != targetID {
			continue
		}
		ended, err := s.Store.EndByIdentity(ctx, p.RoomName, p.Identity, voice.StateRevoked, reason, now)
		if err != nil || ended == nil {
			return ended, err
		}
		if err := s.Rooms.RemoveParticipant(ctx, ended.RoomName, ended.Identity); err != nil {
			obs.Logf(ctx, "media: remove participant: %v", err)
		}
		s.Publisher.Publish(ctx, event(*ended))
		return ended, nil
	}
	return nil, ErrNotConnected
}

// Admit is the RTC edge check (Traefik ForwardAuth before LiveKit signaling):
// the token must be ours and unexpired, and its identity must still be the
// user's current admission in that room. Any error denies.
func (s *Service) Admit(ctx context.Context, token string) bool {
	if token == "" {
		return false
	}
	identity, room, err := s.Tokens.Verify(token)
	if err != nil {
		return false
	}
	if broadcastID, userID, err := voice.ParseViewerIdentity(identity); err == nil {
		if s.kicked.has(broadcastID, userID, time.Now()) {
			return false
		}
		open, _, err := s.StageRoom(ctx, broadcastID)
		return err == nil && open != "" && open == room
	}
	userID, fence, err := voice.ParseIdentity(identity)
	if err != nil {
		return false
	}
	ok, err := s.Store.AdmissionValid(ctx, userID, fence, room)
	return err == nil && ok
}

// Publish grants the caller one video source ("CAMERA" or "SCREEN") in the
// room they are in: Community decides the permission (STREAM / SHARE_SCREEN),
// the slot is counted against the room cap, then the SFU starts accepting
// that source. The browser publishes only after this returns.
func (s *Service) Publish(ctx context.Context, issuer, subject, source string) (ports.Participant, error) {
	if !voice.ValidSource(source) {
		return ports.Participant{}, ErrInvalidInput
	}
	userID, err := s.actor(ctx, issuer, subject)
	if err != nil {
		return ports.Participant{}, err
	}
	cur, err := s.Store.ActiveByUser(ctx, userID)
	if err != nil {
		return ports.Participant{}, err
	}
	if cur == nil {
		return ports.Participant{}, ErrNotConnected
	}
	need := PermStream
	if source == voice.SourceScreen {
		need = PermScreen
	}
	d, err := s.Authz.Check(ctx, userID, cur.ChannelID, []string{PermView, PermConnect, need})
	if err != nil {
		return ports.Participant{}, ErrUnavailable
	}
	if !d.Allowed {
		return ports.Participant{}, ErrVideoForbidden
	}
	p, err := s.Store.ReservePublish(ctx, userID, source, s.limitFor(source), s.now())
	switch {
	case errors.Is(err, ports.ErrSourceFull):
		return ports.Participant{}, ErrSourceFull
	case errors.Is(err, ports.ErrNotFound):
		return ports.Participant{}, ErrNotConnected
	case err != nil:
		return ports.Participant{}, err
	}
	if err := s.Rooms.SetPermission(ctx, p.RoomName, p.Identity, grantsOf(*p)); err != nil {
		obs.Logf(ctx, "media: grant %s at SFU: %v", source, err)
		// Give the slot back: the browser could not publish anyway.
		if back, _, rerr := s.Store.ReleasePublish(ctx, userID, source); rerr == nil && back != nil {
			s.Publisher.Publish(ctx, event(*back))
		}
		return ports.Participant{}, ErrUnavailable
	}
	s.Publisher.Publish(ctx, event(*p))
	return *p, nil
}

// Unpublish gives the caller's video source back (idempotent).
func (s *Service) Unpublish(ctx context.Context, issuer, subject, source string) (*ports.Participant, error) {
	if !voice.ValidSource(source) {
		return nil, ErrInvalidInput
	}
	userID, err := s.actor(ctx, issuer, subject)
	if err != nil {
		return nil, err
	}
	p, released, err := s.Store.ReleasePublish(ctx, userID, source)
	if err != nil || p == nil {
		return p, err
	}
	if released {
		s.revokeVideo(ctx, *p)
	}
	return p, nil
}

// revokeVideo re-applies the grants after a slot went away and tells the room.
func (s *Service) revokeVideo(ctx context.Context, p ports.Participant) {
	if err := s.Rooms.SetPermission(ctx, p.RoomName, p.Identity, grantsOf(p)); err != nil {
		obs.Logf(ctx, "media: revoke video at SFU: %v", err) // the reconciler retries via the slot check
	}
	s.Publisher.Publish(ctx, event(p))
}

// MaxOccupancyChannels bounds one occupancy request (a home page's rooms).
const MaxOccupancyChannels = 200

// Occupancy returns live counts for the voice channels the caller may view
// (Home "Happening now"); others are dropped silently.
func (s *Service) Occupancy(ctx context.Context, issuer, subject string, channelIDs []uuid.UUID) ([]ports.Occupancy, error) {
	if len(channelIDs) == 0 || len(channelIDs) > MaxOccupancyChannels {
		return nil, ErrInvalidInput
	}
	userID, err := s.actor(ctx, issuer, subject)
	if err != nil {
		return nil, err
	}
	occ, err := s.Store.Occupancy(ctx, channelIDs, MaxOccupancyChannels)
	if err != nil || len(occ) == 0 {
		return occ, err
	}
	ids := make([]uuid.UUID, 0, len(occ))
	for _, o := range occ {
		ids = append(ids, o.ChannelID)
	}
	allowed, err := s.Authz.CheckBatch(ctx, userID, ids, []string{PermView})
	if err != nil {
		return nil, ErrUnavailable
	}
	out := occ[:0]
	for _, o := range occ {
		if allowed[o.ChannelID] {
			out = append(out, o)
		}
	}
	return out, nil
}

type liveCache struct {
	mu   sync.Mutex
	at   time.Time
	rows []ports.Occupancy
}

var live liveCache

// Live returns the busiest open rooms of PUBLIC communities in guest-visible
// channels (Discover "Live now" / Drop In): counts only, cached 15s.
func (s *Service) Live(ctx context.Context, limit int) ([]ports.Occupancy, error) {
	if limit <= 0 || limit > 48 {
		limit = 24
	}
	live.mu.Lock()
	if time.Since(live.at) < 15*time.Second {
		rows := live.rows
		live.mu.Unlock()
		return trim(rows, limit), nil
	}
	live.mu.Unlock()
	occ, err := s.Store.Occupancy(ctx, nil, 100)
	if err != nil {
		return nil, err
	}
	pairs := make(map[uuid.UUID]uuid.UUID, len(occ))
	for _, o := range occ {
		pairs[o.ChannelID] = o.CommunityID
	}
	var visible []ports.Occupancy
	if len(pairs) > 0 {
		ok, err := s.Authz.GuestVisible(ctx, pairs)
		if err != nil {
			return nil, ErrUnavailable
		}
		for _, o := range occ {
			if ok[o.ChannelID] {
				visible = append(visible, o)
			}
		}
	}
	live.mu.Lock()
	live.at, live.rows = time.Now(), visible
	live.mu.Unlock()
	return trim(visible, limit), nil
}

func trim(rows []ports.Occupancy, n int) []ports.Occupancy {
	if len(rows) > n {
		return rows[:n]
	}
	return rows
}
