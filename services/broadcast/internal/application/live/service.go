// Package live holds the GLITCH Live use cases (GL-ADR-040/041): create,
// stage seats, start (Egress → origin), the ready watcher with its fence,
// end, playback grants, live-lane tickets, origin authorization and moderation.
package live

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"strings"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"

	"github.com/devcldkai229/glitch/services/broadcast/internal/domain/live"
	"github.com/devcldkai229/glitch/services/broadcast/internal/ports"

	"github.com/devcldkai229/glitch/libs/go/platform/obs"
)

// Errors mapped by the HTTP adapter.
var (
	ErrInvalid     = errors.New("live: invalid input")
	ErrNotFound    = errors.New("live: not found")
	ErrForbidden   = errors.New("live: forbidden")
	ErrConflict    = errors.New("live: conflict")
	ErrHostBusy    = errors.New("live: host already live")
	ErrCapacity    = errors.New("live: broadcast capacity reached")
	ErrNotReady    = errors.New("live: join the stage before going live")
	ErrUnavailable = errors.New("live: dependency unavailable")
	ErrInactive    = errors.New("live: account not active")
)

const (
	needView  = "VIEW_CHANNEL"
	needStart = "START_LIVE"
)

// Service wires the ports.
type Service struct {
	Store       ports.Store
	bans        banCache
	Users       ports.Users
	Communities ports.Communities
	Stage       ports.Stage
	Egress      ports.Egress
	Origin      ports.Origin
	Bus         ports.LiveBus
	// Snapshots grabs discovery thumbnails (nil: off).
	Snapshots ports.Snapshots
	// GrantSecret signs playback grants and live-lane tickets (HS256).
	GrantSecret []byte
	// RTMPBase is where Egress pushes: rtmp://mediamtx:1935 (inside the Docker network).
	RTMPBase string
	// HLSBase is the viewer URL root: http://hls.localhost.
	HLSBase string
	// LiveWSURL is the live lane WebSocket (ws://127.0.0.1:8095/live/ws).
	LiveWSURL string
	// WebRTCMaxViewers caps low-latency viewers (subscribe-only in the stage
	// SFU room). 0 turns the WebRTC path off: everyone gets LL-HLS.
	WebRTCMaxViewers int
	// MaxConcurrent caps broadcasts on air at once (0 = no cap): starting one
	// more answers ErrCapacity instead of starving the encoders.
	MaxConcurrent int
	Now           func() time.Time
}

func (s *Service) now() time.Time {
	if s.Now != nil {
		return s.Now().UTC()
	}
	return time.Now().UTC()
}

// Principal is the verified caller.
type Principal struct{ Issuer, Subject string }

func (s *Service) actor(ctx context.Context, p Principal) (uuid.UUID, error) {
	if p.Issuer == "" || p.Subject == "" {
		return uuid.Nil, ErrInvalid
	}
	id, err := s.Users.Resolve(ctx, p.Issuer, p.Subject)
	if errors.Is(err, ports.ErrInactive) {
		return uuid.Nil, ErrInactive
	}
	if err != nil {
		return uuid.Nil, ErrUnavailable
	}
	return id, nil
}

func fail(err error) error {
	switch {
	case err == nil:
		return nil
	case errors.Is(err, ports.ErrNotFound):
		return ErrNotFound
	case errors.Is(err, ports.ErrConflict):
		return ErrConflict
	case errors.Is(err, ports.ErrHostBusy):
		return ErrHostBusy
	case errors.Is(err, ports.ErrCapacity):
		return ErrCapacity
	case errors.Is(err, ports.ErrUnavailable):
		return ErrUnavailable
	}
	return err
}

// ---------------------------------------------------------------------------
// Create

// CreateInput is a DRAFT from the host studio.
type CreateInput struct {
	Principal
	Origin       string
	CommunityID  *uuid.UUID
	ChannelID    *uuid.UUID
	Title        string
	Audience     string
	Discoverable bool
	Orientation  string
	GiftsEnabled *bool
	// Topic is a taxonomy key (gaming, gaming.rpg, entertainment.music…); optional.
	Topic string
}

