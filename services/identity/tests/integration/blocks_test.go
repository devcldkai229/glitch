package integration_test

import (
	"context"
	"database/sql"
	"encoding/json"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	_ "github.com/jackc/pgx/v5/stdlib"
	"github.com/pressly/goose/v3"

	pgadapter "github.com/devcldkai229/glitch/services/identity/internal/adapters/outbound/postgres"
	"github.com/devcldkai229/glitch/services/identity/internal/application/createblock"
	"github.com/devcldkai229/glitch/services/identity/internal/application/listblocks"
	"github.com/devcldkai229/glitch/services/identity/internal/application/syncprofile"
	"github.com/devcldkai229/glitch/services/identity/internal/application/unblock"
	"github.com/devcldkai229/glitch/services/identity/internal/domain/userprofile"
	"github.com/devcldkai229/glitch/services/identity/migrations"
)

func TestBlocks_UniqueConcurrentUpsertOutboxAndList(t *testing.T) {
	dsn, cleanup := startPostgres(t)
	t.Cleanup(cleanup)
	_, profileRepo := migrateAndRepo(t, dsn)
	db := mustOpenDB(t, dsn)
	blockRepo := pgadapter.NewBlockRepo(db)
	prefRepo := pgadapter.NewPreferenceRepo(db)

	ctx := context.Background()
	syncH := &syncprofile.Handler{Repo: profileRepo, Preferences: prefRepo}
	alice, err := syncH.Handle(ctx, syncprofile.Input{
		Issuer: "https://cognito-idp.example.com/pool", Subject: "sub-alice-b", PreferredHandle: "aliceb",
	})
	if err != nil {
		t.Fatalf("alice: %v", err)
	}
	bob, err := syncH.Handle(ctx, syncprofile.Input{
		Issuer: "https://cognito-idp.example.com/pool", Subject: "sub-bob-b", PreferredHandle: "bobb",
	})
	if err != nil {
		t.Fatalf("bob: %v", err)
	}

	createH := &createblock.Handler{Profiles: profileRepo, Blocks: blockRepo}
	var wg sync.WaitGroup
	errs := make(chan error, 8)
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, err := createH.Handle(ctx, createblock.Input{
				Issuer: alice.OIDCIssuer, Subject: alice.OIDCSubject, BlockedUserID: bob.ID,
			})
			errs <- err
		}()
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		if err != nil {
			t.Fatalf("concurrent upsert: %v", err)
		}
	}

	sqlDB, err := sql.Open("pgx", dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = sqlDB.Close() })

	var n int
	if err := sqlDB.QueryRow(
		`SELECT COUNT(*) FROM identity.user_blocks WHERE blocker_user_id = $1 AND blocked_user_id = $2`,
		alice.ID, bob.ID,
	).Scan(&n); err != nil {
		t.Fatal(err)
	}
	if n != 1 {
		t.Fatalf("unique rows=%d", n)
	}

	var outboxN int
	if err := sqlDB.QueryRow(
		`SELECT COUNT(*) FROM identity.outbox_events WHERE event_type = $1 AND aggregate_id = $2`,
		"identity.user.blocked", alice.ID,
	).Scan(&outboxN); err != nil {
		t.Fatal(err)
	}
	if outboxN != 1 {
		t.Fatalf("blocked outbox=%d want 1", outboxN)
	}

	assertIndexScan(t, sqlDB,
		`EXPLAIN (FORMAT TEXT) SELECT id FROM identity.user_blocks
		 WHERE blocker_user_id = $1 AND blocked_user_id = $2`,
		[]any{alice.ID, bob.ID},
		"uq_user_blocks",
	)

	listH := &listblocks.Handler{Profiles: profileRepo, Blocks: blockRepo}
	page, err := listH.Handle(ctx, listblocks.Input{
		Issuer: alice.OIDCIssuer, Subject: alice.OIDCSubject, Limit: 20,
	})
	if err != nil {
		t.Fatalf("list: %v", err)
	}
	if len(page.Items) != 1 || page.Items[0].Handle != "bobb" {
		t.Fatalf("list=%+v", page)
	}

	delH := &unblock.Handler{Profiles: profileRepo, Blocks: blockRepo}
	if err := delH.Handle(ctx, unblock.Input{
		Issuer: alice.OIDCIssuer, Subject: alice.OIDCSubject, BlockedUserID: bob.ID,
	}); err != nil {
		t.Fatal(err)
	}
	if err := delH.Handle(ctx, unblock.Input{
		Issuer: alice.OIDCIssuer, Subject: alice.OIDCSubject, BlockedUserID: bob.ID,
	}); err != nil {
		t.Fatal(err)
	}
	var unblocked int
	if err := sqlDB.QueryRow(
		`SELECT COUNT(*) FROM identity.outbox_events WHERE event_type = $1 AND aggregate_id = $2`,
		"identity.user.unblocked", alice.ID,
	).Scan(&unblocked); err != nil {
		t.Fatal(err)
	}
	if unblocked != 1 {
		t.Fatalf("unblocked outbox=%d", unblocked)
	}
}

