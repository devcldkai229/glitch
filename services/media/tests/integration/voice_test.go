package integration_test

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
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
		c, err = tcpostgres.Run(ctx, "postgres:16-alpine",
			tcpostgres.WithDatabase("glitch"), tcpostgres.WithUsername("glitch"), tcpostgres.WithPassword("glitch"),
			testcontainers.WithWaitStrategy(wait.ForLog("database system is ready to accept connections").WithOccurrence(2).WithStartupTimeout(60*time.Second)))
	}()
	if err != nil {
		t.Skipf("postgres container unavailable: %v", err)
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
	errDown bool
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
}

func (r *rooms) EnsureRoom(context.Context, string, int) error { return nil }
func (r *rooms) RemoveParticipant(_ context.Context, _, id string) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.removed = append(r.removed, id)
	return nil
}
func (r *rooms) SetPermission(context.Context, string, string, bool, bool) error { return nil }
func (r *rooms) DeleteRoom(context.Context, string) error                        { return nil }
func (r *rooms) ListIdentities(_ context.Context, room string) (map[string]string, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.present[room], nil
}

type tokens struct{}

func (tokens) Participant(room, identity, _ string, _ bool, _ time.Duration) (string, error) {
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
