package integration_test

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"github.com/devcldkai229/glitch/libs/go/platform/testenv"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	_ "github.com/jackc/pgx/v5/stdlib"
	"github.com/pressly/goose/v3"
	"github.com/testcontainers/testcontainers-go"
	tcpostgres "github.com/testcontainers/testcontainers-go/modules/postgres"
	"github.com/testcontainers/testcontainers-go/wait"

	"github.com/devcldkai229/glitch/services/media/internal/adapters/outbound/postgres"
	"github.com/devcldkai229/glitch/services/media/internal/application/voice"
	domain "github.com/devcldkai229/glitch/services/media/internal/domain/voice"
	"github.com/devcldkai229/glitch/services/media/internal/ports"
	"github.com/devcldkai229/glitch/services/media/migrations"
)

func migrated(t *testing.T) *pgxpool.Pool {
	t.Helper()
	ctx := context.Background()
	var c *tcpostgres.PostgresContainer
	var err error
	func() {
		defer func() {
			if r := recover(); r != nil {
				err = fmt.Errorf("docker panic: %v", r)
			}
		}()
		c, err = tcpostgres.Run(ctx, "postgres:17-alpine@sha256:266d3c257594e195b309ae9d1805e54c788f1d7b375f56bf6c367aac6c917e7b",
			tcpostgres.WithDatabase("glitch"), tcpostgres.WithUsername("glitch"), tcpostgres.WithPassword("glitch"),
			testcontainers.WithWaitStrategy(wait.ForLog("database system is ready to accept connections").WithOccurrence(2).WithStartupTimeout(60*time.Second)))
	}()
	if err != nil {
		testenv.Unavailable(t, "postgres container", err)
	}
	t.Cleanup(func() { _ = c.Terminate(ctx) })
	dsn, err := c.ConnectionString(ctx, "sslmode=disable")
	if err != nil {
		t.Fatal(err)
	}
	db, err := sql.Open("pgx", dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if _, err := db.Exec(`CREATE SCHEMA IF NOT EXISTS media`); err != nil {
		t.Fatal(err)
	}
	_ = goose.SetDialect("postgres")
	goose.SetBaseFS(migrations.Files)
	goose.SetTableName("media.goose_db_version")
	if err := goose.Up(db, "."); err != nil {
		t.Fatalf("goose: %v", err)
	}
	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	return pool
}

// --- fakes for the non-database ports ---

type users map[string]uuid.UUID

func (u users) Resolve(_ context.Context, _, sub string) (uuid.UUID, error) {
	if id, ok := u[sub]; ok {
		return id, nil
	}
	return uuid.Nil, ports.ErrInactive
}

type authz struct {
	mu      sync.Mutex
	voice   map[uuid.UUID]bool            // channel → is VOICE
	deny    map[uuid.UUID]map[string]bool // user → denied permission names
	limit   *int
	stale   *int // when set, what a cached (non-fresh) read returns
	private map[uuid.UUID]bool
	errDown bool
	// outranked: actor → targets the actor may not moderate (hierarchy).
	outranked map[uuid.UUID]map[uuid.UUID]bool
}

func (a *authz) CanModerate(_ context.Context, actor, target, _ uuid.UUID) (bool, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.errDown {
		return false, errors.New("down")
	}
	return !a.outranked[actor][target], nil
}

func (a *authz) Check(_ context.Context, user, ch uuid.UUID, need []string) (ports.Decision, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.errDown {
		return ports.Decision{}, errors.New("down")
	}
	d := ports.Decision{Allowed: true, ChannelType: "TEXT", State: "ACTIVE"}
	if a.voice[ch] {
		d.ChannelType = "VOICE"
	}
	for _, n := range need {
		if a.deny[user][n] {
			d.Allowed = false
			d.Missing = append(d.Missing, n)
		}
	}
	return d, nil
}

func (a *authz) CheckBatch(ctx context.Context, user uuid.UUID, ids []uuid.UUID, need []string) (map[uuid.UUID]bool, error) {
	out := map[uuid.UUID]bool{}
	for _, id := range ids {
		d, err := a.Check(ctx, user, id, need)
		if err != nil {
			return nil, err
		}
		out[id] = d.Allowed
	}
	return out, nil
}

func (a *authz) GuestVisible(_ context.Context, ch map[uuid.UUID]uuid.UUID) (map[uuid.UUID]bool, error) {
	out := map[uuid.UUID]bool{}
	for id := range ch {
		if a.voice[id] && !a.private[id] {
			out[id] = true
		}
	}
	return out, nil
}

func (a *authz) UserLimit(_ context.Context, _ uuid.UUID, fresh bool) (*int, error) {
	if a.stale != nil && !fresh {
		return a.stale, nil
	}
	return a.limit, nil
}

type rooms struct {
	mu      sync.Mutex
	removed []string
	present map[string]map[string]string
	grants  map[string]ports.Grants               // identity → last applied grants
	video   map[string]map[string]map[string]bool // room → identity → sources
}

func (r *rooms) EnsureRoom(context.Context, string, int) error { return nil }
func (r *rooms) RemoveParticipant(_ context.Context, _, id string) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.removed = append(r.removed, id)
	return nil
}
func (r *rooms) SetPermission(_ context.Context, _, identity string, g ports.Grants) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.grants == nil {
		r.grants = map[string]ports.Grants{}
	}
	r.grants[identity] = g
	return nil
}
func (r *rooms) DeleteRoom(context.Context, string) error { return nil }
func (r *rooms) ListVideo(_ context.Context, room string) (map[string]map[string]bool, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.video[room], nil
}
func (r *rooms) ListIdentities(_ context.Context, room string) (map[string]string, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.present[room], nil
}