func TestBlocks_OutboxFailureRollsBack(t *testing.T) {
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
	blockRepo := pgadapter.NewBlockRepo(db)

	now := time.Now().UTC()
	aliceID := uuid.Must(uuid.NewV7())
	bobID := uuid.Must(uuid.NewV7())
	for _, p := range []userprofile.Profile{
		{
			ID: aliceID, OIDCIssuer: "https://cognito-idp.example.com/pool", OIDCSubject: "sub-roll-a",
			Handle: "rolla", HandleNormalized: "rolla", DisplayName: "A",
			AvatarKind: userprofile.AvatarKindNone, Status: userprofile.UserStatusActive,
			ProfileVisibility: userprofile.VisibilityPublic, CreatedAt: now, UpdatedAt: now, Version: 1,
		},
		{
			ID: bobID, OIDCIssuer: "https://cognito-idp.example.com/pool", OIDCSubject: "sub-roll-b",
			Handle: "rollb", HandleNormalized: "rollb", DisplayName: "B",
			AvatarKind: userprofile.AvatarKindNone, Status: userprofile.UserStatusActive,
			ProfileVisibility: userprofile.VisibilityPublic, CreatedAt: now, UpdatedAt: now, Version: 1,
		},
	} {
		if err := profileRepo.Create(context.Background(), p); err != nil {
			t.Fatal(err)
		}
	}

	if _, err := sqlDB.Exec(`ALTER TABLE identity.outbox_events RENAME TO outbox_events_bak`); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_, _ = sqlDB.Exec(`ALTER TABLE identity.outbox_events_bak RENAME TO outbox_events`)
	})

	createH := &createblock.Handler{Profiles: profileRepo, Blocks: blockRepo}
	_, err = createH.Handle(context.Background(), createblock.Input{
		Issuer: "https://cognito-idp.example.com/pool", Subject: "sub-roll-a", BlockedUserID: bobID,
	})
	if err == nil {
		t.Fatal("expected outbox failure")
	}
	var n int
	if err := sqlDB.QueryRow(
		`SELECT COUNT(*) FROM identity.user_blocks WHERE blocker_user_id = $1`, aliceID,
	).Scan(&n); err != nil {
		t.Fatal(err)
	}
	if n != 0 {
		t.Fatalf("rollback failed rows=%d", n)
	}
}

func TestBlocks_ListExplainPredicate(t *testing.T) {
	dsn, cleanup := startPostgres(t)
	t.Cleanup(cleanup)
	sqlDB, profileRepo := migrateAndRepo(t, dsn)
	db := mustOpenDB(t, dsn)
	blockRepo := pgadapter.NewBlockRepo(db)
	prefRepo := pgadapter.NewPreferenceRepo(db)
	ctx := context.Background()
	syncH := &syncprofile.Handler{Repo: profileRepo, Preferences: prefRepo}
	alice, err := syncH.Handle(ctx, syncprofile.Input{
		Issuer: "https://cognito-idp.example.com/pool", Subject: "sub-explain-a", PreferredHandle: "expla",
	})
	if err != nil {
		t.Fatal(err)
	}
	bob, err := syncH.Handle(ctx, syncprofile.Input{
		Issuer: "https://cognito-idp.example.com/pool", Subject: "sub-explain-b", PreferredHandle: "explb",
	})
	if err != nil {
		t.Fatal(err)
	}
	createH := &createblock.Handler{Profiles: profileRepo, Blocks: blockRepo}
	if _, err := createH.Handle(ctx, createblock.Input{
		Issuer: alice.OIDCIssuer, Subject: alice.OIDCSubject, BlockedUserID: bob.ID,
	}); err != nil {
		t.Fatal(err)
	}

	// Document list plan: UNIQUE(blocker, blocked) supports equality; filter/sort may Seq Scan at low cardinality.
	rows, err := sqlDB.Query(
		`EXPLAIN (FORMAT TEXT)
		 SELECT id, created_at FROM identity.user_blocks
		 WHERE blocker_user_id = $1
		   AND (expires_at IS NULL OR expires_at > now())
		 ORDER BY created_at DESC, id DESC
		 LIMIT 20`,
		alice.ID,
	)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var plan string
	for rows.Next() {
		var line string
		if err := rows.Scan(&line); err != nil {
			t.Fatal(err)
		}
		plan += line + "\n"
	}
	if plan == "" {
		t.Fatal("empty explain")
	}
	t.Logf("list plan:\n%s", plan)

	var payload []byte
	if err := sqlDB.QueryRow(
		`SELECT payload FROM identity.outbox_events WHERE event_type = $1 AND aggregate_id = $2 LIMIT 1`,
		"identity.user.blocked", alice.ID,
	).Scan(&payload); err != nil {
		t.Fatal(err)
	}
	var body map[string]any
	_ = json.Unmarshal(payload, &body)
	if body["blocked_user_id"] == nil || body["blocker_user_id"] == nil {
		t.Fatalf("payload=%v", body)
	}
}