// Create checks START_LIVE where the broadcast goes (Community decides; the
// server resolves a channel's community) and stores a DRAFT.
func (s *Service) Create(ctx context.Context, in CreateInput) (View, error) {
	me, err := s.actor(ctx, in.Principal)
	if err != nil {
		return View{}, err
	}
	title, err := live.CheckTitle(in.Title)
	if err != nil {
		return View{}, fmt.Errorf("%w: %v", ErrInvalid, err)
	}
	if !live.AudienceAllowed(in.Origin, in.Audience) {
		return View{}, fmt.Errorf("%w: %v", ErrInvalid, live.ErrAudience)
	}
	if in.Orientation == "" {
		in.Orientation = "LANDSCAPE"
	}
	if in.Orientation != "LANDSCAPE" && in.Orientation != "PORTRAIT" {
		return View{}, fmt.Errorf("%w: orientation", ErrInvalid)
	}
	topic, err := live.CheckTopic(in.Topic)
	if err != nil {
		return View{}, fmt.Errorf("%w: %v", ErrInvalid, err)
	}
	now := s.now()
	b := live.Broadcast{ID: uuid.Must(uuid.NewV7()), HostID: me, Origin: in.Origin, Title: title, Orientation: in.Orientation,
		Audience: in.Audience, TopicKey: topic, GiftsEnabled: true, ChatMode: "OPEN", State: live.StateDraft, StreamKey: live.NewStreamKey(),
		CreatedAt: now, UpdatedAt: now, Version: 1}
	if in.GiftsEnabled != nil {
		b.GiftsEnabled = *in.GiftsEnabled
	}
	// Gifts are for vertical lives only.
	b.GiftsEnabled = b.GiftsEnabled && live.GiftsAllowed(b.Orientation)
	switch in.Origin {
	case live.OriginPersonal:
		if in.CommunityID != nil || in.ChannelID != nil {
			return View{}, fmt.Errorf("%w: %v", ErrInvalid, live.ErrOrigin)
		}
		b.Discoverable = in.Discoverable && in.Audience == live.AudiencePublic
	case live.OriginCommunity:
		if in.CommunityID == nil || in.ChannelID != nil {
			return View{}, fmt.Errorf("%w: %v", ErrInvalid, live.ErrOrigin)
		}
		ok, err := s.Communities.Community(ctx, me, *in.CommunityID, []string{needStart})
		if err != nil {
			return View{}, ErrUnavailable
		}
		if !ok {
			return View{}, ErrForbidden
		}
		if in.Audience == live.AudiencePublic {
			pub, err := s.Communities.Public(ctx, []uuid.UUID{*in.CommunityID})
			if err != nil {
				return View{}, ErrUnavailable
			}
			if !pub[*in.CommunityID] {
				return View{}, fmt.Errorf("%w: %v", ErrInvalid, live.ErrAudience)
			}
			b.Discoverable = in.Discoverable
		}
		b.CommunityID = in.CommunityID
	case live.OriginChannel:
		if in.ChannelID == nil {
			return View{}, fmt.Errorf("%w: %v", ErrInvalid, live.ErrOrigin)
		}
		got, err := s.Communities.Channels(ctx, me, []uuid.UUID{*in.ChannelID}, []string{needView, needStart})
		if err != nil {
			return View{}, ErrUnavailable
		}
		d := got[*in.ChannelID]
		if !d.Allowed {
			return View{}, ErrForbidden
		}
		if in.CommunityID != nil && *in.CommunityID != d.CommunityID {
			return View{}, fmt.Errorf("%w: %v", ErrInvalid, live.ErrOrigin)
		}
		cid := d.CommunityID
		b.CommunityID, b.ChannelID = &cid, in.ChannelID
	default:
		return View{}, fmt.Errorf("%w: %v", ErrInvalid, live.ErrOrigin)
	}
	if err := s.Store.Create(ctx, b); err != nil {
		return View{}, fail(err)
	}
	return s.view(ctx, me, b)
}

// ---------------------------------------------------------------------------
// Visibility

// mayWatch: host and active cohosts always; everyone else only while the
// broadcast is watchable (or ended, for its card) and the audience allows,
// with blocks winning. A DRAFT is never visible to others.
func (s *Service) mayWatch(ctx context.Context, me uuid.UUID, b live.Broadcast) (bool, error) {
	if b.HostID == me {
		return true, nil
	}
	if banned, err := s.watchBanned(ctx, b.ID, me); err != nil {
		return false, ErrUnavailable
	} else if banned {
		return false, nil
	}
	if b.State == live.StateDraft || b.State == live.StateCancelled {
		roles, err := s.Store.Roles(ctx, b.ID)
		if err != nil {
			return false, err
		}
		return activeRole(roles, me, "COHOST") || invited(roles, me), nil
	}
	blocked, err := s.Users.Blocked(ctx, me, []uuid.UUID{b.HostID})
	if err != nil {
		return false, ErrUnavailable
	}
	if blocked[b.HostID] {
		return false, nil
	}
	switch b.Origin {
	case live.OriginPersonal:
		switch b.Audience {
		case live.AudiencePublic:
			return true, nil
		case live.AudienceFollowers:
			f, err := s.Users.Following(ctx, me, []uuid.UUID{b.HostID})
			if err != nil {
				return false, ErrUnavailable
			}
			return f[b.HostID], nil
		case live.AudienceFriends:
			ok, err := s.Users.Friends(ctx, me, b.HostID)
			if err != nil {
				return false, ErrUnavailable
			}
			return ok, nil
		}
	case live.OriginCommunity:
		if b.Audience == live.AudiencePublic {
			pub, err := s.Communities.Public(ctx, []uuid.UUID{*b.CommunityID})
			if err != nil {
				return false, ErrUnavailable
			}
			if pub[*b.CommunityID] {
				return true, nil
			}
		}
		ok, err := s.Communities.Community(ctx, me, *b.CommunityID, nil)
		if err != nil {
			return false, ErrUnavailable
		}
		return ok, nil
	case live.OriginChannel:
		got, err := s.Communities.Channels(ctx, me, []uuid.UUID{*b.ChannelID}, []string{needView})
		if err != nil {
			return false, ErrUnavailable
		}
		d := got[*b.ChannelID]
		return d.Allowed && d.CommunityID == *b.CommunityID, nil
	}
	return false, nil
}

// mayModerate: an active MODERATOR who may still watch the live (not
// removed, not blocked by the host, still in the community or audience).
// Anything else is 404, the live does not exist for them as a moderator.
func (s *Service) mayModerate(ctx context.Context, me uuid.UUID, b live.Broadcast, roles []ports.Role) error {
	if !activeRole(roles, me, "MODERATOR") {
		return ErrNotFound
	}
	ok, err := s.mayWatch(ctx, me, b)
	if err != nil {
		return fail(err)
	}
	if !ok {
		return ErrNotFound
	}
	return nil
}