type tokens struct{}

func (tokens) Participant(room, identity, _ string, _ bool, _ time.Duration) (string, error) {
	return room + "|" + identity, nil
}
func (tokens) Stage(room, identity, _ string, _ time.Duration) (string, error) {
	return room + "|" + identity, nil
}
func (tokens) Viewer(room, identity string, _ time.Duration) (string, error) {
	return room + "|" + identity, nil
}
func (tokens) Verify(tok string) (string, string, error) {
	for i := len(tok) - 1; i >= 0; i-- {
		if tok[i] == '|' {
			return tok[i+1:], tok[:i], nil
		}
	}
	return "", "", errors.New("bad")
}

type pub struct {
	mu  sync.Mutex
	evs []ports.RosterEvent
}

func (p *pub) Publish(_ context.Context, ev ports.RosterEvent) {
	p.mu.Lock()
	p.evs = append(p.evs, ev)
	p.mu.Unlock()
}

func TestVoiceAdmission(t *testing.T) {
	pool := migrated(t)
	ctx := context.Background()
	chA, chB, text := uuid.Must(uuid.NewV7()), uuid.Must(uuid.NewV7()), uuid.Must(uuid.NewV7())
	two := 2
	az := &authz{voice: map[uuid.UUID]bool{chA: true, chB: true}, deny: map[uuid.UUID]map[string]bool{}, limit: &two}
	us := users{}
	for i := 0; i < 40; i++ {
		us[fmt.Sprintf("u%d", i)] = uuid.Must(uuid.NewV7())
	}
	rm := &rooms{present: map[string]map[string]string{}}
	pb := &pub{}
	clock := time.Now().UTC()
	store := &postgres.Store{Pool: pool}
	svc := &voice.Service{Users: us, Authz: az, Store: store, Rooms: rm, Tokens: tokens{}, Publisher: pb,
		PublicURL: "ws://rtc.localhost", Now: func() time.Time { return clock }}
	join := func(sub string, ch uuid.UUID, key uuid.UUID) (voice.JoinResult, error) {
		return svc.Join(ctx, "iss", sub, ch, key, sub)
	}

	// 1. 30 users race for a 2-seat room → exactly 2 admitted, the rest ROOM_FULL.
	var wg sync.WaitGroup
	var mu sync.Mutex
	ok, full := 0, 0
	for i := 0; i < 30; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			_, err := join(fmt.Sprintf("u%d", i), chA, uuid.Must(uuid.NewV7()))
			mu.Lock()
			defer mu.Unlock()
			switch {
			case err == nil:
				ok++
			case errors.Is(err, voice.ErrRoomFull):
				full++
			default:
				t.Errorf("join %d: %v", i, err)
			}
		}(i)
	}
	wg.Wait()
	if ok != 2 || full != 28 {
		t.Fatalf("seat race: ok=%d full=%d", ok, full)
	}
	var open int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM media.media_sessions WHERE context_id=$1 AND state='OPEN'`, chA).Scan(&open); err != nil || open != 1 {
		t.Fatalf("one open session expected, got %d (%v)", open, err)
	}

	// 1b. An admin raised the limit to 3 but Media's cache still says 2: the
	// ROOM_FULL path re-reads the limit once and admits the third person.
	three := 3
	az.stale, az.limit = &two, &three
	if _, err := join("u39", chA, uuid.Must(uuid.NewV7())); err != nil {
		t.Fatalf("raised limit must apply despite the cache: %v", err)
	}
	if _, err := join("u38", chA, uuid.Must(uuid.NewV7())); !errors.Is(err, voice.ErrRoomFull) {
		t.Fatalf("4th seat of a 3-seat room: %v", err)
	}
	az.stale = nil

	// 2. Fresh room (limit 25): idempotent double click → same admission.
	az.limit = nil
	key := uuid.Must(uuid.NewV7())
	r1, err := join("u30", chB, key)
	if err != nil {
		t.Fatal(err)
	}
	r2, err := join("u30", chB, key)
	if err != nil || r2.Participant.ID != r1.Participant.ID {
		t.Fatalf("idempotent replay: %v %v", r2.Participant.ID, err)
	}
	if !svc.Admit(ctx, r1.Token) {
		t.Fatal("current admission must pass the RTC edge")
	}

	// 3. Switch: the same user joins chA... full; joins with a 3rd room instead → old fence revoked.
	chC := uuid.Must(uuid.NewV7())
	az.voice[chC] = true
	r3, err := join("u30", chC, uuid.Must(uuid.NewV7()))
	if err != nil {
		t.Fatal(err)
	}
	if r3.Participant.Fence != r1.Participant.Fence+1 {
		t.Fatalf("fence must grow: %d → %d", r1.Participant.Fence, r3.Participant.Fence)
	}
	if svc.Admit(ctx, r1.Token) {
		t.Fatal("old admission must be denied at the RTC edge after a switch")
	}
	if !svc.Admit(ctx, r3.Token) {
		t.Fatal("new admission must pass")
	}
	if len(rm.removed) == 0 || rm.removed[len(rm.removed)-1] != r1.Participant.Identity {
		t.Fatalf("old SFU participant must be removed: %v", rm.removed)
	}
	if _, err := join("u30", chB, key); !errors.Is(err, voice.ErrStaleKey) {
		t.Fatalf("reusing an ended key: %v", err)
	}

	// 4. Negative paths.
	if _, err := join("u31", text, uuid.Must(uuid.NewV7())); !errors.Is(err, voice.ErrNotFound) {
		t.Fatalf("text channel: %v", err)
	}
	az.deny[us["u32"]] = map[string]bool{voice.PermConnect: true}
	if _, err := join("u32", chB, uuid.Must(uuid.NewV7())); !errors.Is(err, voice.ErrForbidden) {
		t.Fatalf("no CONNECT_VOICE: %v", err)
	}
	if _, err := join("nobody", chB, uuid.Must(uuid.NewV7())); !errors.Is(err, voice.ErrInactive) {
		t.Fatalf("inactive account: %v", err)
	}
	az.errDown = true
	if _, err := join("u33", chB, uuid.Must(uuid.NewV7())); !errors.Is(err, voice.ErrUnavailable) {
		t.Fatalf("community down must fail closed: %v", err)
	}
	az.errDown = false
	if svc.Admit(ctx, "garbage") || svc.Admit(ctx, "") {
		t.Fatal("bad tokens must be denied")
	}

	// 5. Webhooks: joined → CONNECTED (once), duplicate ignored, left → LEFT and seat freed.
	room, ident := r3.Session.RoomName, r3.Participant.Identity
	if err := svc.HandleWebhook(ctx, voice.WebhookEvent{ID: "e1", Event: "participant_joined", Room: room, Identity: ident, SID: "PA_1"}); err != nil {
		t.Fatal(err)
	}
	if err := svc.HandleWebhook(ctx, voice.WebhookEvent{ID: "e1", Event: "participant_joined", Room: room, Identity: ident, SID: "PA_1"}); err != nil {
		t.Fatal(err)
	}
	ros, _ := svc.Rosters(ctx, "iss", "u31", []uuid.UUID{chC})
	if len(ros[chC]) != 1 || ros[chC][0].State != domain.StateConnected {
		t.Fatalf("roster after join webhook: %+v", ros[chC])
	}
	// A "joined" for a revoked identity is removed at the SFU, not resurrected.
	_ = svc.HandleWebhook(ctx, voice.WebhookEvent{ID: "e2", Event: "participant_joined", Room: r1.Session.RoomName, Identity: r1.Participant.Identity})
	if rm.removed[len(rm.removed)-1] != r1.Participant.Identity {
		t.Fatal("late join of a revoked identity must be kicked")
	}
	if p, _ := svc.SetSelfState(ctx, "iss", "u30", true, false); !p.SelfMute {
		t.Fatal("self mute")
	}
	if err := svc.HandleWebhook(ctx, voice.WebhookEvent{ID: "e3", Event: "participant_left", Room: room, Identity: ident}); err != nil {
		t.Fatal(err)
	}
	if cur, _ := svc.Current(ctx, "iss", "u30"); cur != nil {
		t.Fatal("left user still connected")
	}

	// 6. Moderation: needs MUTE_MEMBERS; applies server mute to the target.
	tgt, err := join("u34", chB, uuid.Must(uuid.NewV7()))
	if err != nil {
		t.Fatal(err)
	}
	az.deny[us["u35"]] = map[string]bool{voice.PermMute: true, voice.PermMove: true}
	if _, err := svc.Moderate(ctx, "iss", "u35", chB, us["u34"], voice.ActMute); !errors.Is(err, voice.ErrForbidden) {
		t.Fatalf("mute without permission: %v", err)
	}
	// The permission bit is not enough against a higher role (or the owner).
	az.mu.Lock()
	az.outranked = map[uuid.UUID]map[uuid.UUID]bool{us["u36"]: {us["u34"]: true}}
	az.mu.Unlock()
	if _, err := svc.Moderate(ctx, "iss", "u36", chB, us["u34"], voice.ActMute); !errors.Is(err, voice.ErrForbidden) {
		t.Fatalf("mute of a higher role: %v", err)
	}
	az.mu.Lock()
	az.outranked = nil
	az.mu.Unlock()
	if p, err := svc.Moderate(ctx, "iss", "u36", chB, us["u34"], voice.ActMute); err != nil || !p.ServerMute {
		t.Fatalf("server mute: %+v %v", p, err)
	}
	if _, err := svc.Moderate(ctx, "iss", "u36", chB, us["u34"], voice.ActDisconnect); err != nil {
		t.Fatal(err)
	}
	if svc.Admit(ctx, tgt.Token) {
		t.Fatal("disconnected user must not reconnect with the old token")
	}

	// 7. Reconciler: never-connected admissions expire; lost CONNECT_VOICE is revoked; empty rooms close.
	stale, err := join("u37", chB, uuid.Must(uuid.NewV7()))
	if err != nil {
		t.Fatal(err)
	}
	keep, err := join("u38", chB, uuid.Must(uuid.NewV7()))
	if err != nil {
		t.Fatal(err)
	}
	rm.present[keep.Session.RoomName] = map[string]string{keep.Participant.Identity: "PA_K"}
	clock = clock.Add(voice.ConnectGrace + time.Second)
	az.deny[us["u38"]] = map[string]bool{voice.PermConnect: true}
	svc.Reconcile(ctx)
	if svc.Admit(ctx, stale.Token) || svc.Admit(ctx, keep.Token) {
		t.Fatal("stale and revoked admissions must be gone")
	}
	clock = clock.Add(voice.EmptyGrace + time.Second)
	svc.Reconcile(ctx)
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM media.media_sessions WHERE context_id=$1 AND state='OPEN'`, chB).Scan(&open); err != nil || open != 0 {
		t.Fatalf("empty room must close: open=%d %v", open, err)
	}
	// Reopening uses a new generation (new provider room name).
	again, err := join("u39", chB, uuid.Must(uuid.NewV7()))
	if err != nil || again.Session.Generation < 2 || again.Session.RoomName == r2.Session.RoomName {
		t.Fatalf("reopen generation: %+v %v", again.Session, err)
	}
	if len(pb.evs) == 0 {
		t.Fatal("roster events must be published")
	}
}

