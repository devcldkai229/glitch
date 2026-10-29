package integration_test

import (
	"context"
	"database/sql"
	"testing"
	"time"

	"github.com/google/uuid"
	_ "github.com/jackc/pgx/v5/stdlib"

	pgadapter "github.com/devcldkai229/glitch/services/identity/internal/adapters/outbound/postgres"
	"github.com/devcldkai229/glitch/services/identity/internal/application/listsessions"
	"github.com/devcldkai229/glitch/services/identity/internal/application/syncprofile"
)

func TestSessions_ListEmptyIsolationExplain(t *testing.T) {
	dsn, cleanup := startPostgres(t)
	t.Cleanup(cleanup)
	sqlDB, profileRepo := migrateAndRepo(t, dsn)
	db := mustOpenDB(t, dsn)
	sessionRepo := pgadapter.NewSessionRepo(db)
	prefRepo := pgadapter.NewPreferenceRepo(db)

	ctx := context.Background()
	syncH := &syncprofile.Handler{Repo: profileRepo, Preferences: prefRepo}
	alice, err := syncH.Handle(ctx, syncprofile.Input{
		Issuer: "https://cognito-idp.example.com/pool", Subject: "sub-sess-a", PreferredHandle: "sessa",
	})
	if err != nil {
		t.Fatalf("alice: %v", err)
	}
	bob, err := syncH.Handle(ctx, syncprofile.Input{
		Issuer: "https://cognito-idp.example.com/pool", Subject: "sub-sess-b", PreferredHandle: "sessb",
	})
	if err != nil {
		t.Fatalf("bob: %v", err)
	}

	listH := &listsessions.Handler{Profiles: profileRepo, Sessions: sessionRepo}
	empty, err := listH.Handle(ctx, listsessions.Input{
		Issuer: alice.OIDCIssuer, Subject: alice.OIDCSubject,
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(empty.Items) != 0 {
		t.Fatalf("expected empty got %+v", empty)
	}

	base := time.Now().UTC().Truncate(time.Millisecond)
	seedSession(t, sqlDB, alice.ID, base.Add(2*time.Hour), nil, "Alice Phone")
	revokedAt := base.Add(90 * time.Minute)
	seedSession(t, sqlDB, alice.ID, base.Add(time.Hour), &revokedAt, "Alice Laptop")
	seedSession(t, sqlDB, bob.ID, base.Add(3*time.Hour), nil, "Bob Only")

	page, err := listH.Handle(ctx, listsessions.Input{
		Issuer: alice.OIDCIssuer, Subject: alice.OIDCSubject, Limit: 10,
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(page.Items) != 2 {
		t.Fatalf("alice items=%d", len(page.Items))
	}
	if page.Items[0].DeviceLabel == nil || *page.Items[0].DeviceLabel != "Alice Phone" {
		t.Fatalf("order/label=%+v", page.Items[0])
	}
	if page.Items[0].CurrentSession {
		t.Fatal("current_session must be false")
	}
	if page.Items[1].SessionStatus != listsessions.SessionStatusRevoked {
		t.Fatalf("revoked=%+v", page.Items[1])
	}
	for _, it := range page.Items {
		if it.DeviceLabel != nil && *it.DeviceLabel == "Bob Only" {
			t.Fatal("cross-user leak")
		}
	}

	page1, err := listH.Handle(ctx, listsessions.Input{
		Issuer: alice.OIDCIssuer, Subject: alice.OIDCSubject, Limit: 1,
	})
	if err != nil {
		t.Fatal(err)
	}
	if page1.NextCursor == "" {
		t.Fatal("expected cursor")
	}
	page2, err := listH.Handle(ctx, listsessions.Input{
		Issuer: alice.OIDCIssuer, Subject: alice.OIDCSubject, Limit: 1, Cursor: page1.NextCursor,
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(page2.Items) != 1 || page2.Items[0].ID == page1.Items[0].ID {
		t.Fatalf("page2=%+v page1=%+v", page2, page1)
	}

	assertIndexScan(t, sqlDB,
		`EXPLAIN (FORMAT TEXT)
		 SELECT id, started_at FROM identity.user_sessions_audit
		 WHERE user_id = $1
		 ORDER BY started_at DESC, id DESC
		 LIMIT 20`,
		[]any{alice.ID},
		"idx_user_sessions_audit_user_started",
	)
}

func seedSession(t *testing.T, db *sql.DB, userID uuid.UUID, started time.Time, revoked *time.Time, label string) uuid.UUID {
	t.Helper()
	id := uuid.Must(uuid.NewV7())
	hash := make([]byte, 32)
	copy(hash, id[:])
	now := time.Now().UTC()
	_, err := db.Exec(`
		INSERT INTO identity.user_sessions_audit
			(id, user_id, session_hash, device_label, started_at, last_active_at, revoked_at, created_at, updated_at, version)
		VALUES ($1, $2, $3, $4, $5, $5, $6, $7, $7, 1)`,
		id, userID, hash, label, started, revoked, now,
	)
	if err != nil {
		t.Fatalf("seed session: %v", err)
	}
	return id
}
