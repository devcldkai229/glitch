package integration_test

import (
	"context"
	"testing"

	"github.com/google/uuid"

	pgadapter "github.com/devcldkai229/glitch/services/identity/internal/adapters/outbound/postgres"
	"github.com/devcldkai229/glitch/services/identity/internal/application/checkblocks"
	"github.com/devcldkai229/glitch/services/identity/internal/application/createblock"
	"github.com/devcldkai229/glitch/services/identity/internal/application/syncprofile"
)

// TestBlocksCheck: both directions, expired blocks ignored, actor and duplicates skipped.
func TestBlocksCheck(t *testing.T) {
	dsn, cleanup := startPostgres(t)
	t.Cleanup(cleanup)
	_, profileRepo := migrateAndRepo(t, dsn)
	db := mustOpenDB(t, dsn)
	blockRepo := pgadapter.NewBlockRepo(db)
	prefRepo := pgadapter.NewPreferenceRepo(db)
	ctx := context.Background()
	syncH := &syncprofile.Handler{Repo: profileRepo, Preferences: prefRepo}
	mk := func(sub, handle string) (uuid.UUID, string, string) {
		p, err := syncH.Handle(ctx, syncprofile.Input{Issuer: "https://cognito-idp.example.com/pool", Subject: sub, PreferredHandle: handle})
		if err != nil {
			t.Fatal(err)
		}
		return p.ID, p.OIDCIssuer, p.OIDCSubject
	}
	actor, actorIss, actorSub := mk("sub-actor-bc", "actorbc")
	blocker, blockerIss, blockerSub := mk("sub-blocker-bc", "blockerbc")
	victim, _, _ := mk("sub-victim-bc", "victimbc")
	expired, expiredIss, expiredSub := mk("sub-expired-bc", "expiredbc")
	neutral, _, _ := mk("sub-neutral-bc", "neutralbc")

	create := &createblock.Handler{Profiles: profileRepo, Blocks: blockRepo}
	if _, err := create.Handle(ctx, createblock.Input{Issuer: blockerIss, Subject: blockerSub, BlockedUserID: actor}); err != nil {
		t.Fatal(err)
	}
	if _, err := create.Handle(ctx, createblock.Input{Issuer: actorIss, Subject: actorSub, BlockedUserID: victim}); err != nil {
		t.Fatal(err)
	}
	if _, err := create.Handle(ctx, createblock.Input{Issuer: expiredIss, Subject: expiredSub, BlockedUserID: actor}); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Pool.Exec(ctx, `UPDATE identity.user_blocks SET expires_at = now() - interval '1 minute' WHERE blocker_user_id = $1`, expired); err != nil {
		t.Fatal(err)
	}

	h := &checkblocks.Handler{Blocks: blockRepo}
	res, err := h.Handle(ctx, actor, []uuid.UUID{blocker, victim, expired, neutral, blocker, actor})
	if err != nil {
		t.Fatal(err)
	}
	if len(res.BlockedBy) != 1 || res.BlockedBy[0] != blocker {
		t.Fatalf("blocked_by=%v (want only %s)", res.BlockedBy, blocker)
	}
	if len(res.Blocking) != 1 || res.Blocking[0] != victim {
		t.Fatalf("blocking=%v (want only %s)", res.Blocking, victim)
	}
	if _, err := h.Handle(ctx, actor, nil); err == nil {
		t.Fatal("empty user list must be refused")
	}
	if _, err := h.Handle(ctx, uuid.Nil, []uuid.UUID{blocker}); err == nil {
		t.Fatal("nil actor must be refused")
	}
}
