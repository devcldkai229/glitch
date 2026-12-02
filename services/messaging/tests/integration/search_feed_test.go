package integration_test

import (
	"context"
	"testing"
	"time"

	"github.com/devcldkai229/glitch/services/messaging/internal/adapters/outbound/postgres"
	"github.com/google/uuid"
)

// TestSearchFeedRangeAndEditedPayload: Search (GL-ADR-029) reads channels in
// seq pages through RangeSQL and needs community/seq/author on message.edited.
func TestSearchFeedRangeAndEditedPayload(t *testing.T) {
	pool, db := migrated(t)
	ctx := context.Background()
	repo := postgres.NewMessageRepo(pool)
	internal := postgres.NewInternalRepo(pool)
	community, channel, other, author := uuid.Must(uuid.NewV7()), uuid.Must(uuid.NewV7()), uuid.Must(uuid.NewV7()), uuid.Must(uuid.NewV7())

	var first uuid.UUID
	for i := 0; i < 5; i++ {
		m, err := repo.Send(ctx, sendInput(community, channel, author, "hello"))
		if err != nil {
			t.Fatal(err)
		}
		if i == 0 {
			first = m.ID
		}
	}
	if _, err := repo.Send(ctx, sendInput(community, other, author, "elsewhere")); err != nil {
		t.Fatal(err)
	}

	page, err := internal.Range(ctx, channel, 1, nil, 3)
	if err != nil {
		t.Fatal(err)
	}
	if len(page) != 3 || page[0].ChannelSeq != 2 || page[2].ChannelSeq != 4 {
		t.Fatalf("range page: %d rows", len(page))
	}
	before := int64(3)
	if page, err = internal.Range(ctx, channel, 0, &before, 10); err != nil || len(page) != 2 {
		t.Fatalf("bounded range: %d %v", len(page), err)
	}

	if _, err := repo.Edit(ctx, channel, first, author, "hello v2", 1, uuid.Must(uuid.NewV7()), uuid.Must(uuid.NewV7()), time.Now().UTC()); err != nil {
		t.Fatal(err)
	}
	if n := countRows(t, db, `SELECT count(*) FROM messaging.outbox_events
		WHERE event_type='message.edited' AND aggregate_id=$1
		  AND payload->>'community_id' = $2 AND (payload->>'seq')::bigint = 1
		  AND payload->>'author_id' = $3 AND (payload->>'content_revision')::int = 2`,
		first, community.String(), author.String()); n != 1 {
		t.Fatalf("message.edited payload missing search fields (rows=%d)", n)
	}
}
