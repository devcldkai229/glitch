package integration_test

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"github.com/google/uuid"

	pgadapter "github.com/devcldkai229/glitch/services/identity/internal/adapters/outbound/postgres"
	"github.com/devcldkai229/glitch/services/identity/internal/application/erasure"
	"github.com/devcldkai229/glitch/services/identity/internal/domain/accountdeletion"
	"github.com/devcldkai229/glitch/services/identity/internal/domain/userprofile"
	"github.com/devcldkai229/glitch/services/identity/internal/ports"
)

type recEvict struct{ handles []string }

func (r *recEvict) EvictProfile(_ context.Context, before userprofile.Profile) {
	r.handles = append(r.handles, before.HandleNormalized)
}

// Due request → PROCESSING with 4 steps → completions (one replayed, one
// spoofed) → DELETED profile with a freed handle. Legal hold is never
// claimed; a scheduled request can be cancelled, a processing one cannot.
func TestErasureSaga(t *testing.T) {
	dsn, cleanup := startPostgres(t)
	t.Cleanup(cleanup)
	sqlDB, pg := migrateAndRepo(t, dsn)
	ctx := context.Background()
	db, err := pgadapter.Open(ctx, pgadapter.OpenConfig{DatabaseURL: dsn, MaxConns: 4})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(db.Close)
	dels := pgadapter.NewDeletionRepo(db)

	now := time.Now().UTC().Truncate(time.Microsecond)
	mk := func(sub, handle string) userprofile.Profile {
		p := userprofile.Profile{ID: uuid.Must(uuid.NewV7()), OIDCIssuer: "https://cognito-idp.example.com/pool", OIDCSubject: sub,
			Handle: handle, HandleNormalized: handle, DisplayName: handle, AvatarKind: userprofile.AvatarKindNone,
			Status: userprofile.UserStatusActive, ProfileVisibility: userprofile.VisibilityPublic, CreatedAt: now, UpdatedAt: now, Version: 1}
		seedProfile(t, pg, p)
		return p
	}
	request := func(p userprofile.Profile, scheduled time.Time) uuid.UUID {
		id := uuid.Must(uuid.NewV7())
		req := accountdeletion.Request{ID: id, UserID: p.ID, RequestedAt: now, ScheduledFor: &scheduled,
			State: accountdeletion.StateScheduled, IdempotencyKey: uuid.Must(uuid.NewV7()), CreatedAt: now, UpdatedAt: now, Version: 1}
		if _, _, err := dels.CreateOrGet(ctx, req, &ports.DeletionRequestedPayload{UserID: p.ID, RequestID: id, ScheduledFor: scheduled, OccurredAt: now}); err != nil {
			t.Fatal(err)
		}
		return id
	}

	gone := mk("sub-gone", "gonegirl")
	held := mk("sub-held", "heldone")
	later := mk("sub-later", "laterone")
	goneReq := request(gone, now.Add(-time.Minute))
	heldReq := request(held, now.Add(-time.Minute))
	request(later, now.Add(24*time.Hour))
	if _, err := sqlDB.Exec(`UPDATE identity.account_deletion_requests SET legal_hold = true WHERE id = $1`, heldReq); err != nil {
		t.Fatal(err)
	}

	ev := &recEvict{}
	p := &erasure.Processor{Store: dels, Profiles: pg, Evict: ev, Owner: "test-worker", Now: func() time.Time { return now }}
	started, err := p.StartDue(ctx)
	if err != nil || started != 1 {
		t.Fatalf("start: %d %v (only the due, unheld request)", started, err)
	}
	var startedEvents int
	_ = sqlDB.QueryRow(`SELECT count(*) FROM identity.outbox_events WHERE event_type = 'identity.user.deletion_started'`).Scan(&startedEvents)
	if startedEvents != 1 {
		t.Fatalf("deletion_started events: %d", startedEvents)
	}
	if again, _ := p.StartDue(ctx); again != 0 {
		t.Fatal("a started request must not start twice")
	}

	// The processing request can no longer be cancelled.
	if _, err := dels.Cancel(ctx, gone.ID, now); err != pgadapter.ErrDeletionNotCancellable {
		t.Fatalf("cancel while processing: %v", err)
	}

	msg := func(eventType string, svc string) []byte {
		b, _ := json.Marshal(map[string]any{"event_type": eventType, "payload": map[string]any{
			"user_id": gone.ID, "request_id": goneReq, "service": svc}})
		return b
	}
	// A service may only confirm its own step.
	if err := p.HandleMessage(ctx, msg("community.user_erasure_completed", "messaging")); err != nil {
		t.Fatal(err)
	}
	for _, svc := range []string{"messaging", "community", "notification"} {
		if err := p.HandleMessage(ctx, msg(svc+".user_erasure_completed", svc)); err != nil {
			t.Fatal(err)
		}
		_ = p.HandleMessage(ctx, msg(svc+".user_erasure_completed", svc)) // replay
	}
	if got, _ := pg.FindByID(ctx, gone.ID); got.Status != userprofile.UserStatusDeletionPending {
		t.Fatalf("not final before the last step: %s", got.Status)
	}
	if err := p.HandleMessage(ctx, msg("subscription.user_erasure_completed", "subscription")); err != nil {
		t.Fatal(err)
	}
	var state, name string
	var deletedAt *time.Time
	if err := sqlDB.QueryRow(`SELECT r.state, p.display_name, p.deleted_at FROM identity.account_deletion_requests r
	                           JOIN identity.user_profiles p ON p.id = r.user_id WHERE r.id = $1`, goneReq).Scan(&state, &name, &deletedAt); err != nil {
		t.Fatal(err)
	}
	if state != "COMPLETED" || name != pgadapter.DeletedDisplayName || deletedAt == nil {
		t.Fatalf("finalised: state=%s name=%q deleted_at=%v", state, name, deletedAt)
	}
	if len(ev.handles) != 1 || ev.handles[0] != "gonegirl" {
		t.Fatalf("cache eviction of the old handle: %v", ev.handles)
	}
	// The handle is free again.
	mk("sub-new", "gonegirl")

	// A scheduled (not yet due) request is cancellable; the profile is ACTIVE.
	out, err := dels.Cancel(ctx, later.ID, now)
	if err != nil || out.State != accountdeletion.StateCancelled {
		t.Fatalf("cancel: %+v %v", out, err)
	}
	if got, _ := pg.FindByID(ctx, later.ID); got.Status != userprofile.UserStatusActive {
		t.Fatalf("after cancel: %s", got.Status)
	}
}
