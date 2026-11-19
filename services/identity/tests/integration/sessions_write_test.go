package integration_test

import (
	"context"
	"crypto/sha256"
	"testing"
	"time"

	"github.com/google/uuid"

	pgadapter "github.com/devcldkai229/glitch/services/identity/internal/adapters/outbound/postgres"
	"github.com/devcldkai229/glitch/services/identity/internal/application/managesessions"
	"github.com/devcldkai229/glitch/services/identity/internal/domain/userprofile"
)

// Sign-in registers a session (once per hash), touch reports revocation,
// "sign out other devices" keeps the current one, and nobody can touch or
// revoke another user's rows.
func TestSessionWriteLifecycle(t *testing.T) {
	dsn, cleanup := startPostgres(t)
	t.Cleanup(cleanup)
	_, pg := migrateAndRepo(t, dsn)
	ctx := context.Background()
	db, err := pgadapter.Open(ctx, pgadapter.OpenConfig{DatabaseURL: dsn, MaxConns: 2})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(db.Close)
	now := time.Now().UTC().Truncate(time.Microsecond)
	iss := "https://cognito-idp.example.com/pool"
	mk := func(sub, handle string) userprofile.Profile {
		p := userprofile.Profile{ID: uuid.Must(uuid.NewV7()), OIDCIssuer: iss, OIDCSubject: sub, Handle: handle, HandleNormalized: handle,
			DisplayName: handle, AvatarKind: userprofile.AvatarKindNone, Status: userprofile.UserStatusActive,
			ProfileVisibility: userprofile.VisibilityPublic, CreatedAt: now, UpdatedAt: now, Version: 1}
		seedProfile(t, pg, p)
		return p
	}
	alice, mallory := mk("sub-a", "alicesess"), mk("sub-m", "mallorysess")
	h := &managesessions.Handler{Profiles: pg, Sessions: pgadapter.NewSessionRepo(db), Now: func() time.Time { return now }}
	hash := func(s string) []byte { b := sha256.Sum256([]byte(s)); return b[:] }
	laptop := managesessions.Principal{Issuer: iss, Subject: "sub-a", Hash: hash("laptop")}
	phone := managesessions.Principal{Issuer: iss, Subject: "sub-a", Hash: hash("phone")}
	for i := 0; i < 2; i++ {
		if err := h.Register(ctx, laptop, "Chrome on Windows"); err != nil {
			t.Fatal(err)
		}
	}
	if err := h.Register(ctx, phone, "Safari on iPhone"); err != nil {
		t.Fatal(err)
	}
	rows, _ := pgadapter.NewSessionRepo(db).ListByUser(ctx, alice.ID, nil, 10)
	if len(rows) != 2 {
		t.Fatalf("sessions: %d", len(rows))
	}

	// Mallory cannot revoke Alice's session by id, nor see it as current.
	mal := managesessions.Principal{Issuer: iss, Subject: "sub-m", Hash: hash("phone")}
	if err := h.Revoke(ctx, mal, rows[0].ID); err != managesessions.ErrNotFound {
		t.Fatalf("cross-user revoke: %v", err)
	}
	if id := h.CurrentID(ctx, mal); id != uuid.Nil {
		t.Fatal("a hash only selects among the caller's own rows")
	}
	_ = mallory

	n, err := h.RevokeOthers(ctx, laptop)
	if err != nil || n != 1 {
		t.Fatalf("revoke others: %d %v", n, err)
	}
	if revoked, _ := h.Touch(ctx, phone); !revoked {
		t.Fatal("the phone must be told it was signed out")
	}
	if revoked, _ := h.Touch(ctx, laptop); revoked {
		t.Fatal("the current device stays signed in")
	}
	if err := h.SignOut(ctx, laptop); err != nil {
		t.Fatal(err)
	}
	if revoked, _ := h.Touch(ctx, laptop); !revoked {
		t.Fatal("sign-out revokes the current session")
	}
}
