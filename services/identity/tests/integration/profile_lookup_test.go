package integration_test

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	_ "github.com/jackc/pgx/v5/stdlib"
	"github.com/pressly/goose/v3"

	pgadapter "github.com/devcldkai229/glitch/services/identity/internal/adapters/outbound/postgres"
	"github.com/devcldkai229/glitch/services/identity/internal/application/getme"
	"github.com/devcldkai229/glitch/services/identity/internal/application/provision"
	"github.com/devcldkai229/glitch/services/identity/internal/application/syncprofile"
	"github.com/devcldkai229/glitch/services/identity/internal/domain/userprofile"
	"github.com/devcldkai229/glitch/services/identity/migrations"
)

func TestProfileLookups_UseIndexesAndProjectedColumns(t *testing.T) {
	dsn, cleanup := startPostgres(t)
	t.Cleanup(cleanup)

	sqlDB, err := sql.Open("pgx", dsn)
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	t.Cleanup(func() { _ = sqlDB.Close() })

	if err := goose.SetDialect("postgres"); err != nil {
		t.Fatal(err)
	}
	goose.SetBaseFS(migrations.Files)
	goose.SetTableName("identity.goose_db_version")
	if _, err := sqlDB.Exec(`CREATE SCHEMA IF NOT EXISTS identity`); err != nil {
		t.Fatalf("schema: %v", err)
	}
	if err := goose.Up(sqlDB, "."); err != nil {
		t.Fatalf("goose up: %v", err)
	}

	ctx := context.Background()
	db, err := pgadapter.Open(ctx, pgadapter.OpenConfig{DatabaseURL: dsn, MaxConns: 4})
	if err != nil {
		t.Fatalf("open gorm: %v", err)
	}
	t.Cleanup(db.Close)

	repo := pgadapter.NewProfileRepo(db)
	now := time.Now().UTC()
	p := userprofile.Profile{
		ID: uuid.Must(uuid.NewV7()), OIDCIssuer: "https://cognito-idp.example.com/pool", OIDCSubject: "sub-lookup",
		Handle: "lookup_user", HandleNormalized: "lookup_user", DisplayName: "Lookup",
		AvatarKind: userprofile.AvatarKindNone,
		Status:     userprofile.UserStatusActive, ProfileVisibility: userprofile.VisibilityPublic,
		CreatedAt: now, UpdatedAt: now, Version: 1,
	}
	if err := repo.Create(ctx, p); err != nil {
		t.Fatalf("create: %v", err)
	}

	got, err := repo.FindByOIDCProjected(ctx, p.OIDCIssuer, p.OIDCSubject)
	if err != nil {
		t.Fatalf("oidc projected: %v", err)
	}
	if got.ID != p.ID || got.Handle != p.Handle {
		t.Fatalf("projected mismatch: %+v", got)
	}
	if got.OIDCIssuer != "" || got.Version != 0 {
		t.Fatalf("projected should omit oidc/version; got issuer=%q version=%d", got.OIDCIssuer, got.Version)
	}

	byHandle, err := repo.FindByHandleNormalized(ctx, "lookup_user")
	if err != nil {
		t.Fatalf("handle: %v", err)
	}
	if byHandle.ID != p.ID {
		t.Fatalf("handle id=%s", byHandle.ID)
	}

	exists, err := repo.HandleExists(ctx, "lookup_user")
	if err != nil || !exists {
		t.Fatalf("exists=%v err=%v", exists, err)
	}
	free, err := repo.HandleExists(ctx, "nobody_yet")
	if err != nil || free {
		t.Fatalf("free exists=%v err=%v", free, err)
	}

	assertIndexScan(t, sqlDB,
		`EXPLAIN (FORMAT TEXT) SELECT id, handle FROM identity.user_profiles WHERE oidc_issuer = $1 AND oidc_subject = $2`,
		[]any{p.OIDCIssuer, p.OIDCSubject},
		"uq_user_profiles_oidc", "user_profiles_oidc_issuer_oidc_subject_key",
	)
	assertIndexScan(t, sqlDB,
		`EXPLAIN (FORMAT TEXT) SELECT id, handle FROM identity.user_profiles WHERE handle_normalized = $1 AND deleted_at IS NULL`,
		[]any{"lookup_user"},
		"uq_user_profiles_handle_active",
	)
	assertIndexScan(t, sqlDB,
		`EXPLAIN (FORMAT TEXT) SELECT 1 FROM identity.user_profiles WHERE handle_normalized = $1 AND deleted_at IS NULL LIMIT 1`,
		[]any{"lookup_user"},
		"uq_user_profiles_handle_active",
	)
	assertIndexScan(t, sqlDB,
		`EXPLAIN (FORMAT TEXT) SELECT id, handle FROM identity.user_profiles WHERE id = $1`,
		[]any{p.ID},
		"user_profiles_pkey",
	)

	byID, err := repo.FindByIDProjected(ctx, p.ID)
	if err != nil {
		t.Fatalf("id projected: %v", err)
	}
	if byID.ID != p.ID {
		t.Fatalf("id projected id=%s", byID.ID)
	}
	if byID.DeletedAt != nil {
		t.Fatal("active projected row should have nil deleted_at")
	}

	syncH := &syncprofile.Handler{Repo: repo}
	prov := &provision.Handler{Sync: syncH}
	p1, err := prov.Handle(ctx, provision.Input{
		OIDCIssuer: p.OIDCIssuer, OIDCSubject: p.OIDCSubject, PreferredHandle: "ignored",
	})
	if err != nil {
		t.Fatalf("provision existing: %v", err)
	}
	if p1.ID != p.ID {
		t.Fatalf("provision not idempotent")
	}
	p2, err := prov.Handle(ctx, provision.Input{
		OIDCIssuer: p.OIDCIssuer, OIDCSubject: "sub-new-prov", PreferredHandle: "new_handle",
	})
	if err != nil {
		t.Fatalf("provision new: %v", err)
	}
	if p2.HandleNormalized != "new_handle" {
		t.Fatalf("preferred handle=%s", p2.HandleNormalized)
	}
}

