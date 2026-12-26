package unit_test

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"

	app "github.com/devcldkai229/glitch/services/broadcast/internal/application/live"
	"github.com/devcldkai229/glitch/services/broadcast/internal/domain/live"
	"github.com/devcldkai229/glitch/services/broadcast/internal/ports"
)

// ---- fakes -----------------------------------------------------------------

type memStore struct {
	ports.Store
	mu     sync.Mutex
	b      map[uuid.UUID]live.Broadcast
	roles  map[uuid.UUID][]ports.Role
	egress map[string]string
	bans   map[[2]uuid.UUID]bool
	// removed viewers (BAN_WATCH) per broadcast
	removed map[uuid.UUID]map[uuid.UUID]bool
	events  []string
	thumbs  map[uuid.UUID]memThumb
}

type memThumb struct {
	img       []byte
	at        *time.Time
	claimedAt time.Time
}

func (m *memStore) ClaimThumbnail(_ context.Context, id uuid.UUID, _ int, every time.Duration, now time.Time) (bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.thumbs == nil {
		m.thumbs = map[uuid.UUID]memThumb{}
	}
	t, ok := m.thumbs[id]
	if ok && !t.claimedAt.Before(now.Add(-every)) {
		return false, nil
	}
	t.claimedAt = now
	m.thumbs[id] = t
	return true, nil
}

func (m *memStore) SaveThumbnail(_ context.Context, id uuid.UUID, _ int, jpeg []byte, now time.Time) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	t := m.thumbs[id]
	t.img, t.at = jpeg, &now
	m.thumbs[id] = t
	return nil
}

func (m *memStore) ThumbnailAt(_ context.Context, id uuid.UUID) (*time.Time, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.thumbs[id].at, nil
}

func (m *memStore) Thumbnail(_ context.Context, id uuid.UUID) ([]byte, time.Time, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	t, ok := m.thumbs[id]
	if !ok || t.at == nil {
		return nil, time.Time{}, ports.ErrNotFound
	}
	return t.img, *t.at, nil
}

type fakeSnaps struct {
	mu    sync.Mutex
	grabs int
}

func (f *fakeSnaps) Frame(_ context.Context, key, grant string) ([]byte, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if key == "" || grant == "" {
		return nil, errors.New("no key or grant")
	}
	f.grabs++
	return []byte{0xFF, 0xD8, 0xFF, 0xD9}, nil
}

func newStore() *memStore {
	return &memStore{b: map[uuid.UUID]live.Broadcast{}, roles: map[uuid.UUID][]ports.Role{}, egress: map[string]string{},
		bans: map[[2]uuid.UUID]bool{}, removed: map[uuid.UUID]map[uuid.UUID]bool{}}
}
func (m *memStore) Moderate(_ context.Context, id, _, target uuid.UUID, action string, _ *time.Time, _ time.Time) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	switch action {
	case "BAN_WATCH", "UNBAN_WATCH":
		if m.removed[id] == nil {
			m.removed[id] = map[uuid.UUID]bool{}
		}
		m.removed[id][target] = action == "BAN_WATCH"
	case "BAN_CHAT":
		m.bans[[2]uuid.UUID{id, target}] = true
	}
	return nil
}
func (m *memStore) WatchBans(_ context.Context, id uuid.UUID) ([]uuid.UUID, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	var out []uuid.UUID
	for u, on := range m.removed[id] {
		if on {
			out = append(out, u)
		}
	}
	return out, nil
}
func (m *memStore) Create(_ context.Context, b live.Broadcast) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.b[b.ID] = b
	m.roles[b.ID] = []ports.Role{{UserID: b.HostID, Role: "HOST", State: "ACTIVE"}}
	return nil
}
func (m *memStore) Get(_ context.Context, id uuid.UUID) (live.Broadcast, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	b, ok := m.b[id]
	if !ok {
		return b, ports.ErrNotFound
	}
	return b, nil
}
func (m *memStore) SetGifts(_ context.Context, id, _ uuid.UUID, on bool, _ time.Time) (live.Broadcast, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	b, ok := m.b[id]
	if !ok {
		return b, ports.ErrNotFound
	}
	b.GiftsEnabled = on
	m.b[id] = b
	return b, nil
}
func (m *memStore) GetByStreamKey(_ context.Context, key string) (live.Broadcast, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, b := range m.b {
		if b.StreamKey == key {
			return b, nil
		}
	}
	return live.Broadcast{}, ports.ErrNotFound
}
func (m *memStore) StartGeneration(_ context.Context, id uuid.UUID, version int64, key string, hash []byte, room string, _ int, now time.Time) (live.Broadcast, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	b := m.b[id]
	if b.Version != version || b.State != live.StateDraft {
		return b, ports.ErrConflict
	}
	for _, o := range m.b {
		if o.HostID == b.HostID && live.Active(o.State) {
			return b, ports.ErrHostBusy
		}
	}
	b.State, b.Generation, b.StreamKey, b.PublishSecretHash, b.StageRoom, b.StartedAt = live.StateStarting, b.Generation+1, key, hash, &room, &now
	b.Version++
	m.b[id] = b
	return b, nil
}
func (m *memStore) SetEgress(_ context.Context, id uuid.UUID, gen int, eid, _ string, _ time.Time) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.egress[fmt.Sprint(id, gen)] = eid
	return nil
}
func (m *memStore) EgressOf(_ context.Context, id uuid.UUID, gen int) (string, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.egress[fmt.Sprint(id, gen)], nil
}
func (m *memStore) MarkLive(_ context.Context, id uuid.UUID, gen int, now time.Time) (live.Broadcast, bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	b := m.b[id]
	if b.Generation != gen || (b.State != live.StateStarting && b.State != live.StateReconnecting) {
		return b, false, nil
	}
	b.State, b.LiveAt = live.StateLive, &now
	m.b[id] = b
	m.events = append(m.events, "started")
	return b, true, nil
}
func (m *memStore) Finish(_ context.Context, id uuid.UUID, to, reason string, now time.Time) (live.Broadcast, bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	b := m.b[id]
	if live.Terminal(b.State) {
		return b, false, nil
	}
	b.State, b.EndReason, b.EndedAt = to, &reason, &now
	m.b[id] = b
	m.events = append(m.events, "ended:"+reason)
	return b, true, nil
}
func (m *memStore) Running(context.Context, int) ([]live.Broadcast, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	var out []live.Broadcast
	for _, b := range m.b {
		if b.State == live.StateStarting || live.Watchable(b.State) {
			out = append(out, b)
		}
	}
	return out, nil
}
func (m *memStore) Roles(_ context.Context, id uuid.UUID) ([]ports.Role, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	return append([]ports.Role(nil), m.roles[id]...), nil
}
func (m *memStore) SetRole(_ context.Context, id, user uuid.UUID, role, state string, by uuid.UUID, _ time.Time) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	for i, r := range m.roles[id] {
		if r.UserID == user && r.Role == role {
			m.roles[id][i].State = state
			return nil
		}
	}
	m.roles[id] = append(m.roles[id], ports.Role{UserID: user, Role: role, State: state, GrantedBy: by})
	return nil
}
func (m *memStore) ChatBanned(_ context.Context, id, user uuid.UUID, _ time.Time) (bool, error) {
	return m.bans[[2]uuid.UUID{id, user}], nil
}
func (m *memStore) BumpPeak(context.Context, uuid.UUID, int) error { return nil }

