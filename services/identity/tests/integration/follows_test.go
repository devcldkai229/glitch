package integration_test

import (
	"context"
	"errors"
	"sync"
	"testing"

	"github.com/google/uuid"

	pgadapter "github.com/devcldkai229/glitch/services/identity/internal/adapters/outbound/postgres"
	"github.com/devcldkai229/glitch/services/identity/internal/application/createblock"
	"github.com/devcldkai229/glitch/services/identity/internal/application/follows"
	"github.com/devcldkai229/glitch/services/identity/internal/application/syncprofile"
	"github.com/devcldkai229/glitch/services/identity/internal/domain/follow"
)

// TestFollows covers GL-ADR-039 on real SQL: public follow, idempotent
// repeat, private approval, lists from both sides, counters by trigger,
// unfollow / remove follower, the internal check and page, blocks winning
// (follow refused, existing edges dropped, check hides them) and concurrent
// mutual follows (no deadlock, exact counters).
func TestFollows(t *testing.T) {
	dsn, cleanup := startPostgres(t)
	t.Cleanup(cleanup)
	_, profileRepo := migrateAndRepo(t, dsn)
	db := mustOpenDB(t, dsn)
	repo := pgadapter.NewFollowRepo(db)
	ctx := context.Background()
	const iss = "https://cognito-idp.example.com/pool"
	syncH := &syncprofile.Handler{Repo: profileRepo, Preferences: pgadapter.NewPreferenceRepo(db)}
	type user struct {
		id uuid.UUID
		p  follows.Principal
	}
	mk := func(sub, handle string) user {
		p, err := syncH.Handle(ctx, syncprofile.Input{Issuer: iss, Subject: sub, PreferredHandle: handle})
		if err != nil {
			t.Fatal(err)
		}
		if _, err := db.Pool.Exec(ctx, `UPDATE identity.user_profiles SET profile_visibility = 'PUBLIC' WHERE id = $1`, p.ID); err != nil {
			t.Fatal(err)
		}
		return user{p.ID, follows.Principal{Issuer: iss, Subject: sub}}
	}
	a, b, c, priv := mk("sub-wa", "followaa"), mk("sub-wb", "followbb"), mk("sub-wc", "followcc"), mk("sub-wp", "followpp")
	if _, err := db.Pool.Exec(ctx, `UPDATE identity.user_profiles SET profile_visibility = 'PRIVATE' WHERE id = $1`, priv.id); err != nil {
		t.Fatal(err)
	}

	d := follows.Deps{Profiles: profileRepo, Follows: repo}
	fol := &follows.FollowHandler{Deps: d}
	acc := &follows.AcceptHandler{Deps: d}
	rm := &follows.RemoveHandler{Deps: d}
	list := &follows.ListHandler{Deps: d}
	rel := &follows.RelationHandler{Deps: d}
	check := &follows.CheckHandler{Follows: repo}
	page := &follows.FollowingHandler{Follows: repo}

	doFollow := func(from, to user) follow.Outcome {
		t.Helper()
		res, err := fol.Handle(ctx, follows.FollowInput{Principal: from.p, TargetUserID: to.id})
		if err != nil {
			t.Fatalf("follow: %v", err)
		}
		return res.Outcome
	}
	stats := func(u user) follow.Stats {
		t.Helper()
		res, err := rel.Handle(ctx, follows.RelationInput{Principal: u.p})
		if err != nil {
			t.Fatal(err)
		}
		return res.Stats
	}
	countEvents := func(eventType string) int {
		var n int
		if err := db.Pool.QueryRow(ctx, `SELECT count(*) FROM identity.outbox_events WHERE event_type = $1`, eventType).Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}

	// Public account: followed at once, repeat is idempotent and silent.
	if got := doFollow(a, b); got != follow.OutcomeFollowed {
		t.Fatalf("outcome=%s", got)
	}
	if got := doFollow(a, b); got != follow.OutcomeAlreadyFollowing {
		t.Fatalf("repeat outcome=%s", got)
	}
	if n := countEvents(pgadapter.EventFollowCreated); n != 1 {
		t.Fatalf("created events=%d", n)
	}
	if s := stats(b); s.Followers != 1 || s.Following != 0 {
		t.Fatalf("b stats=%+v", s)
	}
	if s := stats(a); s.Following != 1 {
		t.Fatalf("a stats=%+v", s)
	}
	// Self-follow and unknown targets are refused.
	if _, err := fol.Handle(ctx, follows.FollowInput{Principal: a.p, TargetUserID: a.id}); !errors.Is(err, follows.ErrInvalidInput) {
		t.Fatalf("self follow err=%v", err)
	}
	if _, err := fol.Handle(ctx, follows.FollowInput{Principal: a.p, TargetUserID: uuid.Must(uuid.NewV7())}); !errors.Is(err, follows.ErrNotFound) {
		t.Fatalf("unknown target err=%v", err)
	}

	// Private account: request, not counted until approved.
	if got := doFollow(a, priv); got != follow.OutcomeRequested {
		t.Fatalf("private outcome=%s", got)
	}
	if s := stats(priv); s.Followers != 0 {
		t.Fatalf("pending counted: %+v", s)
	}
	reqs, err := list.Handle(ctx, follows.ListInput{Principal: priv.p, List: "requests"})
	if err != nil || len(reqs.Items) != 1 || reqs.Items[0].OtherID != a.id || reqs.Items[0].User.ID != a.id {
		t.Fatalf("requests=%+v err=%v", reqs.Items, err)
	}
	sent, err := list.Handle(ctx, follows.ListInput{Principal: a.p, List: "sent"})
	if err != nil || len(sent.Items) != 1 || sent.Items[0].OtherID != priv.id {
		t.Fatalf("sent=%+v err=%v", sent.Items, err)
	}
	// Only the followee can approve: a cannot approve its own request.
	if _, err := acc.Handle(ctx, follows.AcceptInput{Principal: a.p, FollowerID: priv.id}); !errors.Is(err, follows.ErrNotFound) {
		t.Fatalf("wrong-side accept err=%v", err)
	}
	if f, err := acc.Handle(ctx, follows.AcceptInput{Principal: priv.p, FollowerID: a.id}); err != nil || f.State != follow.StateAccepted {
		t.Fatalf("accept=%+v err=%v", f, err)
	}
	if _, err := acc.Handle(ctx, follows.AcceptInput{Principal: priv.p, FollowerID: a.id}); err != nil {
		t.Fatalf("repeat accept err=%v", err)
	}
	if n := countEvents(pgadapter.EventFollowAccepted); n != 1 {
		t.Fatalf("accepted events=%d", n)
	}
	if s := stats(priv); s.Followers != 1 {
		t.Fatalf("priv stats=%+v", s)
	}

	// Relation both ways and the internal check.
	doFollow(b, a)
	r, err := rel.Handle(ctx, follows.RelationInput{Principal: a.p, OtherUserID: b.id})
	if err != nil || r.Relation.Following != follow.StateAccepted || r.Relation.FollowedBy != follow.StateAccepted || r.Stats.Followers != 1 {
		t.Fatalf("relation=%+v err=%v", r, err)
	}
	got, err := check.Handle(ctx, follows.CheckInput{Viewer: a.id, Candidates: []uuid.UUID{b.id, c.id, priv.id, b.id, a.id}})
	if err != nil || len(got) != 2 {
		t.Fatalf("check=%v err=%v", got, err)
	}
	if _, err := check.Handle(ctx, follows.CheckInput{Viewer: a.id, Candidates: make([]uuid.UUID, follows.MaxCheckCandidates+1)}); !errors.Is(err, follows.ErrInvalidInput) {
		t.Fatalf("oversized check err=%v", err)
	}

	// Following page: keyset across two pages, no duplicates.
	doFollow(a, c)
	p1, err := page.Handle(ctx, follows.FollowingInput{Viewer: a.id, Limit: 2})
	if err != nil || len(p1.UserIDs) != 2 || p1.NextCursor == "" {
		t.Fatalf("page1=%+v err=%v", p1, err)
	}
	p2, err := page.Handle(ctx, follows.FollowingInput{Viewer: a.id, Limit: 2, Cursor: p1.NextCursor})
	if err != nil || len(p2.UserIDs) != 1 || p2.UserIDs[0] == p1.UserIDs[0] || p2.UserIDs[0] == p1.UserIDs[1] {
		t.Fatalf("page2=%+v err=%v", p2, err)
	}

	// Remove follower (followee side) and unfollow (follower side).
	if err := rm.Handle(ctx, follows.RemoveInput{Principal: priv.p, OtherUserID: a.id}); err != nil {
		t.Fatalf("remove follower: %v", err)
	}
	if err := rm.Handle(ctx, follows.RemoveInput{Principal: priv.p, OtherUserID: a.id}); !errors.Is(err, follows.ErrNotFound) {
		t.Fatalf("repeat remove err=%v", err)
	}
	if err := rm.Handle(ctx, follows.RemoveInput{Principal: a.p, OtherUserID: c.id, Following: true}); err != nil {
		t.Fatalf("unfollow: %v", err)
	}
	if s := stats(priv); s.Followers != 0 {
		t.Fatalf("priv after remove=%+v", s)
	}

	// A block wins: both edges a<->b go, counters follow, and a new follow is refused.
	block := &createblock.Handler{Profiles: profileRepo, Blocks: pgadapter.NewBlockRepo(db)}
	if _, err := block.Handle(ctx, createblock.Input{Issuer: iss, Subject: "sub-wb", BlockedUserID: a.id}); err != nil {
		t.Fatal(err)
	}
	if s := stats(a); s.Followers != 0 || s.Following != 0 {
		t.Fatalf("a after block=%+v", s)
	}
	if _, err := fol.Handle(ctx, follows.FollowInput{Principal: a.p, TargetUserID: b.id}); !errors.Is(err, follows.ErrUnavailable) {
		t.Fatalf("follow blocked user err=%v", err)
	}
	if _, err := fol.Handle(ctx, follows.FollowInput{Principal: b.p, TargetUserID: a.id}); !errors.Is(err, follows.ErrUnavailable) {
		t.Fatalf("blocker follows blocked err=%v", err)
	}
	// Even a row written behind the use case's back stays hidden by reads.
	if _, err := db.Pool.Exec(ctx, `INSERT INTO identity.user_follows (follower_id, followee_id, state, created_at, accepted_at, updated_at)
		VALUES ($1, $2, 'ACCEPTED', now(), now(), now())`, a.id, b.id); err != nil {
		t.Fatal(err)
	}
	if got, _ := check.Handle(ctx, follows.CheckInput{Viewer: a.id, Candidates: []uuid.UUID{b.id}}); len(got) != 0 {
		t.Fatalf("blocked pair visible in check: %v", got)
	}
	if r, _ := rel.Handle(ctx, follows.RelationInput{Principal: a.p, OtherUserID: b.id}); r.Relation.Following != "" {
		t.Fatalf("blocked pair visible in relation: %+v", r.Relation)
	}

	// Concurrent mutual follows never deadlock and count exactly.
	x, y := mk("sub-wx", "followxx"), mk("sub-wy", "followyy")
	var wg sync.WaitGroup
	errs := make(chan error, 40)
	for i := 0; i < 20; i++ {
		wg.Add(2)
		go func() {
			defer wg.Done()
			_, err := fol.Handle(ctx, follows.FollowInput{Principal: x.p, TargetUserID: y.id})
			errs <- err
		}()
		go func() {
			defer wg.Done()
			_, err := fol.Handle(ctx, follows.FollowInput{Principal: y.p, TargetUserID: x.id})
			errs <- err
		}()
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		if err != nil {
			t.Fatalf("concurrent follow: %v", err)
		}
	}
	if s := stats(x); s.Followers != 1 || s.Following != 1 {
		t.Fatalf("x stats=%+v", s)
	}
}