// GL-ADR-032 Phase 2: camera / screen publish slots.
func TestVideoSlots(t *testing.T) {
	pool := migrated(t)
	ctx := context.Background()
	ch := uuid.Must(uuid.NewV7())
	az := &authz{voice: map[uuid.UUID]bool{ch: true}, deny: map[uuid.UUID]map[string]bool{}}
	us := users{}
	for i := 0; i < 14; i++ {
		us[fmt.Sprintf("v%d", i)] = uuid.Must(uuid.NewV7())
	}
	rm := &rooms{present: map[string]map[string]string{}, video: map[string]map[string]map[string]bool{}}
	pb := &pub{}
	clock := time.Now().UTC()
	svc := &voice.Service{Users: us, Authz: az, Store: &postgres.Store{Pool: pool}, Rooms: rm, Tokens: tokens{}, Publisher: pb,
		PublicURL: "ws://rtc.localhost", Now: func() time.Time { return clock }}
	joined := map[string]voice.JoinResult{}
	for i := 0; i < 14; i++ {
		sub := fmt.Sprintf("v%d", i)
		r, err := svc.Join(ctx, "iss", sub, ch, uuid.Must(uuid.NewV7()), sub)
		if err != nil {
			t.Fatal(err)
		}
		joined[sub] = r
	}

	// 1. 12 people race for 8 camera slots → exactly 8.
	var wg sync.WaitGroup
	var mu sync.Mutex
	ok, full := 0, 0
	for i := 0; i < 12; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			_, err := svc.Publish(ctx, "iss", fmt.Sprintf("v%d", i), domain.SourceCamera)
			mu.Lock()
			defer mu.Unlock()
			switch {
			case err == nil:
				ok++
			case errors.Is(err, voice.ErrSourceFull):
				full++
			default:
				t.Errorf("publish %d: %v", i, err)
			}
		}(i)
	}
	wg.Wait()
	if ok != domain.DefaultMaxCamera || full != 12-domain.DefaultMaxCamera {
		t.Fatalf("camera race: ok=%d full=%d", ok, full)
	}

	// 2. Screen cap 2, idempotent re-publish, grants follow the slot.
	if _, err := svc.Publish(ctx, "iss", "v12", domain.SourceScreen); err != nil {
		t.Fatal(err)
	}
	p, err := svc.Publish(ctx, "iss", "v12", domain.SourceScreen)
	if err != nil || !p.Screen {
		t.Fatalf("idempotent screen publish: %+v %v", p, err)
	}
	if g := rm.grants[joined["v12"].Participant.Identity]; !g.Screen || !g.Speak || g.Camera {
		t.Fatalf("grants after screen: %+v", g)
	}
	if _, err := svc.Publish(ctx, "iss", "v13", domain.SourceScreen); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Publish(ctx, "iss", "v0", domain.SourceScreen); !errors.Is(err, voice.ErrSourceFull) {
		t.Fatalf("third screen: %v", err)
	}

	// 3. Negative: no SHARE_SCREEN, bad source, not connected.
	az.deny[us["v1"]] = map[string]bool{voice.PermScreen: true}
	if _, err := svc.Publish(ctx, "iss", "v1", domain.SourceScreen); !errors.Is(err, voice.ErrVideoForbidden) {
		t.Fatalf("screen without permission: %v", err)
	}
	if _, err := svc.Publish(ctx, "iss", "v1", "MICROPHONE"); !errors.Is(err, voice.ErrInvalidInput) {
		t.Fatalf("bad source: %v", err)
	}
	us["outsider"] = uuid.Must(uuid.NewV7())
	if _, err := svc.Publish(ctx, "iss", "outsider", domain.SourceCamera); !errors.Is(err, voice.ErrNotConnected) {
		t.Fatalf("not connected: %v", err)
	}

	// 4. Unpublish frees the slot; the roster shows it.
	if _, err := svc.Unpublish(ctx, "iss", "v13", domain.SourceScreen); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Publish(ctx, "iss", "v0", domain.SourceScreen); err != nil {
		t.Fatalf("freed screen slot: %v", err)
	}
	ros, _ := svc.Rosters(ctx, "iss", "v2", []uuid.UUID{ch})
	screens := 0
	for _, r := range ros[ch] {
		if r.Screen {
			screens++
		}
	}
	if screens != 2 {
		t.Fatalf("roster screens: %d", screens)
	}

	// 5. Webhook track_unpublished (OS "Stop sharing") frees the slot; a slot
	// newer than the event survives.
	room := joined["v0"].Session.RoomName
	clock = clock.Add(2 * time.Second)
	if err := svc.HandleWebhook(ctx, voice.WebhookEvent{ID: "t1", Event: "track_unpublished", Room: room,
		Identity: joined["v0"].Participant.Identity, TrackSource: domain.SourceScreen, CreatedAt: clock.Add(-10 * time.Second)}); err != nil {
		t.Fatal(err)
	}
	if cur, _ := svc.Current(ctx, "iss", "v0"); cur == nil || !cur.Screen {
		t.Fatal("a slot newer than the unpublish event must survive")
	}
	if err := svc.HandleWebhook(ctx, voice.WebhookEvent{ID: "t2", Event: "track_unpublished", Room: room,
		Identity: joined["v0"].Participant.Identity, TrackSource: domain.SourceScreen, CreatedAt: clock}); err != nil {
		t.Fatal(err)
	}
	if cur, _ := svc.Current(ctx, "iss", "v0"); cur == nil || cur.Screen {
		t.Fatal("track_unpublished must free the screen slot")
	}

	// 6. Moderator stop-camera (needs MUTE_MEMBERS) + audit.
	az.deny[us["v9"]] = map[string]bool{voice.PermMute: true}
	if _, err := svc.Moderate(ctx, "iss", "v9", ch, us["v2"], voice.ActStopCamera); !errors.Is(err, voice.ErrForbidden) {
		t.Fatalf("stop-camera without permission: %v", err)
	}
	var cameraUser string
	for i := 0; i < 12; i++ {
		if cur, _ := svc.Current(ctx, "iss", fmt.Sprintf("v%d", i)); cur != nil && cur.Camera {
			cameraUser = fmt.Sprintf("v%d", i)
			break
		}
	}
	if p, err := svc.Moderate(ctx, "iss", "v10", ch, us[cameraUser], voice.ActStopCamera); err != nil || p.Camera {
		t.Fatalf("stop-camera: %+v %v", p, err)
	}
	if g := rm.grants[joined[cameraUser].Participant.Identity]; g.Camera {
		t.Fatal("stopped camera must lose the SFU grant")
	}
	var audits int
	_ = pool.QueryRow(ctx, `SELECT count(*) FROM media.media_moderation_actions WHERE action = 'STOP_CAMERA'`).Scan(&audits)
	if audits != 1 {
		t.Fatalf("stop-camera audit rows: %d", audits)
	}

	// 7. Reconciler: a slot with no published track past the grace is freed;
	// one with a live track stays.
	var live, ghost string
	for i := 0; i < 12; i++ {
		sub := fmt.Sprintf("v%d", i)
		if cur, _ := svc.Current(ctx, "iss", sub); cur != nil && cur.Camera {
			if live == "" {
				live = sub
			} else if ghost == "" {
				ghost = sub
			}
		}
	}
	rm.video[room] = map[string]map[string]bool{joined[live].Participant.Identity: {domain.SourceCamera: true}}
	present := map[string]string{}
	for sub, r := range joined {
		present[r.Participant.Identity] = "PA_" + sub // everyone is connected at the SFU
	}
	rm.present[room] = present
	clock = clock.Add(voice.SlotGrace + time.Second)
	svc.Reconcile(ctx)
	if cur, _ := svc.Current(ctx, "iss", live); cur == nil || !cur.Camera {
		t.Fatal("a slot with a live track must stay")
	}
	if cur, _ := svc.Current(ctx, "iss", ghost); cur == nil || cur.Camera {
		t.Fatal("a slot without a track must be freed by the reconciler")
	}

	// 8. Leaving drops the slots (and the event says so).
	if err := svc.Leave(ctx, "iss", live); err != nil {
		t.Fatal(err)
	}
	var left int
	_ = pool.QueryRow(ctx, `SELECT count(*) FROM media.media_publish_slots WHERE participant_id = $1`, joined[live].Participant.ID).Scan(&left)
	if left != 0 {
		t.Fatalf("slots after leave: %d", left)
	}
	last := pb.evs[len(pb.evs)-1]
	if last.UserID != us[live] || last.Camera {
		t.Fatalf("leave event must show camera off: %+v", last)
	}
}