type users struct {
	ids       map[string]uuid.UUID
	blocked   map[[2]uuid.UUID]bool
	following map[[2]uuid.UUID]bool
}

func (u *users) Resolve(_ context.Context, _, sub string) (uuid.UUID, error) {
	if id, ok := u.ids[sub]; ok {
		return id, nil
	}
	return uuid.Nil, ports.ErrInactive
}
func (u *users) Blocked(_ context.Context, a uuid.UUID, us []uuid.UUID) (map[uuid.UUID]bool, error) {
	out := map[uuid.UUID]bool{}
	for _, x := range us {
		out[x] = u.blocked[[2]uuid.UUID{a, x}] || u.blocked[[2]uuid.UUID{x, a}]
	}
	return out, nil
}
func (u *users) Following(_ context.Context, v uuid.UUID, as []uuid.UUID) (map[uuid.UUID]bool, error) {
	out := map[uuid.UUID]bool{}
	for _, a := range as {
		out[a] = u.following[[2]uuid.UUID{v, a}]
	}
	return out, nil
}
func (u *users) Friends(context.Context, uuid.UUID, uuid.UUID) (bool, error) { return false, nil }

type communities struct {
	start   map[uuid.UUID]bool // user may START_LIVE (any channel / community)
	channel map[uuid.UUID]uuid.UUID
}

func (c *communities) Channels(_ context.Context, user uuid.UUID, chs []uuid.UUID, need []string) (map[uuid.UUID]ports.ChannelDecision, error) {
	out := map[uuid.UUID]ports.ChannelDecision{}
	for _, ch := range chs {
		ok := true
		for _, n := range need {
			if n == "START_LIVE" && !c.start[user] {
				ok = false
			}
		}
		out[ch] = ports.ChannelDecision{Allowed: ok, CommunityID: c.channel[ch]}
	}
	return out, nil
}
func (c *communities) Community(_ context.Context, user, _ uuid.UUID, need []string) (bool, error) {
	if len(need) == 0 {
		return c.start[user], nil
	}
	return c.start[user], nil
}
func (c *communities) Public(_ context.Context, ids []uuid.UUID) (map[uuid.UUID]bool, error) {
	out := map[uuid.UUID]bool{}
	for _, id := range ids {
		out[id] = true
	}
	return out, nil
}

type stage struct {
	mu     sync.Mutex
	seated map[uuid.UUID]int
	closed []uuid.UUID
	kicked [][2]uuid.UUID
}

func (s *stage) Kick(_ context.Context, b, u uuid.UUID) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.kicked = append(s.kicked, [2]uuid.UUID{b, u})
	return nil
}

func (s *stage) Join(_ context.Context, b, _ uuid.UUID, _ string, _ uuid.UUID) (ports.StageSeat, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.seated[b]++
	return ports.StageSeat{Token: "t", URL: "ws://rtc", Room: "room-" + b.String()}, nil
}
func (s *stage) Room(_ context.Context, b uuid.UUID) (string, int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.seated[b] == 0 {
		return "", 0, nil
	}
	return "room-" + b.String(), s.seated[b], nil
}

// Watch hands a viewer token while the stage is open (WebRTC low-latency path).
func (s *stage) Watch(_ context.Context, b, _ uuid.UUID) (string, string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.seated[b] == 0 {
		return "", "", ports.ErrNotFound
	}
	return "ws://rtc.localhost", "viewer-token", nil
}

func (s *stage) Close(_ context.Context, b uuid.UUID) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.closed = append(s.closed, b)
	s.seated[b] = 0
	return nil
}

type egress struct {
	mu      sync.Mutex
	started []string
	stopped []string
	ended   bool
	fail    bool
}

func (e *egress) StartComposite(_ context.Context, room, url, _ string, _ bool) (string, error) {
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.fail {
		return "", ports.ErrUnavailable
	}
	e.started = append(e.started, url)
	return "EG_1", nil
}
func (e *egress) Stop(_ context.Context, id string) error {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.stopped = append(e.stopped, id)
	return nil
}
func (e *egress) Status(context.Context, string) (ports.EgressStatus, error) {
	return ports.EgressStatus{Active: !e.ended, Ended: e.ended}, nil
}

