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
		p := userprofile.Profile{ID: uuid.Must(uuid.NewV7()), OIDCIssuer: "https://auth.glitch.test", OIDCSubject: sub,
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

	// Local auth accounts (subject = account id): the erased one must go.
	account := func(email string) string {
		id := uuid.Must(uuid.NewV7())
		if _, err := sqlDB.Exec(`INSERT INTO identity.auth_accounts (id, email, email_normalized, password_hash, email_verified_at, created_at, updated_at)
			VALUES ($1, $2, $2, 'x', now(), now(), now())`, id, email); err != nil {
			t.Fatal(err)
		}
		if _, err := sqlDB.Exec(`INSERT INTO identity.auth_refresh_tokens (id, account_id, family_id, token_hash, auth_time, expires_at)
			VALUES ($1, $2, $1, $3, now(), now() + interval '1 day')`, uuid.Must(uuid.NewV7()), id, []byte(email+"-refresh-token-hash-32bytes!!")); err != nil {
			t.Fatal(err)
		}
		return id.String()
	}
	gone := mk(account("gone@example.com"), "gonegirl")
	held := mk(account("held@example.com"), "heldone")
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
	// Credentials are gone for the erased user only (cascade to refresh tokens).
	var accounts, tokens int
	_ = sqlDB.QueryRow(`SELECT count(*) FROM identity.auth_accounts WHERE email IN ('gone@example.com', 'held@example.com')`).Scan(&accounts)
	_ = sqlDB.QueryRow(`SELECT count(*) FROM identity.auth_refresh_tokens`).Scan(&tokens)
	if accounts != 1 || tokens != 1 {
		t.Fatalf("after erasure: accounts=%d tokens=%d, want only the held user's", accounts, tokens)
	}
	var heldLeft int
	_ = sqlDB.QueryRow(`SELECT count(*) FROM identity.auth_accounts WHERE email = 'held@example.com'`).Scan(&heldLeft)
	if heldLeft != 1 {
		t.Fatal("a held user's account must stay")
	}

	// A scheduled (not yet due) request is cancellable; the profile is ACTIVE.
	out, err := dels.Cancel(ctx, later.ID, now)
	if err != nil || out.State != accountdeletion.StateCancelled {
		t.Fatalf("cancel: %+v %v", out, err)
	}
	if got, _ := pg.FindByID(ctx, later.ID); got.Status != userprofile.UserStatusActive {
		t.Fatalf("after cancel: %s", got.Status)
	}
}