func activeRole(roles []ports.Role, user uuid.UUID, role string) bool {
	for _, r := range roles {
		if r.UserID == user && r.Role == role && r.State == "ACTIVE" {
			return true
		}
	}
	return false
}

func invited(roles []ports.Role, user uuid.UUID) bool {
	for _, r := range roles {
		if r.UserID == user && r.Role == "COHOST" && r.State == "INVITED" {
			return true
		}
	}
	return false
}

// load returns a broadcast the viewer may see (404 otherwise, never 403).
func (s *Service) load(ctx context.Context, me, id uuid.UUID) (live.Broadcast, error) {
	b, err := s.Store.Get(ctx, id)
	if err != nil {
		return b, fail(err)
	}
	ok, err := s.mayWatch(ctx, me, b)
	if err != nil {
		return b, fail(err)
	}
	if !ok {
		return b, ErrNotFound
	}
	return b, nil
}

// View is a broadcast as the viewer sees it.
type View struct {
	Broadcast live.Broadcast
	Role      string // HOST, COHOST, INVITED or ""
	Roles     []ports.Role
	Viewers   int
	// ThumbAt is when the discovery thumbnail was taken (nil: none yet).
	ThumbAt *time.Time
	// Cohosts on the stage (a count only: who they are stays with the host).
	Cohosts int
}

func (s *Service) view(ctx context.Context, me uuid.UUID, b live.Broadcast) (View, error) {
	v := View{Broadcast: b}
	roles, err := s.Store.Roles(ctx, b.ID)
	if err != nil {
		return v, fail(err)
	}
	switch {
	case b.HostID == me:
		v.Role = "HOST"
	case activeRole(roles, me, "COHOST"):
		v.Role = "COHOST"
	case invited(roles, me):
		v.Role = "INVITED"
	}
	if v.Role == "HOST" {
		v.Roles = roles
	}
	for _, r := range roles {
		if r.Role == "COHOST" && r.State == "ACTIVE" {
			v.Cohosts++
		}
	}
	if live.Watchable(b.State) {
		if at, err := s.Store.ThumbnailAt(ctx, b.ID); err == nil {
			v.ThumbAt = at
		}
	}
	if live.Watchable(b.State) && s.Bus != nil {
		if n, err := s.Bus.Viewers(ctx, b.ID); err == nil {
			v.Viewers = n
		}
	}
	return v, nil
}

// Get returns one broadcast the viewer may see.
func (s *Service) Get(ctx context.Context, p Principal, id uuid.UUID) (View, error) {
	me, err := s.actor(ctx, p)
	if err != nil {
		return View{}, err
	}
	b, err := s.load(ctx, me, id)
	if err != nil {
		return View{}, err
	}
	return s.view(ctx, me, b)
}

// MaxList bounds list reads.
const MaxList = 50

// ListLive: watchable broadcasts the viewer may see; discoverable ones for
// Discover / Home, or one community's.
func (s *Service) ListLive(ctx context.Context, p Principal, community *uuid.UUID, limit int) ([]View, error) {
	me, err := s.actor(ctx, p)
	if err != nil {
		return nil, err
	}
	if limit < 1 || limit > MaxList {
		limit = 20
	}
	bs, err := s.Store.ListLive(ctx, community, community == nil, limit)
	if err != nil {
		return nil, fail(err)
	}
	out := []View{}
	for _, b := range bs {
		ok, err := s.mayWatch(ctx, me, b)
		if err != nil {
			return nil, fail(err)
		}
		if ok {
			v, err := s.view(ctx, me, b)
			if err != nil {
				return nil, err
			}
			out = append(out, v)
		}
	}
	return out, nil
}

// Mine lists the caller's broadcasts (studio).
func (s *Service) Mine(ctx context.Context, p Principal) ([]View, error) {
	me, err := s.actor(ctx, p)
	if err != nil {
		return nil, err
	}
	bs, err := s.Store.ListHost(ctx, me, MaxList)
	if err != nil {
		return nil, fail(err)
	}
	out := make([]View, 0, len(bs))
	for _, b := range bs {
		out = append(out, View{Broadcast: b, Role: "HOST"})
	}
	return out, nil
}

// ---------------------------------------------------------------------------
// Stage, start, end

// JoinStage seats the host or an accepted cohost on the stage (Media Control).
func (s *Service) JoinStage(ctx context.Context, p Principal, id uuid.UUID, displayName string) (ports.StageSeat, error) {
	me, err := s.actor(ctx, p)
	if err != nil {
		return ports.StageSeat{}, err
	}
	b, err := s.load(ctx, me, id)
	if err != nil {
		return ports.StageSeat{}, err
	}
	if live.Terminal(b.State) || b.State == live.StateEnding {
		return ports.StageSeat{}, ErrConflict
	}
	if b.HostID != me {
		roles, err := s.Store.Roles(ctx, id)
		if err != nil {
			return ports.StageSeat{}, fail(err)
		}
		if !activeRole(roles, me, "COHOST") {
			return ports.StageSeat{}, ErrForbidden
		}
	}
	seat, err := s.Stage.Join(ctx, id, me, displayName, uuid.Must(uuid.NewV7()))
	if errors.Is(err, ports.ErrConflict) {
		return ports.StageSeat{}, ErrConflict
	}
	if err != nil {
		return ports.StageSeat{}, ErrUnavailable
	}
	return seat, nil
}