type origin struct {
	playable  bool
	playlists map[string]string // path -> body (master builder)
}

func (o *origin) Playable(context.Context, string, string) (bool, error) { return o.playable, nil }
func (o *origin) Playlist(_ context.Context, path, _ string) (string, int, error) {
	if b, ok := o.playlists[path]; ok {
		return b, 200, nil
	}
	return "", 404, nil
}

type world struct {
	svc                         *app.Service
	store                       *memStore
	users                       *users
	comm                        *communities
	stage                       *stage
	egress                      *egress
	origin                      *origin
	host, viewer, cid, ch, room uuid.UUID
	clock                       time.Time
}

var secret = []byte("0123456789abcdef0123456789abcdef!")

func newWorld() *world {
	id := func() uuid.UUID { return uuid.Must(uuid.NewV7()) }
	w := &world{store: newStore(), host: id(), viewer: id(), cid: id(), ch: id(), clock: time.Now().UTC()}
	w.users = &users{ids: map[string]uuid.UUID{"host": w.host, "viewer": w.viewer}, blocked: map[[2]uuid.UUID]bool{}, following: map[[2]uuid.UUID]bool{}}
	w.comm = &communities{start: map[uuid.UUID]bool{w.host: true}, channel: map[uuid.UUID]uuid.UUID{w.ch: w.cid}}
	w.stage = &stage{seated: map[uuid.UUID]int{}}
	w.egress = &egress{}
	w.origin = &origin{}
	w.svc = &app.Service{Store: w.store, Users: w.users, Communities: w.comm, Stage: w.stage, Egress: w.egress, Origin: w.origin,
		GrantSecret: secret, RTMPBase: "rtmp://mediamtx:1935", HLSBase: "http://hls.localhost", Now: func() time.Time { return w.clock }}
	return w
}

func as(sub string) app.Principal { return app.Principal{Issuer: "i", Subject: sub} }

func (w *world) personal(t *testing.T, audience string) app.View {
	t.Helper()
	v, err := w.svc.Create(context.Background(), app.CreateInput{Principal: as("host"), Origin: live.OriginPersonal, Title: "Demo", Audience: audience})
	if err != nil {
		t.Fatal(err)
	}
	return v
}

// ---- tests -----------------------------------------------------------------

func TestLifecycleRules(t *testing.T) {
	t.Parallel()
	cases := []struct {
		from, to string
		ok       bool
	}{
		{live.StateDraft, live.StateStarting, true}, {live.StateDraft, live.StateLive, false},
		{live.StateStarting, live.StateLive, true}, {live.StateLive, live.StateReconnecting, true},
		{live.StateReconnecting, live.StateLive, true}, {live.StateLive, live.StateEnding, true},
		{live.StateEnded, live.StateLive, false}, {live.StateFailed, live.StateStarting, false},
	}
	for _, c := range cases {
		if live.CanTransition(c.from, c.to) != c.ok {
			t.Fatalf("%s → %s", c.from, c.to)
		}
	}
	secret, hash := live.NewPublishSecret()
	if !live.SecretMatches(secret, hash) || live.SecretMatches(secret+"x", hash) || live.SecretMatches("", hash) {
		t.Fatal("publish secret check")
	}
	if k := live.NewStreamKey(); len(k) < 16 || strings.ContainsAny(k, "/+=") {
		t.Fatalf("stream key %q must fit the origin path regex", k)
	}
}

func TestCreateNeedsStartLive(t *testing.T) {
	t.Parallel()
	w := newWorld()
	ctx := context.Background()
	if _, err := w.svc.Create(ctx, app.CreateInput{Principal: as("viewer"), Origin: live.OriginChannel, ChannelID: &w.ch, Title: "x",
		Audience: live.AudienceChannel}); !errors.Is(err, app.ErrForbidden) {
		t.Fatalf("no START_LIVE: %v", err)
	}
	v, err := w.svc.Create(ctx, app.CreateInput{Principal: as("host"), Origin: live.OriginChannel, ChannelID: &w.ch, Title: "x",
		Audience: live.AudienceChannel})
	if err != nil || *v.Broadcast.CommunityID != w.cid {
		t.Fatalf("server resolves the channel's community: %v", err)
	}
	other := uuid.Must(uuid.NewV7())
	if _, err := w.svc.Create(ctx, app.CreateInput{Principal: as("host"), Origin: live.OriginChannel, ChannelID: &w.ch, CommunityID: &other,
		Title: "x", Audience: live.AudienceChannel}); !errors.Is(err, app.ErrInvalid) {
		t.Fatalf("client ancestry must match: %v", err)
	}
	if _, err := w.svc.Create(ctx, app.CreateInput{Principal: as("host"), Origin: live.OriginPersonal, Title: "x", Audience: live.AudienceMembers}); !errors.Is(err, app.ErrInvalid) {
		t.Fatalf("personal broadcast cannot be MEMBERS: %v", err)
	}
	if _, err := w.svc.Create(ctx, app.CreateInput{Principal: as("host"), Origin: live.OriginPersonal, Title: " ", Audience: live.AudiencePublic}); !errors.Is(err, app.ErrInvalid) {
		t.Fatalf("empty title: %v", err)
	}
}

