package integration_test

import (
	"context"
	"strings"
	"testing"

	"github.com/google/uuid"
	"go.opentelemetry.io/otel/trace"

	"github.com/devcldkai229/glitch/services/messaging/internal/adapters/outbound/postgres"
)

// R-12: the send pipeline and a reaction write the request's traceparent on
// their outbox events (the relay's publish span then continues the trace);
// an untraced call leaves it NULL.
func TestOutboxStoresTraceparent(t *testing.T) {
	pool, db := migrated(t)
	repo := postgres.NewMessageRepo(pool)
	reactions := postgres.NewReactionRepo(pool)

	tid, _ := trace.TraceIDFromHex("4bf92f3577b34da6a3ce929d0e0e4736")
	sid, _ := trace.SpanIDFromHex("00f067aa0ba902b7")
	traced := trace.ContextWithSpanContext(context.Background(),
		trace.NewSpanContext(trace.SpanContextConfig{TraceID: tid, SpanID: sid, TraceFlags: trace.FlagsSampled}))
	community, channel, author := uuid.Must(uuid.NewV7()), uuid.Must(uuid.NewV7()), uuid.Must(uuid.NewV7())

	sent := sendInput(community, channel, author, "hello")
	m, err := repo.Send(traced, sent)
	if err != nil {
		t.Fatal(err)
	}
	react := reactionInput(channel, m.ID, author, "u:👍")
	if _, err := reactions.AddReaction(traced, react); err != nil {
		t.Fatal(err)
	}
	plain := sendInput(community, channel, author, "untraced")
	if _, err := repo.Send(context.Background(), plain); err != nil {
		t.Fatal(err)
	}

	var tp *string
	for _, id := range []uuid.UUID{sent.OutboxEventID, react.OutboxEventID} {
		if err := db.QueryRow(`SELECT traceparent FROM messaging.outbox_events WHERE event_id = $1`, id).Scan(&tp); err != nil {
			t.Fatal(err)
		}
		if tp == nil || !strings.Contains(*tp, "4bf92f3577b34da6a3ce929d0e0e4736") {
			t.Fatalf("traced event %s: traceparent %v", id, tp)
		}
	}
	if err := db.QueryRow(`SELECT traceparent FROM messaging.outbox_events WHERE event_id = $1`, plain.OutboxEventID).Scan(&tp); err != nil {
		t.Fatal(err)
	}
	if tp != nil {
		t.Fatalf("untraced event has traceparent %q", *tp)
	}
}