// Start: host only, from DRAFT. The host must already be on the stage; a
// new generation gets a fresh stream key and publish secret, then Egress
// composites the stage into the origin. LIVE comes later, from the watcher,
// only once the manifest viewers use is playable.
func (s *Service) Start(ctx context.Context, p Principal, id uuid.UUID, version int64) (View, error) {
	me, err := s.actor(ctx, p)
	if err != nil {
		return View{}, err
	}
	b, err := s.Store.Get(ctx, id)
	if err != nil || b.HostID != me {
		return View{}, ErrNotFound
	}
	if b.State != live.StateDraft {
		return View{}, ErrConflict
	}
	room, seated, err := s.Stage.Room(ctx, id)
	if err != nil {
		return View{}, ErrUnavailable
	}
	if room == "" || seated == 0 {
		return View{}, ErrNotReady
	}
	key := live.NewStreamKey()
	secret, hash := live.NewPublishSecret()
	b, err = s.Store.StartGeneration(ctx, id, version, key, hash, room, s.MaxConcurrent, s.now())
	if err != nil {
		return View{}, fail(err)
	}
	url := fmt.Sprintf("%s/live/%s?user=enc%d&pass=%s", strings.TrimRight(s.RTMPBase, "/"), key, b.Generation, secret)
	egressID, err := s.Egress.StartComposite(ctx, room, url, "speaker", b.Orientation == "PORTRAIT")
	if err != nil {
		obs.Logf(ctx, "live: egress start %s: %v", id, err)
		_, _, _ = s.Store.Finish(ctx, id, live.StateFailed, "EGRESS_UNAVAILABLE", s.now())
		return View{}, ErrUnavailable
	}
	if err := s.Store.SetEgress(ctx, id, b.Generation, egressID, "STARTING", s.now()); err != nil {
		return View{}, fail(err)
	}
	return s.view(ctx, me, b)
}

// End: the host ends the broadcast (any non-terminal state).
func (s *Service) End(ctx context.Context, p Principal, id uuid.UUID) (View, error) {
	me, err := s.actor(ctx, p)
	if err != nil {
		return View{}, err
	}
	b, err := s.Store.Get(ctx, id)
	if err != nil || b.HostID != me {
		return View{}, ErrNotFound
	}
	to := live.StateEnded
	if b.State == live.StateDraft {
		to = live.StateCancelled
	}
	b, err = s.finish(ctx, b, to, "HOST_ENDED")
	if err != nil {
		return View{}, err
	}
	return s.view(ctx, me, b)
}

// Terminate ends a broadcast for the platform (operator, GL-ADR-068). One
// that is already over answers its state.
func (s *Service) Terminate(ctx context.Context, id uuid.UUID) (live.Broadcast, error) {
	b, err := s.Store.Get(ctx, id)
	if err != nil {
		return live.Broadcast{}, fail(err)
	}
	to := live.StateEnded
	if b.State == live.StateDraft {
		to = live.StateCancelled
	}
	return s.finish(ctx, b, to, "OPS_TERMINATED")
}

// finish stops the composite, closes the stage and tells the live lane.
// Side effects after the commit; each is idempotent.
func (s *Service) finish(ctx context.Context, b live.Broadcast, to, reason string) (live.Broadcast, error) {
	nb, moved, err := s.Store.Finish(ctx, b.ID, to, reason, s.now())
	if err != nil {
		return b, fail(err)
	}
	if !moved {
		return nb, nil
	}
	if b.Generation > 0 {
		if eid, err := s.Store.EgressOf(ctx, b.ID, b.Generation); err == nil && eid != "" {
			if err := s.Egress.Stop(ctx, eid); err != nil {
				obs.Logf(ctx, "live: egress stop %s: %v", b.ID, err)
			}
		}
	}
	if err := s.Stage.Close(ctx, b.ID); err != nil {
		obs.Logf(ctx, "live: stage close %s: %v", b.ID, err)
	}
	if s.Bus != nil {
		_ = s.Bus.Publish(ctx, b.ID, map[string]any{"type": "ended", "reason": reason})
	}
	return nb, nil
}

// ---------------------------------------------------------------------------
// Watcher (ready check, fence, reconcile)

// Tick runs one pass of the watcher: STARTING → LIVE once playable, or
// FAILED after StartTimeout; LIVE / RECONNECTING → ENDED when the composite
// stopped. Safe on several replicas: every move is a guarded UPDATE.
func (s *Service) Tick(ctx context.Context) {
	bs, err := s.Store.Running(ctx, 100)
	if err != nil {
		obs.Logf(ctx, "live: watcher: %v", err)
		return
	}
	now := s.now()
	for _, b := range bs {
		switch b.State {
		case live.StateStarting:
			grant, err := s.grant(b, uuid.Nil, now)
			if err != nil {
				continue
			}
			ok, err := s.Origin.Playable(ctx, b.StreamKey, grant)
			if err == nil && ok {
				if _, moved, err := s.Store.MarkLive(ctx, b.ID, b.Generation, now); err == nil && moved {
					obs.Logf(ctx, "live: %s is LIVE (generation %d)", b.ID, b.Generation)
				}
				continue
			}
			if b.StartedAt != nil && now.Sub(*b.StartedAt) > live.StartTimeout {
				obs.Logf(ctx, "live: %s failed to start: no playable manifest", b.ID)
				_, _ = s.finish(ctx, b, live.StateFailed, "NO_PLAYABLE_MANIFEST")
			}
		case live.StateLive, live.StateReconnecting:
			eid, err := s.Store.EgressOf(ctx, b.ID, b.Generation)
			if err != nil || eid == "" {
				continue
			}
			st, err := s.Egress.Status(ctx, eid)
			if err != nil {
				continue // SFU unreachable: try again next tick
			}
			if st.Ended {
				obs.Logf(ctx, "live: %s encoder stopped (%s)", b.ID, st.Error)
				_, _ = s.finish(ctx, b, live.StateEnded, "ENCODER_STOPPED")
				continue
			}
			if s.Bus != nil {
				if n, err := s.Bus.Viewers(ctx, b.ID); err == nil && n > b.PeakViewers {
					_ = s.Store.BumpPeak(ctx, b.ID, n)
				}
			}
		}
	}
}