func TestStartWatchEnd(t *testing.T) {
	t.Parallel()
	w := newWorld()
	ctx := context.Background()
	v := w.personal(t, live.AudienceFollowers)
	id := v.Broadcast.ID

	// Nobody but the host sees a draft; Start needs the host on the stage.
	if _, err := w.svc.Get(ctx, as("viewer"), id); !errors.Is(err, app.ErrNotFound) {
		t.Fatalf("draft hidden: %v", err)
	}
	if _, err := w.svc.Start(ctx, as("host"), id, v.Broadcast.Version); !errors.Is(err, app.ErrNotReady) {
		t.Fatalf("empty stage: %v", err)
	}
	if _, err := w.svc.JoinStage(ctx, as("viewer"), id, "v"); !errors.Is(err, app.ErrNotFound) {
		t.Fatalf("a viewer cannot take a stage seat: %v", err)
	}
	if _, err := w.svc.JoinStage(ctx, as("host"), id, "h"); err != nil {
		t.Fatal(err)
	}
	if _, err := w.svc.Start(ctx, as("viewer"), id, v.Broadcast.Version); !errors.Is(err, app.ErrNotFound) {
		t.Fatalf("only the host starts: %v", err)
	}
	started, err := w.svc.Start(ctx, as("host"), id, v.Broadcast.Version)
	if err != nil || started.Broadcast.State != live.StateStarting || started.Broadcast.Generation != 1 {
		t.Fatalf("start: %v %+v", err, started.Broadcast.State)
	}
	if !strings.HasPrefix(w.egress.started[0], "rtmp://mediamtx:1935/live/"+started.Broadcast.StreamKey+"?user=enc1&pass=") {
		t.Fatalf("egress pushes to the generation's path: %s", w.egress.started[0])
	}
	// Not LIVE until the manifest is playable.
	w.svc.Tick(ctx)
	if b, _ := w.store.Get(ctx, id); b.State != live.StateStarting {
		t.Fatal("stays STARTING while the origin has nothing")
	}
	if _, err := w.svc.Playback(ctx, as("host"), id); !errors.Is(err, app.ErrConflict) {
		t.Fatalf("no playback before LIVE: %v", err)
	}
	w.origin.playable = true
	w.svc.Tick(ctx)
	if b, _ := w.store.Get(ctx, id); b.State != live.StateLive {
		t.Fatal("LIVE once playable")
	}
	// FOLLOWERS: a stranger may not watch; a follower may; a block wins.
	if _, err := w.svc.Playback(ctx, as("viewer"), id); !errors.Is(err, app.ErrNotFound) {
		t.Fatalf("stranger: %v", err)
	}
	w.users.following[[2]uuid.UUID{w.viewer, w.host}] = true
	pb, err := w.svc.Playback(ctx, as("viewer"), id)
	if err != nil || !strings.HasSuffix(pb.URL, "/master.m3u8") || pb.Grant == "" {
		t.Fatalf("follower playback: %v", err)
	}
	if pb.WebRTC != nil {
		t.Fatal("the low-latency path is off unless configured")
	}
	// Low-latency path on: a WebRTC viewer seat rides along with the HLS grant.
	w.svc.WebRTCMaxViewers = 100
	if pb, err = w.svc.Playback(ctx, as("viewer"), id); err != nil || pb.WebRTC == nil || pb.WebRTC.Token == "" || pb.Grant == "" {
		t.Fatalf("webrtc seat: %+v %v", pb.WebRTC, err)
	}
	w.svc.WebRTCMaxViewers = 0
	w.users.blocked[[2]uuid.UUID{w.host, w.viewer}] = true
	if _, err := w.svc.LiveTicket(ctx, as("viewer"), id); !errors.Is(err, app.ErrNotFound) {
		t.Fatalf("blocked viewer: %v", err)
	}
	delete(w.users.blocked, [2]uuid.UUID{w.host, w.viewer})

	// The encoder dies → ENDED, composite stopped, stage closed.
	w.egress.ended = true
	w.svc.Tick(ctx)
	b, _ := w.store.Get(ctx, id)
	if b.State != live.StateEnded || *b.EndReason != "ENCODER_STOPPED" || len(w.egress.stopped) != 1 || len(w.stage.closed) != 1 {
		t.Fatalf("encoder stop: %s %v %v", b.State, w.egress.stopped, w.stage.closed)
	}
	if _, err := w.svc.End(ctx, as("host"), id); err != nil {
		t.Fatalf("ending an ended broadcast is a no-op: %v", err)
	}
	if got := strings.Join(w.store.events, ","); got != "started,ended:ENCODER_STOPPED" {
		t.Fatalf("events once each: %s", got)
	}
}

func TestStartTimeoutFails(t *testing.T) {
	t.Parallel()
	w := newWorld()
	ctx := context.Background()
	v := w.personal(t, live.AudiencePublic)
	_, _ = w.svc.JoinStage(ctx, as("host"), v.Broadcast.ID, "h")
	if _, err := w.svc.Start(ctx, as("host"), v.Broadcast.ID, v.Broadcast.Version); err != nil {
		t.Fatal(err)
	}
	w.clock = w.clock.Add(live.StartTimeout + time.Second)
	w.svc.Tick(ctx)
	if b, _ := w.store.Get(ctx, v.Broadcast.ID); b.State != live.StateFailed || *b.EndReason != "NO_PLAYABLE_MANIFEST" {
		t.Fatalf("timeout: %s", b.State)
	}
	// Egress down at start → FAILED at once, not stuck in STARTING.
	w2 := newWorld()
	w2.egress.fail = true
	v2 := w2.personal(t, live.AudiencePublic)
	_, _ = w2.svc.JoinStage(ctx, as("host"), v2.Broadcast.ID, "h")
	if _, err := w2.svc.Start(ctx, as("host"), v2.Broadcast.ID, v2.Broadcast.Version); !errors.Is(err, app.ErrUnavailable) {
		t.Fatalf("egress down: %v", err)
	}
	if b, _ := w2.store.Get(ctx, v2.Broadcast.ID); b.State != live.StateFailed {
		t.Fatalf("egress down → FAILED: %s", b.State)
	}
}