// The call timer: active_since is set when a room opens, kept while people
// come and go, and restarts when someone joins a room that had become empty.
func TestRoomActiveSince(t *testing.T) {
	pool := migrated(t)
	ctx := context.Background()
	ch := uuid.Must(uuid.NewV7())
	az := &authz{voice: map[uuid.UUID]bool{ch: true}, deny: map[uuid.UUID]map[string]bool{}}
	us := users{"t1": uuid.Must(uuid.NewV7()), "t2": uuid.Must(uuid.NewV7())}
	clock := time.Now().UTC().Truncate(time.Millisecond)
	svc := &voice.Service{Users: us, Authz: az, Store: &postgres.Store{Pool: pool}, Rooms: &rooms{present: map[string]map[string]string{}},
		Tokens: tokens{}, Publisher: &pub{}, PublicURL: "ws://rtc.localhost", Now: func() time.Time { return clock }}
	first, err := svc.Join(ctx, "iss", "t1", ch, uuid.Must(uuid.NewV7()), "t1")
	if err != nil {
		t.Fatal(err)
	}
	start := first.Participant.RoomActiveSince
	if !start.Equal(clock) {
		t.Fatalf("active_since on open: %v want %v", start, clock)
	}
	clock = clock.Add(30 * time.Second)
	second, err := svc.Join(ctx, "iss", "t2", ch, uuid.Must(uuid.NewV7()), "t2")
	if err != nil || !second.Participant.RoomActiveSince.Equal(start) {
		t.Fatalf("a second person keeps the start: %v %v", second.Participant.RoomActiveSince, err)
	}
	_ = svc.Leave(ctx, "iss", "t1")
	_ = svc.Leave(ctx, "iss", "t2")
	clock = clock.Add(10 * time.Second) // empty, still inside the close grace
	again, err := svc.Join(ctx, "iss", "t1", ch, uuid.Must(uuid.NewV7()), "t1")
	if err != nil {
		t.Fatal(err)
	}
	if again.Session.ID != first.Session.ID {
		t.Fatal("same session expected inside the grace period")
	}
	if !again.Participant.RoomActiveSince.Equal(clock) {
		t.Fatalf("rejoining an empty room restarts the timer: %v want %v", again.Participant.RoomActiveSince, clock)
	}
}