// RunWatcher ticks every interval until ctx ends.
func (s *Service) RunWatcher(ctx context.Context, every time.Duration) {
	t := time.NewTicker(every)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			s.Tick(ctx)
		}
	}
}

// ---------------------------------------------------------------------------
// Grants and tickets

type grantClaims struct {
	Typ        string `json:"typ"`
	Broadcast  string `json:"bid"`
	Generation int    `json:"gen"`
	Key        string `json:"key,omitempty"`
	User       string `json:"uid,omitempty"`
	CanChat    bool   `json:"chat,omitempty"`
	Slow       int    `json:"slow,omitempty"`
	// Role on the stage (HOST, COHOST or empty): the live lane shows badges
	// and lets the stage pin messages (GL-ADR-045).
	Role string `json:"role,omitempty"`
	jwt.RegisteredClaims
}

func (s *Service) sign(c grantClaims) (string, error) {
	if len(s.GrantSecret) < 32 {
		return "", ErrUnavailable
	}
	return jwt.NewWithClaims(jwt.SigningMethodHS256, c).SignedString(s.GrantSecret)
}

func (s *Service) parse(tok, typ string) (grantClaims, error) {
	var c grantClaims
	if len(s.GrantSecret) < 32 || tok == "" {
		return c, ErrForbidden
	}
	_, err := jwt.ParseWithClaims(tok, &c, func(t *jwt.Token) (any, error) { return s.GrantSecret, nil },
		jwt.WithValidMethods([]string{"HS256"}), jwt.WithExpirationRequired(), jwt.WithTimeFunc(s.now))
	if err != nil || c.Typ != typ {
		return grantClaims{}, ErrForbidden
	}
	return c, nil
}

func (s *Service) grant(b live.Broadcast, viewer uuid.UUID, now time.Time) (string, error) {
	return s.sign(grantClaims{Typ: "play", Broadcast: b.ID.String(), Generation: b.Generation, Key: b.StreamKey, User: viewer.String(),
		RegisteredClaims: jwt.RegisteredClaims{ExpiresAt: jwt.NewNumericDate(now.Add(live.GrantTTL)), IssuedAt: jwt.NewNumericDate(now)}})
}

// Playback is what a viewer's player needs.
type Playback struct {
	URL       string
	Grant     string
	ExpiresAt time.Time
	// WebRTC is set when the viewer may take the low-latency path (sub-second,
	// straight from the stage SFU); the client falls back to URL + Grant.
	WebRTC *WebRTCSeat
}

// WebRTCSeat is a subscribe-only stage-room admission.
type WebRTCSeat struct{ URL, Token string }

// Playback grants HLS reads of the current generation to a viewer who may watch.
func (s *Service) Playback(ctx context.Context, p Principal, id uuid.UUID) (Playback, error) {
	me, err := s.actor(ctx, p)
	if err != nil {
		return Playback{}, err
	}
	b, err := s.load(ctx, me, id)
	if err != nil {
		return Playback{}, err
	}
	if !live.Watchable(b.State) {
		return Playback{}, ErrConflict
	}
	now := s.now()
	g, err := s.grant(b, me, now)
	if err != nil {
		return Playback{}, err
	}
	// The multivariant master (source + renditions, ABR); the grant rides on
	// every request the player makes.
	pb := Playback{URL: strings.TrimRight(s.HLSBase, "/") + "/live/" + b.StreamKey + "/master.m3u8", Grant: g,
		ExpiresAt: now.Add(live.GrantTTL)}
	pb.WebRTC = s.lowLatency(ctx, b, me)
	return pb, nil
}

// lowLatency hands out a WebRTC viewer seat while the audience is small
// enough for the SFU (approximate lane count < WebRTCMaxViewers). Any
// failure only means LL-HLS: playback never depends on this path.
func (s *Service) lowLatency(ctx context.Context, b live.Broadcast, me uuid.UUID) *WebRTCSeat {
	if s.WebRTCMaxViewers <= 0 || s.Stage == nil || b.State != live.StateLive {
		return nil
	}
	if s.Bus != nil {
		if n, err := s.Bus.Viewers(ctx, b.ID); err != nil || n >= s.WebRTCMaxViewers {
			return nil
		}
	}
	url, token, err := s.Stage.Watch(ctx, b.ID, me)
	if err != nil {
		return nil
	}
	return &WebRTCSeat{URL: url, Token: token}
}

// Ticket admits a viewer to the live lane for one broadcast: chat follows
// the chat mode, bans and timeouts; slow mode rides along.
type Ticket struct {
	Token     string
	ExpiresAt time.Time
	CanChat   bool
}