func TestOriginAuthorization(t *testing.T) {
	t.Parallel()
	w := newWorld()
	ctx := context.Background()
	v := w.personal(t, live.AudiencePublic)
	_, _ = w.svc.JoinStage(ctx, as("host"), v.Broadcast.ID, "h")
	st, _ := w.svc.Start(ctx, as("host"), v.Broadcast.ID, v.Broadcast.Version)
	key := st.Broadcast.StreamKey
	url := w.egress.started[0]
	pass := url[strings.Index(url, "pass=")+5:]
	path := "live/" + key

	if !w.svc.AuthorizeOrigin(ctx, app.OriginRequest{Action: "publish", Path: path, User: "enc1", Password: pass}) {
		t.Fatal("the current encoder may publish")
	}
	for _, r := range []app.OriginRequest{
		{Action: "publish", Path: path, User: "enc1", Password: pass + "x"},
		{Action: "publish", Path: path, User: "enc0", Password: pass},
		{Action: "publish", Path: "live/other", User: "enc1", Password: pass},
		{Action: "read", Path: path},
		{Action: "api", Path: path},
	} {
		if w.svc.AuthorizeOrigin(ctx, r) {
			t.Fatalf("must deny %+v", r)
		}
	}
	w.origin.playable = true
	w.svc.Tick(ctx)
	pb, err := w.svc.Playback(ctx, as("viewer"), v.Broadcast.ID)
	if err != nil {
		t.Fatal(err)
	}
	if !w.svc.AuthorizeOrigin(ctx, app.OriginRequest{Action: "read", Path: path, Query: "grant=" + pb.Grant}) {
		t.Fatal("a fresh grant reads")
	}
	// ABR renditions: the same grant reads them; only the origin's own encoder
	// (loopback) publishes them or reads the source over RTMP.
	if !strings.HasSuffix(pb.URL, "/live/"+key+"/master.m3u8") {
		t.Fatalf("players load the multivariant master: %s", pb.URL)
	}
	if !w.svc.AuthorizeOrigin(ctx, app.OriginRequest{Action: "read", Path: path + "/360p", Query: "grant=" + pb.Grant}) {
		t.Fatal("a grant reads the renditions")
	}
	if !w.svc.AuthorizeOrigin(ctx, app.OriginRequest{Action: "publish", Path: path + "/540p", IP: "127.0.0.1"}) ||
		!w.svc.AuthorizeOrigin(ctx, app.OriginRequest{Action: "read", Path: path, IP: "127.0.0.1", Protocol: "rtmp"}) {
		t.Fatal("the origin's encoder publishes renditions and reads the source")
	}
	for _, r := range []app.OriginRequest{
		{Action: "publish", Path: path + "/540p", IP: "172.23.0.9"},
		{Action: "publish", Path: path + "/1080p", IP: "127.0.0.1"},
		{Action: "read", Path: path, IP: "172.23.0.9", Protocol: "rtmp"},
		{Action: "read", Path: path, IP: "127.0.0.1", Protocol: "hls"},
		{Action: "read", Path: path + "/360p/x", Query: "grant=" + pb.Grant},
	} {
		if w.svc.AuthorizeOrigin(ctx, r) {
			t.Fatalf("must deny %+v", r)
		}
	}
	w.origin.playlists = map[string]string{
		"/live/" + key + "/index.m3u8": "#EXTM3U\n#EXT-X-VERSION:9\n#EXT-X-INDEPENDENT-SEGMENTS\n" +
			`#EXT-X-MEDIA:TYPE=AUDIO,GROUP-ID="audio",NAME="audio2",AUTOSELECT=YES,DEFAULT=YES,URI="audio2_stream.m3u8?grant=x"` + "\n" +
			`#EXT-X-STREAM-INF:BANDWIDTH=3200000,CODECS="avc1.4d4028,mp4a.40.2",RESOLUTION=720x1280,AUDIO="audio"` + "\nvideo1_stream.m3u8?grant=x\n",
		"/live/" + key + "/360p/index.m3u8": "#EXTM3U\n#EXT-X-VERSION:9\n" +
			`#EXT-X-MEDIA:TYPE=AUDIO,GROUP-ID="audio",NAME="audio2",AUTOSELECT=YES,DEFAULT=YES,URI="audio2_stream.m3u8"` + "\n" +
			`#EXT-X-STREAM-INF:BANDWIDTH=800000,CODECS="avc1.4d401e,mp4a.40.2",RESOLUTION=360x640,AUDIO="audio"` + "\nvideo1_stream.m3u8\n",
	}
	master, ok := w.svc.MasterPlaylist(ctx, key)
	if !ok || strings.Contains(master, "grant") || !strings.Contains(master, `URI="360p/audio2_stream.m3u8"`) ||
		!strings.Contains(master, "\n360p/video1_stream.m3u8\n") || !strings.Contains(master, `AUDIO="audio_360p"`) ||
		!strings.Contains(master, `GROUP-ID="audio_src"`) || strings.Count(master, "#EXT-X-STREAM-INF") != 2 {
		t.Fatalf("master: %s", master)
	}
	// A grant for another path, a forged one, an expired one, or a ticket: denied.
	forged, _ := jwt.NewWithClaims(jwt.SigningMethodHS256, jwt.MapClaims{"typ": "play", "bid": v.Broadcast.ID.String(), "gen": 1,
		"key": key, "exp": w.clock.Add(time.Minute).Unix()}).SignedString([]byte("another-secret-another-secret-123"))
	tk, _ := w.svc.LiveTicket(ctx, as("viewer"), v.Broadcast.ID)
	for _, q := range []string{"grant=" + forged, "grant=" + tk.Token, "grant=garbage", ""} {
		if w.svc.AuthorizeOrigin(ctx, app.OriginRequest{Action: "read", Path: path, Query: q}) {
			t.Fatalf("must deny read with %q", q[:min(len(q), 20)])
		}
	}
	w.clock = w.clock.Add(live.GrantTTL + time.Second)
	if w.svc.AuthorizeOrigin(ctx, app.OriginRequest{Action: "read", Path: path, Query: "grant=" + pb.Grant}) {
		t.Fatal("an expired grant is denied")
	}
	// After the end nothing is authorized on that path.
	_, _ = w.svc.End(ctx, as("host"), v.Broadcast.ID)
	if w.svc.AuthorizeOrigin(ctx, app.OriginRequest{Action: "publish", Path: path, User: "enc1", Password: pass}) {
		t.Fatal("an ended broadcast takes no publish")
	}
}

