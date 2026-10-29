package integration_test

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	_ "github.com/jackc/pgx/v5/stdlib"
	"github.com/pressly/goose/v3"

	pgadapter "github.com/devcldkai229/glitch/services/identity/internal/adapters/outbound/postgres"
	"github.com/devcldkai229/glitch/services/identity/internal/application/getuserstatus"
	"github.com/devcldkai229/glitch/services/identity/internal/application/requestdeletion"
	"github.com/devcldkai229/glitch/services/identity/internal/application/resolvebatch"
	"github.com/devcldkai229/glitch/services/identity/internal/application/syncprofile"
	"github.com/devcldkai229/glitch/services/identity/internal/domain/accountdeletion"
	"github.com/devcldkai229/glitch/services/identity/internal/domain/userprofile"
	"github.com/devcldkai229/glitch/services/identity/migrations"
)

func TestDeletion_AcceptIdempotentConflictOutbox(t *testing.T) {
	dsn, cleanup := startPostgres(t)
	t.Cleanup(cleanup)
	sqlDB, profileRepo := migrateAndRepo(t, dsn)
	db := mustOpenDB(t, dsn)
	delRepo := pgadapter.NewDeletionRepo(db)
	prefRepo := pgadapter.NewPreferenceRepo(db)

	ctx := context.Background()
	syncH := &syncprofile.Handler{Repo: profileRepo, Preferences: prefRepo}
	alice, err := syncH.Handle(ctx, syncprofile.Input{
		Issuer: "https://cognito-idp.example.com/pool", Subject: "sub-del-a", PreferredHandle: "dela",
	})
	if err != nil {
		t.Fatal(err)
	}

	h := &requestdeletion.Handler{Profiles: profileRepo, Deletions: delRepo, GraceDays: 30}
	key := uuid.Must(uuid.NewV7())

	var wg sync.WaitGroup
	errs := make(chan error, 8)
	results := make(chan requestdeletion.Result, 8)
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			out, err := h.Handle(ctx, requestdeletion.Input{
				Issuer: alice.OIDCIssuer, Subject: alice.OIDCSubject, IdempotencyKey: key,
			})
			errs <- err
			if err == nil {
				results <- out
			}
		}()
	}
	wg.Wait()
	close(errs)
	close(results)
	for err := range errs {
		if err != nil {
			t.Fatalf("concurrent: %v", err)
		}
	}
	var created int
	var firstID uuid.UUID
	for r := range results {
		if firstID == uuid.Nil {
			firstID = r.Request.ID
		}
		if r.Request.ID != firstID {
			t.Fatal("multiple request ids for same key")
		}
		if r.Created {
			created++
		}
	}
	if created != 1 {
		t.Fatalf("created count=%d", created)
	}

	var n int
	if err := sqlDB.QueryRow(
		`SELECT COUNT(*) FROM identity.account_deletion_requests WHERE user_id = $1`, alice.ID,
	).Scan(&n); err != nil {
		t.Fatal(err)
	}
	if n != 1 {
		t.Fatalf("rows=%d", n)
	}
	if err := sqlDB.QueryRow(
		`SELECT COUNT(*) FROM identity.outbox_events WHERE event_type = $1 AND aggregate_id = $2`,
		"identity.user.deletion_requested", firstID,
	).Scan(&n); err != nil {
		t.Fatal(err)
	}
	if n != 1 {
		t.Fatalf("outbox=%d", n)
	}

	p, err := profileRepo.FindByID(ctx, alice.ID)
	if err != nil || p.Status != userprofile.UserStatusDeletionPending {
		t.Fatalf("profile=%+v err=%v", p, err)
	}

	_, err = h.Handle(ctx, requestdeletion.Input{
		Issuer: alice.OIDCIssuer, Subject: alice.OIDCSubject, IdempotencyKey: uuid.Must(uuid.NewV7()),
	})
	if !errors.Is(err, requestdeletion.ErrConflict) {
		t.Fatalf("second key err=%v", err)
	}

	assertIndexScan(t, sqlDB,
		`EXPLAIN (FORMAT TEXT)
		 SELECT id FROM identity.account_deletion_requests
		 WHERE state = 'SCHEDULED' AND scheduled_for <= now()`,
		nil,
		"idx_account_deletion_due",
	)
	assertIndexScan(t, sqlDB,
		`EXPLAIN (FORMAT TEXT)
		 SELECT id FROM identity.account_deletion_requests
		 WHERE user_id = $1 AND state IN ('REQUESTED','SCHEDULED','PROCESSING','PAUSED_LEGAL_HOLD')`,
		[]any{alice.ID},
		"uq_account_deletion_open_user",
	)
	assertIndexScan(t, sqlDB,
		`EXPLAIN (FORMAT TEXT)
		 SELECT id FROM identity.account_deletion_requests
		 WHERE user_id = $1 AND idempotency_key = $2`,
		[]any{alice.ID, key},
		"uq_account_deletion_idempotency",
	)
}