// LiveTicket issues a short-lived live-lane ticket.
func (s *Service) LiveTicket(ctx context.Context, p Principal, id uuid.UUID) (Ticket, error) {
	me, err := s.actor(ctx, p)
	if err != nil {
		return Ticket{}, err
	}
	b, err := s.load(ctx, me, id)
	if err != nil {
		return Ticket{}, err
	}
	if !live.Watchable(b.State) && b.State != live.StateStarting {
		return Ticket{}, ErrConflict
	}
	now := s.now()
	role := ""
	if b.HostID == me {
		role = "HOST"
	} else if roles, err := s.Store.Roles(ctx, id); err == nil {
		switch {
		case activeRole(roles, me, "COHOST"):
			role = "COHOST"
		case activeRole(roles, me, "MODERATOR"):
			role = "MODERATOR"
		}
	}
	canChat := b.ChatMode != "OFF"
	if canChat {
		banned, err := s.Store.ChatBanned(ctx, id, me, now)
		if err != nil {
			return Ticket{}, fail(err)
		}
		canChat = !banned
	}
	tok, err := s.sign(grantClaims{Typ: "ticket", Broadcast: id.String(), Generation: b.Generation, User: me.String(), CanChat: canChat,
		Slow: b.SlowModeSeconds, Role: role, RegisteredClaims: jwt.RegisteredClaims{ExpiresAt: jwt.NewNumericDate(now.Add(live.TicketTTL)),
			IssuedAt: jwt.NewNumericDate(now)}})
	if err != nil {
		return Ticket{}, err
	}
	return Ticket{Token: tok, ExpiresAt: now.Add(live.TicketTTL), CanChat: canChat}, nil
}

// ---------------------------------------------------------------------------
// Origin authorization (MediaMTX authHTTPAddress)

// OriginRequest is MediaMTX's auth callback body.
type OriginRequest struct {
	User, Password, Action, Path, Protocol, Query, IP string
}

// AuthorizeOrigin answers MediaMTX for every publish and read: a publish
// must be the encoder of the current generation (path + secret); a read must
// carry an unexpired playback grant for this path and generation. Anything
// else, or a broadcast that is not running, is refused (fail closed).
func (s *Service) AuthorizeOrigin(ctx context.Context, r OriginRequest) bool {
	key, rendition, ok := splitPath(r.Path)
	if !ok {
		return false
	}
	b, err := s.Store.GetByStreamKey(ctx, key)
	if err != nil {
		return false
	}
	running := b.State == live.StateStarting || live.Watchable(b.State)
	switch r.Action {
	case "publish":
		if !running {
			return false
		}
		if rendition != "" {
			// Renditions come only from the origin's own encoder (loopback).
			return internalIP(r.IP)
		}
		return r.User == fmt.Sprintf("enc%d", b.Generation) && live.SecretMatches(r.Password, b.PublishSecretHash)
	case "read", "playback":
		if !running {
			return false
		}
		if rendition == "" && internalIP(r.IP) && r.Protocol == "rtmp" {
			return true // the origin's encoder reads the source to make the renditions
		}
		grant := queryValue(r.Query, "grant")
		if grant == "" {
			grant = r.Password // players may send it as a password / token instead
		}
		c, err := s.parse(grant, "play")
		if err != nil || c.Broadcast != b.ID.String() || c.Key != key || c.Generation != b.Generation {
			return false
		}
		// A removed viewer's grant stops working at once (cached per broadcast).
		viewer, err := uuid.Parse(c.User)
		if err != nil {
			return false
		}
		banned, err := s.watchBanned(ctx, b.ID, viewer)
		return err == nil && !banned
	}
	return false
}

func queryValue(raw, name string) string {
	q, err := url.ParseQuery(strings.TrimPrefix(raw, "?"))
	if err != nil {
		return ""
	}
	return q.Get(name)
}

// ---------------------------------------------------------------------------
// Cohosts and moderation

// InviteCohost: the host invites someone to the stage (at most MaxStage-1 cohosts).
func (s *Service) InviteCohost(ctx context.Context, p Principal, id, user uuid.UUID) error {
	me, err := s.actor(ctx, p)
	if err != nil {
		return err
	}
	b, err := s.Store.Get(ctx, id)
	if err != nil || b.HostID != me {
		return ErrNotFound
	}
	if live.Terminal(b.State) || user == me || user == uuid.Nil {
		return ErrInvalid
	}
	blocked, err := s.Users.Blocked(ctx, me, []uuid.UUID{user})
	if err != nil {
		return ErrUnavailable
	}
	if blocked[user] {
		return ErrForbidden
	}
	roles, err := s.Store.Roles(ctx, id)
	if err != nil {
		return fail(err)
	}
	n := 0
	for _, r := range roles {
		if r.Role == "COHOST" && (r.State == "ACTIVE" || r.State == "INVITED") && r.UserID != user {
			n++
		}
	}
	if n >= live.MaxStage-1 {
		return ErrConflict
	}
	return fail(s.Store.SetRole(ctx, id, user, "COHOST", "INVITED", me, s.now()))
}

// RespondCohost: the invitee accepts or declines.
func (s *Service) RespondCohost(ctx context.Context, p Principal, id uuid.UUID, accept bool) error {
	me, err := s.actor(ctx, p)
	if err != nil {
		return err
	}
	roles, err := s.Store.Roles(ctx, id)
	if err != nil {
		return fail(err)
	}
	if !invited(roles, me) {
		return ErrNotFound
	}
	state := "DECLINED"
	if accept {
		state = "ACTIVE"
	}
	var by uuid.UUID
	for _, r := range roles {
		if r.UserID == me && r.Role == "COHOST" {
			by = r.GrantedBy
		}
	}
	return fail(s.Store.SetRole(ctx, id, me, "COHOST", state, by, s.now()))
}