func TestCohostsAndTickets(t *testing.T) {
	t.Parallel()
	w := newWorld()
	ctx := context.Background()
	v := w.personal(t, live.AudiencePublic)
	id := v.Broadcast.ID
	if err := w.svc.InviteCohost(ctx, as("viewer"), id, w.host); !errors.Is(err, app.ErrNotFound) {
		t.Fatalf("only the host invites: %v", err)
	}
	if err := w.svc.InviteCohost(ctx, as("host"), id, w.viewer); err != nil {
		t.Fatal(err)
	}
	if _, err := w.svc.JoinStage(ctx, as("viewer"), id, "v"); !errors.Is(err, app.ErrForbidden) {
		t.Fatalf("invited is not yet on stage: %v", err)
	}
	if err := w.svc.RespondCohost(ctx, as("viewer"), id, true); err != nil {
		t.Fatal(err)
	}
	if _, err := w.svc.JoinStage(ctx, as("viewer"), id, "v"); err != nil {
		t.Fatalf("accepted cohost takes a seat: %v", err)
	}
	_, _ = w.svc.JoinStage(ctx, as("host"), id, "h")
	_, _ = w.svc.Start(ctx, as("host"), id, v.Broadcast.Version)
	w.origin.playable = true
	w.svc.Tick(ctx)
	w.store.bans[[2]uuid.UUID{id, w.viewer}] = true
	tk, err := w.svc.LiveTicket(ctx, as("viewer"), id)
	if err != nil || tk.CanChat {
		t.Fatalf("a banned viewer's ticket has no chat: %v", err)
	}
	// The ticket carries the stage role for the live lane (GL-ADR-045).
	if r := ticketRole(t, tk.Token); r != "COHOST" {
		t.Fatalf("cohost ticket role: %q", r)
	}
	hk, err := w.svc.LiveTicket(ctx, as("host"), id)
	if err != nil || ticketRole(t, hk.Token) != "HOST" {
		t.Fatalf("host ticket role: %v", err)
	}
}

// ticketRole reads the role claim of a ticket (payload only; the lane verifies the signature).
func ticketRole(t *testing.T, tok string) string {
	t.Helper()
	parts := strings.Split(tok, ".")
	if len(parts) != 3 {
		t.Fatal("not a JWT")
	}
	raw, err := base64.RawURLEncoding.DecodeString(parts[1])
	if err != nil {
		t.Fatal(err)
	}
	var c struct {
		Role string `json:"role"`
	}
	_ = json.Unmarshal(raw, &c)
	return c.Role
}

// TestRemoveViewer: BAN_WATCH drops the viewer's WebRTC seat now, refuses new
// grants / tickets and its HLS reads; UNBAN_WATCH lets it back; only the host
// (or a moderator) acts, never on the host.
func TestRemoveViewer(t *testing.T) {
	t.Parallel()
	w := newWorld()
	ctx := context.Background()
	v := w.personal(t, live.AudiencePublic)
	id := v.Broadcast.ID
	_, _ = w.svc.JoinStage(ctx, as("host"), id, "h")
	_, _ = w.svc.Start(ctx, as("host"), id, v.Broadcast.Version)
	w.origin.playable = true
	w.svc.Tick(ctx)
	pb, err := w.svc.Playback(ctx, as("viewer"), id)
	if err != nil {
		t.Fatal(err)
	}
	b, _ := w.store.Get(ctx, id)
	read := app.OriginRequest{Action: "read", Path: "live/" + b.StreamKey, Query: "grant=" + pb.Grant}
	if !w.svc.AuthorizeOrigin(ctx, read) {
		t.Fatal("grant reads before the removal")
	}
	if err := w.svc.Moderate(ctx, app.ModerateInput{Principal: as("viewer"), ID: id, Action: "BAN_WATCH", Target: w.host}); !errors.Is(err, app.ErrNotFound) {
		t.Fatalf("a viewer cannot remove anyone: %v", err)
	}
	if err := w.svc.Moderate(ctx, app.ModerateInput{Principal: as("host"), ID: id, Action: "BAN_WATCH", Target: w.host}); !errors.Is(err, app.ErrInvalid) {
		t.Fatalf("the host cannot remove itself: %v", err)
	}
	if err := w.svc.Moderate(ctx, app.ModerateInput{Principal: as("host"), ID: id, Action: "BAN_WATCH", Target: w.viewer}); err != nil {
		t.Fatal(err)
	}
	if len(w.stage.kicked) != 1 || w.stage.kicked[0] != [2]uuid.UUID{id, w.viewer} {
		t.Fatalf("WebRTC seat dropped: %v", w.stage.kicked)
	}
	if w.svc.AuthorizeOrigin(ctx, read) {
		t.Fatal("a removed viewer's grant still reads HLS")
	}
	if _, err := w.svc.Playback(ctx, as("viewer"), id); err == nil {
		t.Fatal("a removed viewer gets a new grant")
	}
	if _, err := w.svc.LiveTicket(ctx, as("viewer"), id); err == nil {
		t.Fatal("a removed viewer gets a lane ticket")
	}
	if err := w.svc.Moderate(ctx, app.ModerateInput{Principal: as("host"), ID: id, Action: "UNBAN_WATCH", Target: w.viewer}); err != nil {
		t.Fatal(err)
	}
	if _, err := w.svc.Playback(ctx, as("viewer"), id); err != nil {
		t.Fatalf("let back in: %v", err)
	}
	if !w.svc.AuthorizeOrigin(ctx, read) {
		t.Fatal("the old grant reads again after the unban")
	}
}

