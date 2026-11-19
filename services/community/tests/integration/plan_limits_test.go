package integration_test

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/devcldkai229/glitch/services/community/internal/adapters/outbound/postgres"
	"github.com/devcldkai229/glitch/services/community/internal/ports"
)

// The plan channel limit is enforced inside the create transaction, and a
// plan change rewrites member_limit once (community.updated for the caches).
func TestPlanLimitsInRepo(t *testing.T) {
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
	owner := uuid.Must(uuid.NewV7())
	s := seedAuthzCommunity(t, repo, owner, "limits-lab")

	var existing int
	if err := db.QueryRow(`SELECT count(*) FROM community.channels WHERE community_id=$1 AND state <> 'DELETED'`, s.communityID).Scan(&existing); err != nil {
		t.Fatal(err)
	}
	create := func(i int) error {
		_, err := repo.CreateChannel(ctx, ports.CreateChannelInput{MaxChannels: existing + 1,
			CommunityID: s.communityID, ChannelID: uuid.Must(uuid.NewV7()), Name: fmt.Sprintf("c%d", i), Slug: fmt.Sprintf("c-%d", i),
			ChannelType: "TEXT", Visibility: "INHERIT", ActorUserID: owner,
			AuditID: uuid.Must(uuid.NewV7()), OutboxID: uuid.Must(uuid.NewV7()), Now: time.Now().UTC()})
		return err
	}
	if err := create(1); err != nil {
		t.Fatalf("within the plan: %v", err)
	}
	if err := create(2); !errors.Is(err, postgres.ErrQuotaExceeded) {
		t.Fatalf("over the plan: %v", err)
	}

	limit := 50000
	changed, err := repo.SetMemberLimit(ctx, s.communityID, &limit, time.Now().UTC())
	if err != nil || !changed {
		t.Fatalf("set: %v %v", changed, err)
	}
	if again, _ := repo.SetMemberLimit(ctx, s.communityID, &limit, time.Now().UTC()); again {
		t.Fatal("unchanged limit must be a no-op")
	}
	var n int
	if err := db.QueryRow(`SELECT count(*) FROM community.outbox_events WHERE event_type='community.updated' AND payload->>'reason'='PLAN_CHANGED'`).Scan(&n); err != nil || n != 1 {
		t.Fatalf("community.updated events: %d %v", n, err)
	}
}