// ModerationState is what the host's (or a moderator's) panel shows.
type ModerationState struct {
	SlowModeSeconds int
	GiftsEnabled    bool
	GiftsAllowed    bool
	Moderators      []uuid.UUID
	Restrictions    []ports.Restriction
}

// Moderation returns the live's settings, its moderators and the viewers who
// are banned from chat, timed out or removed (host and moderators only).
func (s *Service) Moderation(ctx context.Context, p Principal, id uuid.UUID) (ModerationState, error) {
	me, err := s.actor(ctx, p)
	if err != nil {
		return ModerationState{}, err
	}
	b, err := s.Store.Get(ctx, id)
	if err != nil {
		return ModerationState{}, ErrNotFound
	}
	roles, err := s.Store.Roles(ctx, id)
	if err != nil {
		return ModerationState{}, fail(err)
	}
	if b.HostID != me {
		if err := s.mayModerate(ctx, me, b, roles); err != nil {
			return ModerationState{}, err
		}
	}
	st := ModerationState{SlowModeSeconds: b.SlowModeSeconds, GiftsEnabled: b.GiftsEnabled, GiftsAllowed: live.GiftsAllowed(b.Orientation)}
	for _, r := range roles {
		if r.Role == "MODERATOR" && r.State == "ACTIVE" {
			st.Moderators = append(st.Moderators, r.UserID)
		}
	}
	if st.Restrictions, err = s.Store.Restrictions(ctx, id, s.now()); err != nil {
		return st, fail(err)
	}
	return st, nil
}

// MaxModerators bounds the moderators of one broadcast.
const MaxModerators = 20

// SetModerator lets the host make a viewer a moderator of the live (or stop
// it). A moderator bans, times out, removes, pins and deletes messages; the
// lane applies the change to their open sockets at once.
func (s *Service) SetModerator(ctx context.Context, p Principal, id, user uuid.UUID, active bool) error {
	me, err := s.actor(ctx, p)
	if err != nil {
		return err
	}
	b, err := s.Store.Get(ctx, id)
	if err != nil || b.HostID != me {
		return ErrNotFound
	}
	if user == uuid.Nil || user == b.HostID {
		return ErrInvalid
	}
	state := "REMOVED"
	if active {
		roles, err := s.Store.Roles(ctx, id)
		if err != nil {
			return fail(err)
		}
		n := 0
		for _, r := range roles {
			if r.Role == "MODERATOR" && r.State == "ACTIVE" && r.UserID != user {
				n++
			}
		}
		if n >= MaxModerators {
			return fmt.Errorf("%w: at most %d moderators", ErrInvalid, MaxModerators)
		}
		state = "ACTIVE"
	}
	if err := s.Store.SetRole(ctx, id, user, "MODERATOR", state, me, s.now()); err != nil {
		return fail(err)
	}
	if s.Bus != nil {
		_ = s.Bus.Publish(ctx, id, map[string]any{"type": "moderation", "action": "MODERATOR", "user_id": user, "active": active})
	}
	return nil
}

// ModerateInput is a host action on the live chat or settings.
type ModerateInput struct {
	Principal
	ID       uuid.UUID
	Action   string // BAN_CHAT, UNBAN_CHAT, TIMEOUT_CHAT, BAN_WATCH, UNBAN_WATCH, SLOW_MODE, DISABLE_GIFTS, ENABLE_GIFTS
	Target   uuid.UUID
	Seconds  int
	Duration time.Duration
}

// Moderate: host (or an active MODERATOR) acts; the live lane is told at once.
func (s *Service) Moderate(ctx context.Context, in ModerateInput) error {
	me, err := s.actor(ctx, in.Principal)
	if err != nil {
		return err
	}
	b, err := s.Store.Get(ctx, in.ID)
	if err != nil {
		return ErrNotFound
	}
	if b.HostID != me {
		roles, err := s.Store.Roles(ctx, in.ID)
		if err != nil {
			return fail(err)
		}
		if err := s.mayModerate(ctx, me, b, roles); err != nil {
			return err
		}
		// A moderator acts on viewers, not on the live's staff: cohosts and
		// other moderators answer to the host only.
		if in.Target != uuid.Nil && (activeRole(roles, in.Target, "MODERATOR") || activeRole(roles, in.Target, "COHOST")) {
			return ErrForbidden
		}
	}
	now := s.now()
	frame := map[string]any{"type": "moderation", "action": in.Action}
	switch in.Action {
	case "BAN_CHAT", "UNBAN_CHAT", "TIMEOUT_CHAT":
		if in.Target == uuid.Nil || in.Target == b.HostID {
			return ErrInvalid
		}
		var until *time.Time
		if in.Action == "TIMEOUT_CHAT" {
			if in.Duration < time.Minute || in.Duration > 24*time.Hour {
				return ErrInvalid
			}
			u := now.Add(in.Duration)
			until = &u
			frame["until"] = u
		}
		if err := s.Store.Moderate(ctx, in.ID, me, in.Target, in.Action, until, now); err != nil {
			return fail(err)
		}
		frame["user_id"] = in.Target
	case "BAN_WATCH", "UNBAN_WATCH":
		// Removing a viewer: no new grant / ticket / seat (mayWatch), HLS reads
		// refused (AuthorizeOrigin), WebRTC connections dropped now, the lane
		// closes the viewer's sockets on the frame below.
		if in.Target == uuid.Nil || in.Target == b.HostID {
			return ErrInvalid
		}
		if err := s.Store.Moderate(ctx, in.ID, me, in.Target, in.Action, nil, now); err != nil {
			return fail(err)
		}
		s.bans.forget(in.ID)
		if in.Action == "BAN_WATCH" && s.Stage != nil {
			if err := s.Stage.Kick(ctx, in.ID, in.Target); err != nil {
				obs.Logf(ctx, "live: kick %s from %s: %v", in.Target, in.ID, err)
			}
		}
		frame["user_id"] = in.Target
	case "SLOW_MODE":
		if in.Seconds < 0 || in.Seconds > 300 {
			return ErrInvalid
		}
		if _, err := s.Store.SetSlowMode(ctx, in.ID, me, in.Seconds, now); err != nil {
			return fail(err)
		}
		frame["seconds"] = in.Seconds
	case "DISABLE_GIFTS", "ENABLE_GIFTS":
		if in.Action == "ENABLE_GIFTS" && !live.GiftsAllowed(b.Orientation) {
			return fmt.Errorf("%w: gifts are for vertical lives only", ErrInvalid)
		}
		if _, err := s.Store.SetGifts(ctx, in.ID, me, in.Action == "ENABLE_GIFTS", now); err != nil {
			return fail(err)
		}
	default:
		return ErrInvalid
	}
	if s.Bus != nil {
		_ = s.Bus.Publish(ctx, in.ID, frame)
	}
	return nil
}