// TestGiftsVerticalOnly: only a vertical (PORTRAIT) live takes gifts; a
// landscape live starts with gifts off, cannot switch them on, and Commerce
// is told no.
func TestGiftsVerticalOnly(t *testing.T) {
	t.Parallel()
	w := newWorld()
	ctx := context.Background()
	on := true
	land, err := w.svc.Create(ctx, app.CreateInput{Principal: as("host"), Origin: live.OriginPersonal, Title: "ngang",
		Audience: live.AudiencePublic, Orientation: "LANDSCAPE", GiftsEnabled: &on})
	if err != nil || land.Broadcast.GiftsOn() {
		t.Fatalf("landscape live must start without gifts: %+v %v", land.Broadcast.GiftsEnabled, err)
	}
	if err := w.svc.Moderate(ctx, app.ModerateInput{Principal: as("host"), ID: land.Broadcast.ID, Action: "ENABLE_GIFTS"}); !errors.Is(err, app.ErrInvalid) {
		t.Fatalf("gifts on a landscape live: %v", err)
	}
	pol, err := w.svc.GiftPolicyFor(ctx, land.Broadcast.ID, w.viewer)
	if err != nil || pol.GiftsEnabled {
		t.Fatalf("Commerce must be told no: %+v %v", pol, err)
	}
	// An older landscape row with the flag set is still refused.
	b, _ := w.store.Get(ctx, land.Broadcast.ID)
	b.GiftsEnabled = true
	if b.GiftsOn() {
		t.Fatal("orientation decides, not the stored flag")
	}
	if _, err := w.svc.End(ctx, as("host"), land.Broadcast.ID); err != nil {
		t.Fatal(err)
	}

	vert, err := w.svc.Create(ctx, app.CreateInput{Principal: as("host"), Origin: live.OriginPersonal, Title: "doc",
		Audience: live.AudiencePublic, Orientation: "PORTRAIT"})
	if err != nil || !vert.Broadcast.GiftsOn() {
		t.Fatalf("vertical live takes gifts: %v", err)
	}
	if err := w.svc.Moderate(ctx, app.ModerateInput{Principal: as("host"), ID: vert.Broadcast.ID, Action: "DISABLE_GIFTS"}); err != nil {
		t.Fatal(err)
	}
	if err := w.svc.Moderate(ctx, app.ModerateInput{Principal: as("host"), ID: vert.Broadcast.ID, Action: "ENABLE_GIFTS"}); err != nil {
		t.Fatalf("the host turns gifts back on: %v", err)
	}
}

// TestDiscoveryThumbnailsAndTopics (GL-ADR-044): topics are taxonomy keys;
// a LIVE broadcast gets a thumbnail through the grant-checked origin, at most
// once per ThumbnailEvery; only viewers who may watch can read it.
func TestDiscoveryThumbnailsAndTopics(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	for _, bad := range []string{"Gaming", "gaming/rpg", "gaming..rpg", "../x", strings.Repeat("a", 49)} {
		if _, err := live.CheckTopic(bad); err == nil {
			t.Fatalf("topic %q accepted", bad)
		}
	}
	if k, err := live.CheckTopic(" gaming.rpg "); err != nil || k == nil || *k != "gaming.rpg" {
		t.Fatalf("topic: %v %v", k, err)
	}

	w := newWorld()
	if _, err := w.svc.Create(ctx, app.CreateInput{Principal: as("host"), Origin: live.OriginPersonal, Title: "x",
		Audience: live.AudiencePublic, Topic: "<script>"}); !errors.Is(err, app.ErrInvalid) {
		t.Fatalf("bad topic: %v", err)
	}
	v, err := w.svc.Create(ctx, app.CreateInput{Principal: as("host"), Origin: live.OriginPersonal, Title: "rpg night",
		Audience: live.AudienceFollowers, Topic: "gaming.rpg"})
	if err != nil || v.Broadcast.TopicKey == nil || *v.Broadcast.TopicKey != "gaming.rpg" {
		t.Fatalf("create with topic: %v", err)
	}
	id := v.Broadcast.ID
	snaps := &fakeSnaps{}
	w.svc.Snapshots = snaps

	// Not LIVE yet: nothing to grab.
	w.svc.Snap(ctx)
	if snaps.grabs != 0 {
		t.Fatal("no thumbnail before LIVE")
	}
	if _, err := w.svc.JoinStage(ctx, as("host"), id, "h"); err != nil {
		t.Fatal(err)
	}
	if _, err := w.svc.Start(ctx, as("host"), id, v.Broadcast.Version); err != nil {
		t.Fatal(err)
	}
	w.origin.playable = true
	w.svc.Tick(ctx)
	w.svc.Snap(ctx)
	w.svc.Snap(ctx) // within ThumbnailEvery: claimed, no second grab
	if snaps.grabs != 1 {
		t.Fatalf("one grab per interval, got %d", snaps.grabs)
	}
	got, err := w.svc.Get(ctx, as("host"), id)
	if err != nil || got.ThumbAt == nil {
		t.Fatalf("view carries thumbnail_at: %v", err)
	}
	if img, _, err := w.svc.Thumbnail(ctx, as("host"), id); err != nil || len(img) != 4 {
		t.Fatalf("host reads the thumbnail: %v", err)
	}
	// FOLLOWERS live: a stranger may not watch, so may not see the picture.
	if _, _, err := w.svc.Thumbnail(ctx, as("viewer"), id); !errors.Is(err, app.ErrNotFound) {
		t.Fatalf("stranger sees the thumbnail: %v", err)
	}
	w.users.following[[2]uuid.UUID{w.viewer, w.host}] = true
	if _, _, err := w.svc.Thumbnail(ctx, as("viewer"), id); err != nil {
		t.Fatalf("follower reads the thumbnail: %v", err)
	}
	// Ended: no thumbnail any more.
	if _, err := w.svc.End(ctx, as("host"), id); err != nil {
		t.Fatal(err)
	}
	if _, _, err := w.svc.Thumbnail(ctx, as("host"), id); !errors.Is(err, app.ErrNotFound) {
		t.Fatalf("ended broadcast thumbnail: %v", err)
	}
}