func TestGetMe_ReadPathDoesNotBumpLastSeen(t *testing.T) {
	dsn, cleanup := startPostgres(t)
	t.Cleanup(cleanup)
	sqlDB, repo := migrateAndRepo(t, dsn)

	ctx := context.Background()
	seen := time.Date(2026, 1, 15, 10, 0, 0, 0, time.UTC)
	p := seedProfile(t, repo, userprofile.Profile{
		ID: uuid.Must(uuid.NewV7()), OIDCIssuer: "https://cognito-idp.example.com/pool", OIDCSubject: "sub-getme",
		Handle: "getme_user", HandleNormalized: "getme_user", DisplayName: "GetMe",
		AvatarKind: userprofile.AvatarKindNone, LastSeenAt: &seen,
		Status: userprofile.UserStatusActive, ProfileVisibility: userprofile.VisibilityPublic,
		CreatedAt: seen, UpdatedAt: seen, Version: 2,
	})

	syncH := &syncprofile.Handler{Repo: repo, Now: func() time.Time { return seen.Add(2 * time.Hour) }}
	getMe := &getme.Handler{Repo: repo, Sync: syncH}

	for i := 0; i < 2; i++ {
		got, err := getMe.Handle(ctx, getme.Input{Issuer: p.OIDCIssuer, Subject: p.OIDCSubject})
		if err != nil {
			t.Fatalf("getme pass %d: %v", i, err)
		}
		if got.ID != p.ID {
			t.Fatalf("id mismatch")
		}
	}

	full, err := repo.FindByOIDC(ctx, p.OIDCIssuer, p.OIDCSubject)
	if err != nil {
		t.Fatalf("reload: %v", err)
	}
	if full.Version != 2 {
		t.Fatalf("version=%d want 2 after getme", full.Version)
	}
	if full.LastSeenAt == nil || !full.LastSeenAt.Equal(seen) {
		t.Fatalf("last_seen=%v want %v", full.LastSeenAt, seen)
	}

	synced, err := syncH.Handle(ctx, syncprofile.Input{Issuer: p.OIDCIssuer, Subject: p.OIDCSubject})
	if err != nil {
		t.Fatalf("sync: %v", err)
	}
	if synced.Version != 3 {
		t.Fatalf("sync version=%d want 3", synced.Version)
	}
	if synced.LastSeenAt == nil || !synced.LastSeenAt.Equal(seen.Add(2*time.Hour)) {
		t.Fatalf("sync last_seen=%v", synced.LastSeenAt)
	}
	_ = sqlDB
}