// Home "Happening now" and Discover "Live now" (GL-ADR-033): counts only.
func TestOccupancyAndLive(t *testing.T) {
	pool := migrated(t)
	ctx := context.Background()
	pubCh, priv := uuid.Must(uuid.NewV7()), uuid.Must(uuid.NewV7())
	az := &authz{voice: map[uuid.UUID]bool{pubCh: true, priv: true}, deny: map[uuid.UUID]map[string]bool{},
		private: map[uuid.UUID]bool{priv: true}}
	us := users{"o1": uuid.Must(uuid.NewV7()), "o2": uuid.Must(uuid.NewV7()), "o3": uuid.Must(uuid.NewV7()), "outsider": uuid.Must(uuid.NewV7())}
	svc := &voice.Service{Users: us, Authz: az, Store: &postgres.Store{Pool: pool}, Rooms: &rooms{present: map[string]map[string]string{}},
		Tokens: tokens{}, Publisher: &pub{}, PublicURL: "ws://rtc.localhost"}
	for _, j := range []struct {
		sub string
		ch  uuid.UUID
	}{{"o1", pubCh}, {"o2", pubCh}, {"o3", priv}} {
		if _, err := svc.Join(ctx, "iss", j.sub, j.ch, uuid.Must(uuid.NewV7()), j.sub); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := svc.Publish(ctx, "iss", "o1", domain.SourceCamera); err != nil {
		t.Fatal(err)
	}
	occ, err := svc.Occupancy(ctx, "iss", "o1", []uuid.UUID{pubCh, priv})
	if err != nil || len(occ) != 2 {
		t.Fatalf("occupancy: %+v %v", occ, err)
	}
	if occ[0].ChannelID != pubCh || occ[0].Participants != 2 || occ[0].Cameras != 1 {
		t.Fatalf("busiest first with camera count: %+v", occ[0])
	}
	az.deny[us["outsider"]] = map[string]bool{voice.PermView: true}
	if occ, _ := svc.Occupancy(ctx, "iss", "outsider", []uuid.UUID{pubCh, priv}); len(occ) != 0 {
		t.Fatalf("rooms the caller cannot view are dropped: %+v", occ)
	}
	liveRows, err := svc.Live(ctx, 10)
	if err != nil || len(liveRows) != 1 || liveRows[0].ChannelID != pubCh {
		t.Fatalf("live lists only guest-visible rooms: %+v %v", liveRows, err)
	}
}