func (m *memStore) Restrictions(_ context.Context, id uuid.UUID, now time.Time) ([]ports.Restriction, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	var out []ports.Restriction
	for k, on := range m.bans {
		if on && k[0] == id {
			out = append(out, ports.Restriction{UserID: k[1], Kind: "CHAT", Action: "BAN_CHAT", At: now})
		}
	}
	for u, on := range m.removed[id] {
		if on {
			out = append(out, ports.Restriction{UserID: u, Kind: "WATCH", Action: "BAN_WATCH", At: now})
		}
	}
	return out, nil
}

// TestModeratorsAndPanel: only the host appoints moderators (never itself);
// a moderator's ticket says MODERATOR, it may ban and read the panel (which
// lists the restricted viewers); a plain viewer may do neither; removing
// the role takes it away.
func TestModeratorsAndPanel(t *testing.T) {
	t.Parallel()
	w := newWorld()
	ctx := context.Background()
	v := w.personal(t, live.AudiencePublic)
	id := v.Broadcast.ID
	_, _ = w.svc.JoinStage(ctx, as("host"), id, "h")
	_, _ = w.svc.Start(ctx, as("host"), id, v.Broadcast.Version)
	w.origin.playable = true
	w.svc.Tick(ctx)
	troll := uuid.Must(uuid.NewV7())

	if _, err := w.svc.Moderation(ctx, as("viewer"), id); !errors.Is(err, app.ErrNotFound) {
		t.Fatalf("a viewer has no panel: %v", err)
	}
	if err := w.svc.Moderate(ctx, app.ModerateInput{Principal: as("viewer"), ID: id, Action: "BAN_CHAT", Target: troll}); !errors.Is(err, app.ErrNotFound) {
		t.Fatalf("a viewer may not ban: %v", err)
	}
	if err := w.svc.SetModerator(ctx, as("viewer"), id, w.viewer, true); !errors.Is(err, app.ErrNotFound) {
		t.Fatalf("only the host appoints: %v", err)
	}
	if err := w.svc.SetModerator(ctx, as("host"), id, w.host, true); !errors.Is(err, app.ErrInvalid) {
		t.Fatalf("the host is not its own moderator: %v", err)
	}
	if err := w.svc.SetModerator(ctx, as("host"), id, w.viewer, true); err != nil {
		t.Fatal(err)
	}
	tk, err := w.svc.LiveTicket(ctx, as("viewer"), id)
	if err != nil || ticketRole(t, tk.Token) != "MODERATOR" {
		t.Fatalf("moderator ticket role: %v", err)
	}
	if err := w.svc.Moderate(ctx, app.ModerateInput{Principal: as("viewer"), ID: id, Action: "BAN_CHAT", Target: troll}); err != nil {
		t.Fatalf("a moderator bans: %v", err)
	}
	st, err := w.svc.Moderation(ctx, as("viewer"), id)
	if err != nil || len(st.Moderators) != 1 || st.Moderators[0] != w.viewer || len(st.Restrictions) != 1 || st.Restrictions[0].UserID != troll {
		t.Fatalf("panel: %+v %v", st, err)
	}
	// A moderator acts on viewers, not on another moderator (security review 2026-12-06).
	other := uuid.Must(uuid.NewV7())
	w.users.ids["other"] = other
	if err := w.svc.SetModerator(ctx, as("host"), id, other, true); err != nil {
		t.Fatal(err)
	}
	for _, action := range []string{"BAN_CHAT", "TIMEOUT_CHAT", "BAN_WATCH"} {
		in := app.ModerateInput{Principal: as("viewer"), ID: id, Action: action, Target: other, Duration: time.Hour}
		if err := w.svc.Moderate(ctx, in); !errors.Is(err, app.ErrForbidden) {
			t.Fatalf("moderator %s on a moderator: %v", action, err)
		}
	}
	if err := w.svc.Moderate(ctx, app.ModerateInput{Principal: as("host"), ID: id, Action: "BAN_CHAT", Target: other}); err != nil {
		t.Fatalf("the host may act on a moderator: %v", err)
	}
	// A moderator who may no longer watch (blocked by the host) loses the panel.
	w.users.blocked[[2]uuid.UUID{w.host, other}] = true
	if _, err := w.svc.Moderation(ctx, as("other"), id); !errors.Is(err, app.ErrNotFound) {
		t.Fatalf("a moderator who may not watch has no panel: %v", err)
	}
	if err := w.svc.Moderate(ctx, app.ModerateInput{Principal: as("other"), ID: id, Action: "BAN_CHAT", Target: troll}); !errors.Is(err, app.ErrNotFound) {
		t.Fatalf("a moderator who may not watch may not ban: %v", err)
	}

	if err := w.svc.SetModerator(ctx, as("host"), id, w.viewer, false); err != nil {
		t.Fatal(err)
	}
	if tk, _ := w.svc.LiveTicket(ctx, as("viewer"), id); ticketRole(t, tk.Token) != "" {
		t.Fatal("a removed moderator's ticket has no role")
	}
	if _, err := w.svc.Moderation(ctx, as("viewer"), id); !errors.Is(err, app.ErrNotFound) {
		t.Fatalf("a removed moderator has no panel: %v", err)
	}
}
