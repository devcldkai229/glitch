package integration_test

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"testing"

	"github.com/google/uuid"

	"github.com/devcldkai229/glitch/services/community/internal/application/erasure"
)

// An erased user leaves 250 communities (two batches), member counts drop,
// the community they still own is archived, others' memberships are intact,
// and exactly one completion answer is written (a redelivery adds one more,
// which Identity ignores).
func TestCommunityErasure(t *testing.T) {
	dsn, cleanup := startPostgres(t)
	t.Cleanup(cleanup)
	migrateCommunity(t, dsn)
	repo := openRepo(t, dsn)
	db, err := sql.Open("pgx", dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	ctx := context.Background()

	victim, owner, bystander := uuid.Must(uuid.NewV7()), uuid.Must(uuid.NewV7()), uuid.Must(uuid.NewV7())
	var joined []uuid.UUID
	for i := 0; i < 250; i++ {
		s := seedAuthzCommunity(t, repo, owner, fmt.Sprintf("club-%d", i))
		joinActive(t, repo, s.communityID, victim)
		if i < 3 {
			joinActive(t, repo, s.communityID, bystander)
		}
		joined = append(joined, s.communityID)
	}
	mine := seedAuthzCommunity(t, repo, victim, "victims-own")

	owned, err := repo.OwnedActive(ctx, victim)
	if err != nil || len(owned) != 1 || owned[0].Slug != "victims-own" {
		t.Fatalf("#61: %+v %v", owned, err)
	}

	request := uuid.Must(uuid.NewV7())
	body, _ := json.Marshal(map[string]any{"event_type": "identity.user.deletion_started",
		"payload": map[string]any{"user_id": victim, "request_id": request, "services": []string{"community"}}})
	c := &erasure.Consumer{Repo: repo}
	if err := c.HandleMessage(ctx, body); err != nil {
		t.Fatal(err)
	}

	count := func(q string, args ...any) int {
		t.Helper()
		var n int
		if err := db.QueryRow(q, args...).Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}
	if n := count(`SELECT count(*) FROM community.community_memberships WHERE user_id=$1 AND status IN ('ACTIVE','INVITED','PENDING')`, victim); n != 0 {
		t.Fatalf("open memberships left: %d", n)
	}
	if n := count(`SELECT count(*) FROM community.community_memberships WHERE user_id=$1 AND status='ACTIVE'`, bystander); n != 3 {
		t.Fatalf("bystander memberships: %d", n)
	}
	// Owner + bystander remain in club-0; owner only in club-200.
	if n := count(`SELECT member_count FROM community.communities WHERE id=$1`, joined[0]); n != 2 {
		t.Fatalf("member_count club-0: %d", n)
	}
	if n := count(`SELECT member_count FROM community.communities WHERE id=$1`, joined[200]); n != 1 {
		t.Fatalf("member_count club-200: %d", n)
	}
	var state string
	if err := db.QueryRow(`SELECT state FROM community.communities WHERE id=$1`, mine.communityID).Scan(&state); err != nil || state != "ARCHIVED" {
		t.Fatalf("owned community: %s %v", state, err)
	}
	if n := count(`SELECT count(*) FROM community.outbox_events WHERE event_type='member.left' AND payload->>'user_id'=$1`, victim.String()); n != 251 {
		t.Fatalf("member.left events: %d", n)
	}
	if n := count(`SELECT count(*) FROM community.outbox_events WHERE event_type='community.user_erasure_completed'`); n != 1 {
		t.Fatalf("completion: %d", n)
	}
	if err := c.HandleMessage(ctx, body); err != nil {
		t.Fatal(err)
	}
	if n := count(`SELECT count(*) FROM community.outbox_events WHERE event_type='member.left' AND payload->>'user_id'=$1`, victim.String()); n != 251 {
		t.Fatal("a redelivery must not remove anything twice")
	}
}
