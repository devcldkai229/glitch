package integration_test

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"
	_ "github.com/jackc/pgx/v5/stdlib"
	"github.com/pressly/goose/v3"

	pgadapter "github.com/devcldkai229/glitch/services/identity/internal/adapters/outbound/postgres"
	"github.com/devcldkai229/glitch/services/identity/internal/application/getpreferences"
	"github.com/devcldkai229/glitch/services/identity/internal/application/syncprofile"
	"github.com/devcldkai229/glitch/services/identity/internal/application/updatepreferences"
	"github.com/devcldkai229/glitch/services/identity/internal/domain/userprofile"
	"github.com/devcldkai229/glitch/services/identity/migrations"
)

func TestPreferences_EnsureUniqueAndOptimisticUpdate(t *testing.T) {
	dsn, cleanup := startPostgres(t)
	t.Cleanup(cleanup)
	_, profileRepo := migrateAndRepo(t, dsn)
	prefRepo := pgadapter.NewPreferenceRepo(mustOpenDB(t, dsn))

	ctx := context.Background()
	syncH := &syncprofile.Handler{Repo: profileRepo, Preferences: prefRepo}
	p, err := syncH.Handle(ctx, syncprofile.Input{
		Issuer: "https://cognito-idp.example.com/pool", Subject: "sub-prefs", PreferredHandle: "prefuser",
	})
	if err != nil {
		t.Fatalf("sync: %v", err)
	}

	getH := &getpreferences.Handler{Profiles: profileRepo, Preferences: prefRepo}
	prefs, err := getH.Handle(ctx, getpreferences.Input{Issuer: p.OIDCIssuer, Subject: p.OIDCSubject})
	if err != nil {
		t.Fatalf("get: %v", err)
	}
	if prefs.AllowModelTraining || prefs.Version != 1 {
		t.Fatalf("prefs=%+v", prefs)
	}

	// Idempotent ensure
	if err := prefRepo.CreateDefaults(ctx, p.ID); err != nil {
		t.Fatalf("create defaults again: %v", err)
	}

	upd := &updatepreferences.Handler{
		Profiles: profileRepo, Preferences: prefRepo, PrivacyPolicyVersion: "2026-int",
	}
	on := true
	out, err := upd.Handle(ctx, updatepreferences.Input{
		Issuer: p.OIDCIssuer, Subject: p.OIDCSubject, Version: prefs.Version, AllowDiscovery: &on,
	})
	if err != nil {
		t.Fatalf("patch: %v", err)
	}
	if out.Version != 2 || !out.AllowDiscovery || out.ConsentUpdatedAt == nil {
		t.Fatalf("after patch=%+v", out)
	}

	_, err = upd.Handle(ctx, updatepreferences.Input{
		Issuer: p.OIDCIssuer, Subject: p.OIDCSubject, Version: 1, AllowDM: &on,
	})
	if !errors.Is(err, updatepreferences.ErrConflict) {
		t.Fatalf("stale err=%v", err)
	}

	sqlDB, err := sql.Open("pgx", dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = sqlDB.Close() })
	var n int
	if err := sqlDB.QueryRow(
		`SELECT COUNT(*) FROM identity.outbox_events WHERE event_type = $1 AND aggregate_id = $2`,
		"identity.user.consent_changed", p.ID,
	).Scan(&n); err != nil {
		t.Fatal(err)
	}
	if n != 1 {
		t.Fatalf("outbox count=%d", n)
	}
	var payload []byte
	if err := sqlDB.QueryRow(
		`SELECT payload FROM identity.outbox_events WHERE aggregate_id = $1`, p.ID,
	).Scan(&payload); err != nil {
		t.Fatal(err)
	}
	var body map[string]any
	_ = json.Unmarshal(payload, &body)
	if body["allow_discovery"] != true {
		t.Fatalf("payload=%v", body)
	}

	assertIndexScan(t, sqlDB,
		`EXPLAIN (FORMAT TEXT) SELECT user_id, version FROM identity.user_preferences WHERE user_id = $1`,
		[]any{p.ID},
		"uq_user_preferences_user",
	)
}

func TestPreferences_OutboxFailureRollsBack(t *testing.T) {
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
	prefRepo := pgadapter.NewPreferenceRepo(db)

	now := time.Now().UTC()
	uid := uuid.Must(uuid.NewV7())
	p := userprofile.Profile{
		ID: uid, OIDCIssuer: "https://cognito-idp.example.com/pool", OIDCSubject: "sub-roll",
		Handle: "rolluser", HandleNormalized: "rolluser", DisplayName: "Roll",
		AvatarKind: userprofile.AvatarKindNone,
		Status:     userprofile.UserStatusActive, ProfileVisibility: userprofile.VisibilityPublic,
		CreatedAt: now, UpdatedAt: now, Version: 1,
	}
	if err := profileRepo.Create(context.Background(), p); err != nil {
		t.Fatal(err)
	}
	if err := prefRepo.CreateDefaults(context.Background(), uid); err != nil {
		t.Fatal(err)
	}

	// Break outbox table to force TX failure after preference would update.
	if _, err := sqlDB.Exec(`ALTER TABLE identity.outbox_events RENAME TO outbox_events_bak`); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_, _ = sqlDB.Exec(`ALTER TABLE identity.outbox_events_bak RENAME TO outbox_events`)
	})

	prefs, err := prefRepo.FindByUserID(context.Background(), uid)
	if err != nil {
		t.Fatal(err)
	}
	upd := &updatepreferences.Handler{
		Profiles: profileRepo, Preferences: prefRepo, PrivacyPolicyVersion: "x",
	}
	on := true
	_, err = upd.Handle(context.Background(), updatepreferences.Input{
		Issuer: p.OIDCIssuer, Subject: p.OIDCSubject, Version: prefs.Version, AllowAIFeatures: &on,
	})
	if err == nil {
		t.Fatal("expected outbox failure")
	}
	after, err := prefRepo.FindByUserID(context.Background(), uid)
	if err != nil {
		t.Fatal(err)
	}
	if after.AllowAIFeatures || after.Version != prefs.Version {
		t.Fatalf("rollback failed: %+v", after)
	}
}

func mustOpenDB(t *testing.T, dsn string) *pgadapter.DB {
	t.Helper()
	db, err := pgadapter.Open(context.Background(), pgadapter.OpenConfig{DatabaseURL: dsn, MaxConns: 4})
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	t.Cleanup(db.Close)
	return db
}
