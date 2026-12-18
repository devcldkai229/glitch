package integration_test

import (
	"context"
	"database/sql"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"
	_ "github.com/jackc/pgx/v5/stdlib"
	"github.com/pressly/goose/v3"

	pgadapter "github.com/devcldkai229/glitch/services/identity/internal/adapters/outbound/postgres"
	"github.com/devcldkai229/glitch/services/identity/internal/application/interests"
	"github.com/devcldkai229/glitch/services/identity/internal/domain/userprofile"
	"github.com/devcldkai229/glitch/services/identity/migrations"
)

// Onboarding saves interests through PUT /me/interests; only a real driver
// shows how the profile lock is scanned.
func TestInterests_PutReplacesExplicit(t *testing.T) {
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

	ctx := context.Background()
	db, err := pgadapter.Open(ctx, pgadapter.OpenConfig{DatabaseURL: dsn, MaxConns: 4})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(db.Close)

	profiles, repo := pgadapter.NewProfileRepo(db), pgadapter.NewInterestRepo(db)
	now := time.Now().UTC()
	p := userprofile.Profile{
		ID: uuid.Must(uuid.NewV7()), OIDCIssuer: "https://auth.glitch.test", OIDCSubject: "sub-interests",
		Handle: "interest_user", HandleNormalized: "interest_user", DisplayName: "Interests",
		AvatarKind: userprofile.AvatarKindNone,
		Status:     userprofile.UserStatusActive, ProfileVisibility: userprofile.VisibilityPublic,
		CreatedAt: now, UpdatedAt: now, Version: 1,
	}
	if err := profiles.Create(ctx, p); err != nil {
		t.Fatal(err)
	}
	topics, err := repo.ListActiveTopics(ctx)
	if err != nil || len(topics) < 3 {
		t.Fatalf("topics=%d err=%v", len(topics), err)
	}

	h := &interests.PutHandler{Profiles: profiles, Interests: repo}
	put := func(keys ...string) {
		t.Helper()
		if _, err := h.Handle(ctx, interests.PutInput{Issuer: p.OIDCIssuer, Subject: p.OIDCSubject, TopicKeys: keys}); err != nil {
			t.Fatalf("put %v: %v", keys, err)
		}
		got, err := repo.ListExplicitByUser(ctx, p.ID)
		if err != nil || len(got) != len(keys) {
			t.Fatalf("stored %d of %d, err=%v", len(got), len(keys), err)
		}
	}
	put(topics[0].TopicKey, topics[1].TopicKey)
	put(topics[2].TopicKey) // replaces, does not add
	put()                   // clears

	if err := repo.ReplaceExplicit(ctx, uuid.Must(uuid.NewV7()), nil); !errors.Is(err, pgadapter.ErrNotFound) {
		t.Fatalf("missing profile: want ErrNotFound, got %v", err)
	}
}