func TestDeletion_OutboxFailureRollsBack(t *testing.T) {
	dsn, cleanup := startPostgres(t)
	t.Cleanup(cleanup)
	sqlDB, err := sql.Open("pgx", dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = sqlDB.Close() })
	if err := goose.SetDialect("postgres"); err != nil {
		t.Fatal(err)
	}
	goose.SetBaseFS(migrations.Files)
	goose.SetTableName("identity.goose_db_version")
	if _, err := sqlDB.Exec(`CREATE SCHEMA IF NOT EXISTS identity`); err != nil {
		t.Fatal(err)
	}
	if err := goose.Up(sqlDB, "."); err != nil {
		t.Fatal(err)
	}

	db, err := pgadapter.Open(context.Background(), pgadapter.OpenConfig{DatabaseURL: dsn, MaxConns: 4})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(db.Close)
	profileRepo := pgadapter.NewProfileRepo(db)
	delRepo := pgadapter.NewDeletionRepo(db)

	now := time.Now().UTC()
	uid := uuid.Must(uuid.NewV7())
	p := userprofile.Profile{
		ID: uid, OIDCIssuer: "https://cognito-idp.example.com/pool", OIDCSubject: "sub-del-roll",
		Handle: "delroll", HandleNormalized: "delroll", DisplayName: "Del",
		AvatarKind: userprofile.AvatarKindNone, Status: userprofile.UserStatusActive,
		ProfileVisibility: userprofile.VisibilityPublic, CreatedAt: now, UpdatedAt: now, Version: 1,
	}
	if err := profileRepo.Create(context.Background(), p); err != nil {
		t.Fatal(err)
	}

	if _, err := sqlDB.Exec(`ALTER TABLE identity.outbox_events RENAME TO outbox_events_bak`); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_, _ = sqlDB.Exec(`ALTER TABLE identity.outbox_events_bak RENAME TO outbox_events`)
	})

	h := &requestdeletion.Handler{Profiles: profileRepo, Deletions: delRepo, GraceDays: 7}
	_, err = h.Handle(context.Background(), requestdeletion.Input{
		Issuer: p.OIDCIssuer, Subject: p.OIDCSubject, IdempotencyKey: uuid.Must(uuid.NewV7()),
	})
	if err == nil {
		t.Fatal("expected outbox failure")
	}
	var n int
	if err := sqlDB.QueryRow(`SELECT COUNT(*) FROM identity.account_deletion_requests WHERE user_id = $1`, uid).Scan(&n); err != nil {
		t.Fatal(err)
	}
	if n != 0 {
		t.Fatalf("rollback failed rows=%d", n)
	}
	after, err := profileRepo.FindByID(context.Background(), uid)
	if err != nil || after.Status != userprofile.UserStatusActive {
		t.Fatalf("status rollback=%+v err=%v", after, err)
	}
}

func TestInternal_ResolveBatchAndStatus(t *testing.T) {
	dsn, cleanup := startPostgres(t)
	t.Cleanup(cleanup)
	_, profileRepo := migrateAndRepo(t, dsn)
	prefRepo := pgadapter.NewPreferenceRepo(mustOpenDB(t, dsn))
	ctx := context.Background()
	syncH := &syncprofile.Handler{Repo: profileRepo, Preferences: prefRepo}
	a, err := syncH.Handle(ctx, syncprofile.Input{
		Issuer: "https://cognito-idp.example.com/pool", Subject: "sub-int-a", PreferredHandle: "inta",
	})
	if err != nil {
		t.Fatal(err)
	}
	b, err := syncH.Handle(ctx, syncprofile.Input{
		Issuer: "https://cognito-idp.example.com/pool", Subject: "sub-int-b", PreferredHandle: "intb",
	})
	if err != nil {
		t.Fatal(err)
	}
	missing := uuid.Must(uuid.NewV7())

	batch := &resolvebatch.Handler{Profiles: profileRepo}
	items, err := batch.Handle(ctx, []uuid.UUID{b.ID, a.ID, b.ID, missing})
	if err != nil {
		t.Fatal(err)
	}
	if len(items) != 4 || !items[0].Found || items[0].Handle != "intb" || items[3].Found {
		t.Fatalf("items=%+v", items)
	}

	statusH := &getuserstatus.Handler{Profiles: profileRepo}
	st, err := statusH.Handle(ctx, a.ID)
	if err != nil || st.Status != string(userprofile.UserStatusActive) {
		t.Fatalf("status=%+v err=%v", st, err)
	}
	_, err = statusH.Handle(ctx, missing)
	if !errors.Is(err, getuserstatus.ErrNotFound) {
		t.Fatalf("missing=%v", err)
	}

	raw, _ := json.Marshal(st)
	if string(raw) != "" && (contains(string(raw), "status_reason") || contains(string(raw), "oidc")) {
		t.Fatalf("leak=%s", raw)
	}
	_ = accountdeletion.StateScheduled
}

func contains(s, sub string) bool {
	return len(s) >= len(sub) && (s == sub || len(sub) == 0 ||
		func() bool {
			for i := 0; i+len(sub) <= len(s); i++ {
				if s[i:i+len(sub)] == sub {
					return true
				}
			}
			return false
		}())
}