// GiftPolicy is what Commerce asks before a gift: may this sender gift now?
type GiftPolicy struct {
	Live, GiftsEnabled, MayWatch bool
	Generation                   int
	HostID                       uuid.UUID
}

// GiftPolicyFor is the internal read Commerce makes (outside its transaction).
func (s *Service) GiftPolicyFor(ctx context.Context, id, sender uuid.UUID) (GiftPolicy, error) {
	b, err := s.Store.Get(ctx, id)
	if err != nil {
		return GiftPolicy{}, fail(err)
	}
	ok, err := s.mayWatch(ctx, sender, b)
	if err != nil {
		return GiftPolicy{}, fail(err)
	}
	return GiftPolicy{Live: live.Watchable(b.State), GiftsEnabled: b.GiftsOn(), MayWatch: ok, HostID: b.HostID, Generation: b.Generation}, nil
}

// Share channels a client may report.
var shareChannels = map[string]bool{"COPY_LINK": true, "NATIVE": true}

// Share records that the caller shared a broadcast they may watch (invite a
// friend) and returns the new share total. Drafts and ended broadcasts are
// not shareable; a stranger gets 404 like every other read.
func (s *Service) Share(ctx context.Context, p Principal, id uuid.UUID, channel string) (int64, error) {
	me, err := s.actor(ctx, p)
	if err != nil {
		return 0, err
	}
	if !shareChannels[channel] {
		return 0, fmt.Errorf("%w: unknown share channel", ErrInvalid)
	}
	b, err := s.load(ctx, me, id)
	if err != nil {
		return 0, err
	}
	if !live.Watchable(b.State) {
		return 0, ErrConflict
	}
	n, err := s.Store.RecordShare(ctx, id, me, channel, s.now())
	return n, fail(err)
}

// ---------------------------------------------------------------------------
// Discovery thumbnails (GL-ADR-044)

// Snap refreshes the thumbnails of live broadcasts: a replica claims one
// broadcast (stale claim only), grabs a frame through the grant-checked
// origin and stores it. One grab at a time per replica bounds the CPU.
func (s *Service) Snap(ctx context.Context) {
	if s.Snapshots == nil {
		return
	}
	bs, err := s.Store.Running(ctx, 100)
	if err != nil {
		return
	}
	for _, b := range bs {
		if b.State != live.StateLive || ctx.Err() != nil {
			continue
		}
		now := s.now()
		ok, err := s.Store.ClaimThumbnail(ctx, b.ID, b.Generation, live.ThumbnailEvery, now)
		if err != nil || !ok {
			continue
		}
		grant, err := s.grant(b, uuid.Nil, now)
		if err != nil {
			continue
		}
		img, err := s.Snapshots.Frame(ctx, b.StreamKey, grant)
		if err != nil {
			obs.Logf(ctx, "live: thumbnail %s: %v", b.ID, err)
			continue
		}
		if err := s.Store.SaveThumbnail(ctx, b.ID, b.Generation, img, s.now()); err != nil {
			obs.Logf(ctx, "live: thumbnail %s: save: %v", b.ID, err)
		}
	}
}

// Thumbnail returns a watchable broadcast's latest thumbnail, to viewers
// who may watch it (same rule as the broadcast itself; others get not found).
func (s *Service) Thumbnail(ctx context.Context, p Principal, id uuid.UUID) ([]byte, time.Time, error) {
	me, err := s.actor(ctx, p)
	if err != nil {
		return nil, time.Time{}, err
	}
	b, err := s.load(ctx, me, id)
	if err != nil {
		return nil, time.Time{}, err
	}
	if !live.Watchable(b.State) {
		return nil, time.Time{}, ErrNotFound
	}
	img, at, err := s.Store.Thumbnail(ctx, id)
	if err != nil {
		return nil, time.Time{}, fail(err)
	}
	return img, at, nil
}
