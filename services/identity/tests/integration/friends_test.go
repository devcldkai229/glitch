package integration_test

import (
	"context"
	"errors"
	"testing"

	"github.com/google/uuid"

	pgadapter "github.com/devcldkai229/glitch/services/identity/internal/adapters/outbound/postgres"
	"github.com/devcldkai229/glitch/services/identity/internal/application/acceptfriend"
	"github.com/devcldkai229/glitch/services/identity/internal/application/createblock"
	"github.com/devcldkai229/glitch/services/identity/internal/application/dmeligibility"
	"github.com/devcldkai229/glitch/services/identity/internal/application/friendrelation"
	"github.com/devcldkai229/glitch/services/identity/internal/application/getprofile"
	"github.com/devcldkai229/glitch/services/identity/internal/application/listfriends"
	"github.com/devcldkai229/glitch/services/identity/internal/application/removefriend"
	"github.com/devcldkai229/glitch/services/identity/internal/application/requestfriend"
	"github.com/devcldkai229/glitch/services/identity/internal/application/syncprofile"
	"github.com/devcldkai229/glitch/services/identity/internal/domain/friendship"
)

// TestFriendships covers GL-ADR-031 end to end on real SQL: request,
// idempotent repeat, mutual accept, accept by the wrong side, listing from
// both sides of the ordered pair, outbox events, removal, the block side
// effect and the DM rule.
func TestFriendships(t *testing.T) {
	dsn, cleanup := startPostgres(t)
	t.Cleanup(cleanup)
	_, profileRepo := migrateAndRepo(t, dsn)
	db := mustOpenDB(t, dsn)
	friends := pgadapter.NewFriendshipRepo(db)
	ctx := context.Background()
	const iss = "https://cognito-idp.example.com/pool"
	syncH := &syncprofile.Handler{Repo: profileRepo, Preferences: pgadapter.NewPreferenceRepo(db)}
	type user struct {
		id  uuid.UUID
		sub string
	}
	mk := func(sub, handle string) user {
		p, err := syncH.Handle(ctx, syncprofile.Input{Issuer: iss, Subject: sub, PreferredHandle: handle})
		if err != nil {
			t.Fatal(err)
		}
		return user{p.ID, sub}
	}
	a, b, c, d := mk("sub-fa", "friendaa"), mk("sub-fb", "friendbb"), mk("sub-fc", "friendcc"), mk("sub-fd", "frienddd")

	req := &requestfriend.Handler{Profiles: profileRepo, Friends: friends}
	acc := &acceptfriend.Handler{Profiles: profileRepo, Friends: friends}
	rm := &removefriend.Handler{Profiles: profileRepo, Friends: friends}
	list := &listfriends.Handler{Profiles: profileRepo, Friends: friends}
	rel := &friendrelation.Handler{Profiles: profileRepo, Friends: friends}
	dm := &dmeligibility.Handler{Friends: friends}

	send := func(from, to user) friendship.Outcome {
		t.Helper()
		res, err := req.Handle(ctx, requestfriend.Input{Issuer: iss, Subject: from.sub, TargetUserID: to.id})
		if err != nil {
			t.Fatalf("request %s→%s: %v", from.sub, to.sub, err)
		}
		return res.Outcome
	}
	countEvents := func(eventType string) int {
		var n int
		if err := db.Pool.QueryRow(ctx, `SELECT count(*) FROM identity.outbox_events WHERE event_type = $1`, eventType).Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}

	if got := send(a, b); got != friendship.OutcomeRequested {
		t.Fatalf("first request outcome=%s", got)
	}
	if got := send(a, b); got != friendship.OutcomeAlreadyPending {
		t.Fatalf("repeat outcome=%s", got)
	}
	if n := countEvents(pgadapter.EventFriendRequested); n != 1 {
		t.Fatalf("requested events=%d, want 1 (repeat must not emit)", n)
	}
	// The requester cannot accept their own request.
	if _, _, err := acc.Handle(ctx, acceptfriend.Input{Issuer: iss, Subject: a.sub, RequesterUserID: b.id}); !errors.Is(err, acceptfriend.ErrNotFound) {
		t.Fatalf("self-accept err=%v", err)
	}
	// b sees it as incoming, a as outgoing (either side of the ordered pair).
	in, err := list.Handle(ctx, listfriends.Input{Issuer: iss, Subject: b.sub, Status: "incoming"})
	if err != nil || len(in.Items) != 1 || in.Items[0].OtherID != a.id || in.Items[0].User.ID != a.id {
		t.Fatalf("b incoming=%+v err=%v", in.Items, err)
	}
	out, err := list.Handle(ctx, listfriends.Input{Issuer: iss, Subject: a.sub, Status: "outgoing"})
	if err != nil || len(out.Items) != 1 || out.Items[0].Relation != friendship.RelationOutgoing {
		t.Fatalf("a outgoing=%+v err=%v", out.Items, err)
	}
	if _, _, err := acc.Handle(ctx, acceptfriend.Input{Issuer: iss, Subject: b.sub, RequesterUserID: a.id}); err != nil {
		t.Fatal(err)
	}
	if n := countEvents(pgadapter.EventFriendAccepted); n != 1 {
		t.Fatalf("accepted events=%d", n)
	}
	// Mutual request: c asks a, a asks c → friends at once.
	send(c, a)
	if got := send(a, c); got != friendship.OutcomeAccepted {
		t.Fatalf("mutual outcome=%s", got)
	}
	send(d, a)

	// A PRIVATE profile: full for a friend (a↔c), basics only for a stranger (d).
	if _, err := db.Pool.Exec(ctx, `UPDATE identity.user_profiles SET profile_visibility = 'PRIVATE', bio = 'hidden' WHERE id = $1`, c.id); err != nil {
		t.Fatal(err)
	}
	gp := &getprofile.Handler{Repo: profileRepo, Friends: friends}
	if v, err := gp.ByID(ctx, getprofile.Viewer{Issuer: iss, Subject: a.sub}, c.id); err != nil || v.Restricted || v.Bio == nil {
		t.Fatalf("friend view of private profile: %+v err=%v", v, err)
	}
	if v, err := gp.ByID(ctx, getprofile.Viewer{Issuer: iss, Subject: d.sub}, c.id); err != nil || !v.Restricted || v.Bio != nil || v.DisplayName == "" {
		t.Fatalf("stranger view of private profile: %+v err=%v", v, err)
	}

	// a: two friends on page 1 of size 1 + cursor, one incoming request.
	p1, err := list.Handle(ctx, listfriends.Input{Issuer: iss, Subject: a.sub, Limit: 1})
	if err != nil || len(p1.Items) != 1 || p1.NextCursor == "" {
		t.Fatalf("page1=%+v err=%v", p1, err)
	}
	p2, err := list.Handle(ctx, listfriends.Input{Issuer: iss, Subject: a.sub, Limit: 1, Cursor: p1.NextCursor})
	if err != nil || len(p2.Items) != 1 || p2.Items[0].OtherID == p1.Items[0].OtherID {
		t.Fatalf("page2=%+v err=%v", p2, err)
	}
	if _, err := list.Handle(ctx, listfriends.Input{Issuer: iss, Subject: a.sub, Cursor: "garbage"}); !errors.Is(err, listfriends.ErrInvalidInput) {
		t.Fatalf("bad cursor err=%v", err)
	}
	sum, err := rel.Summary(ctx, iss, a.sub)
	if err != nil || sum.Incoming != 1 || sum.Outgoing != 0 {
		t.Fatalf("summary=%+v err=%v", sum, err)
	}
	r, err := rel.Get(ctx, iss, a.sub, d.id)
	if err != nil || r.Relation != friendship.RelationIncoming || r.DM != friendship.DMAllowed {
		t.Fatalf("relation a→d=%+v err=%v", r, err)
	}

	// Decline d's request; a second DELETE finds nothing.
	if err := rm.Handle(ctx, removefriend.Input{Issuer: iss, Subject: a.sub, OtherUserID: d.id}); err != nil {
		t.Fatal(err)
	}
	if err := rm.Handle(ctx, removefriend.Input{Issuer: iss, Subject: a.sub, OtherUserID: d.id}); !errors.Is(err, removefriend.ErrNotFound) {
		t.Fatalf("second remove err=%v", err)
	}

	// DM rule: allow_dm=false closes DMs to strangers, not to friends.
	if _, err := db.Pool.Exec(ctx, `UPDATE identity.user_preferences SET allow_dm = false WHERE user_id = $1`, a.id); err != nil {
		t.Fatal(err)
	}
	if res, _ := dm.Handle(ctx, d.id, a.id); res.Reason != friendship.DMClosed {
		t.Fatalf("stranger → closed: %+v", res)
	}
	if res, _ := dm.Handle(ctx, b.id, a.id); res.Reason != friendship.DMAllowed || !res.Friends {
		t.Fatalf("friend bypasses allow_dm: %+v", res)
	}

	// A block ends the friendship and makes DMs and requests unavailable.
	block := &createblock.Handler{Profiles: profileRepo, Blocks: pgadapter.NewBlockRepo(db)}
	if _, err := block.Handle(ctx, createblock.Input{Issuer: iss, Subject: b.sub, BlockedUserID: a.id}); err != nil {
		t.Fatal(err)
	}
	if _, err := friends.Get(ctx, a.id, b.id); err == nil {
		t.Fatal("block must delete the friendship")
	}
	if res, _ := dm.Handle(ctx, a.id, b.id); res.Reason != friendship.DMUnavailable {
		t.Fatalf("blocked sender: %+v", res)
	}
	if res, _ := dm.Handle(ctx, b.id, a.id); res.Reason != friendship.DMBlocking {
		t.Fatalf("blocker: %+v", res)
	}
	if _, err := req.Handle(ctx, requestfriend.Input{Issuer: iss, Subject: a.sub, TargetUserID: b.id}); !errors.Is(err, requestfriend.ErrUnavailable) {
		t.Fatalf("request to blocker err=%v", err)
	}

	// By exact username, whatever the profile visibility; an unknown name is 404.
	if _, err := db.Pool.Exec(ctx, `UPDATE identity.user_profiles SET profile_visibility = 'PRIVATE' WHERE id = $1`, c.id); err != nil {
		t.Fatal(err)
	}
	if err := rm.Handle(ctx, removefriend.Input{Issuer: iss, Subject: a.sub, OtherUserID: c.id}); err != nil {
		t.Fatal(err)
	}
	if res, err := req.Handle(ctx, requestfriend.Input{Issuer: iss, Subject: a.sub, TargetHandle: "FriendCC"}); err != nil || res.TargetID != c.id || res.Outcome != friendship.OutcomeRequested {
		t.Fatalf("by handle: %+v %v", res, err)
	}
	if _, err := req.Handle(ctx, requestfriend.Input{Issuer: iss, Subject: a.sub, TargetHandle: "nobody_here"}); !errors.Is(err, requestfriend.ErrNotFound) {
		t.Fatalf("unknown handle err=%v", err)
	}
	if _, err := req.Handle(ctx, requestfriend.Input{Issuer: iss, Subject: a.sub, TargetUserID: c.id, TargetHandle: "friendcc"}); !errors.Is(err, requestfriend.ErrInvalidInput) {
		t.Fatalf("both id and handle err=%v", err)
	}

	// Negative: self, unknown target, non-ACTIVE actor.
	if _, err := req.Handle(ctx, requestfriend.Input{Issuer: iss, Subject: a.sub, TargetUserID: a.id}); !errors.Is(err, requestfriend.ErrInvalidInput) {
		t.Fatalf("self request err=%v", err)
	}
	if _, err := req.Handle(ctx, requestfriend.Input{Issuer: iss, Subject: a.sub, TargetUserID: uuid.Must(uuid.NewV7())}); !errors.Is(err, requestfriend.ErrNotFound) {
		t.Fatalf("unknown target err=%v", err)
	}
	if _, err := db.Pool.Exec(ctx, `UPDATE identity.user_profiles SET status = 'SUSPENDED' WHERE id = $1`, d.id); err != nil {
		t.Fatal(err)
	}
	if _, err := req.Handle(ctx, requestfriend.Input{Issuer: iss, Subject: d.sub, TargetUserID: c.id}); !errors.Is(err, requestfriend.ErrForbidden) {
		t.Fatalf("suspended actor err=%v", err)
	}
	if res, _ := dm.Handle(ctx, c.id, d.id); res.Reason != friendship.DMUnavailable {
		t.Fatalf("suspended recipient: %+v", res)
	}
}