func TestSoftDeletedHandle_Reusable(t *testing.T) {
	dsn, cleanup := startPostgres(t)
	t.Cleanup(cleanup)
	_, repo := migrateAndRepo(t, dsn)

	ctx := context.Background()
	now := time.Now().UTC()
	old := seedProfile(t, repo, userprofile.Profile{
		ID: uuid.Must(uuid.NewV7()), OIDCIssuer: "https://cognito-idp.example.com/pool", OIDCSubject: "sub-old",
		Handle: "reuse_me", HandleNormalized: "reuse_me", DisplayName: "Old",
		AvatarKind: userprofile.AvatarKindNone,
		Status:     userprofile.UserStatusActive, ProfileVisibility: userprofile.VisibilityPublic,
		CreatedAt: now, UpdatedAt: now, Version: 1,
	})
	del := now
	old.DeletedAt = &del
	old.Status = userprofile.UserStatusDeleted
	old.UpdatedAt = now
	old.Version++
	if err := repo.Update(ctx, old); err != nil {
		t.Fatalf("soft-delete: %v", err)
	}

	if _, err := repo.FindByHandleNormalized(ctx, "reuse_me"); !errors.Is(err, pgadapter.ErrNotFound) {
		t.Fatalf("handle lookup after delete: %v", err)
	}
	if _, err := repo.FindByIDProjected(ctx, old.ID); !errors.Is(err, pgadapter.ErrNotFound) {
		t.Fatalf("id projected after delete: %v", err)
	}
	exists, err := repo.HandleExists(ctx, "reuse_me")
	if err != nil || exists {
		t.Fatalf("HandleExists after delete: exists=%v err=%v", exists, err)
	}

	replacement := seedProfile(t, repo, userprofile.Profile{
		ID: uuid.Must(uuid.NewV7()), OIDCIssuer: "https://cognito-idp.example.com/pool", OIDCSubject: "sub-new",
		Handle: "reuse_me", HandleNormalized: "reuse_me", DisplayName: "New",
		AvatarKind: userprofile.AvatarKindNone,
		Status:     userprofile.UserStatusActive, ProfileVisibility: userprofile.VisibilityPublic,
		CreatedAt: now, UpdatedAt: now, Version: 1,
	})
	got, err := repo.FindByHandleNormalized(ctx, "reuse_me")
	if err != nil {
		t.Fatalf("reuse lookup: %v", err)
	}
	if got.ID != replacement.ID {
		t.Fatalf("expected new owner id=%s got=%s", replacement.ID, got.ID)
	}
}

func migrateAndRepo(t *testing.T, dsn string) (*sql.DB, *pgadapter.ProfileRepo) {
	t.Helper()
	sqlDB, err := sql.Open("pgx", dsn)
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	t.Cleanup(func() { _ = sqlDB.Close() })

	if err := goose.SetDialect("postgres"); err != nil {
		t.Fatal(err)
	}
	goose.SetBaseFS(migrations.Files)
	goose.SetTableName("identity.goose_db_version")
	if _, err := sqlDB.Exec(`CREATE SCHEMA IF NOT EXISTS identity`); err != nil {
		t.Fatalf("schema: %v", err)
	}
	if err := goose.Up(sqlDB, "."); err != nil {
		t.Fatalf("goose up: %v", err)
	}

	db, err := pgadapter.Open(context.Background(), pgadapter.OpenConfig{DatabaseURL: dsn, MaxConns: 4})
	if err != nil {
		t.Fatalf("open gorm: %v", err)
	}
	t.Cleanup(db.Close)
	return sqlDB, pgadapter.NewProfileRepo(db)
}

func seedProfile(t *testing.T, repo *pgadapter.ProfileRepo, p userprofile.Profile) userprofile.Profile {
	t.Helper()
	if err := repo.Create(context.Background(), p); err != nil {
		t.Fatalf("create: %v", err)
	}
	return p
}

func assertIndexScan(t *testing.T, db *sql.DB, query string, args []any, indexHints ...string) {
	t.Helper()
	rows, err := db.Query(query, args...)
	if err != nil {
		t.Fatalf("explain: %v", err)
	}
	defer rows.Close()
	var plan strings.Builder
	for rows.Next() {
		var line string
		if err := rows.Scan(&line); err != nil {
			t.Fatalf("scan: %v", err)
		}
		plan.WriteString(line)
		plan.WriteByte('\n')
	}
	text := plan.String()
	if !strings.Contains(text, "Index Scan") && !strings.Contains(text, "Index Only Scan") {
		t.Fatalf("expected index scan, plan:\n%s", text)
	}
	matched := false
	for _, hint := range indexHints {
		if strings.Contains(text, hint) {
			matched = true
			break
		}
	}
	if !matched {
		t.Fatalf("expected one of %v in plan:\n%s", indexHints, text)
	}
}
