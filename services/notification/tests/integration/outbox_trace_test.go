package integration_test

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/google/uuid"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"

	"github.com/devcldkai229/glitch/services/notification/internal/application/fanout"
)

// TestOutboxCarriesTrace (GL-ADR-051): notifications fanned out while
// consuming an event inside a span store that span's traceparent on their
// notification.created outbox rows (the multi-row InsertSQL path).
func TestOutboxCarriesTrace(t *testing.T) {
	e := newEnv(t)
	tp := sdktrace.NewTracerProvider()
	t.Cleanup(func() { _ = tp.Shutdown(context.Background()) })
	ctx, span := tp.Tracer("test").Start(context.Background(), "consume message.created")
	want := "00-" + span.SpanContext().TraceID().String() + "-" + span.SpanContext().SpanID().String() + "-01"

	msg := uuid.Must(uuid.NewV7())
	payload, _ := json.Marshal(map[string]any{"id": msg, "channel_id": e.ch, "community_id": e.comm, "author_id": uuid.Must(uuid.NewV7()),
		"body": "ping", "seq": 7, "mentions": map[string]any{"user_ids": []uuid.UUID{e.me, e.other}}})
	body, _ := json.Marshal(map[string]any{"event_id": uuid.Must(uuid.NewV7()), "event_type": "message.created", "schema_version": 1, "payload": json.RawMessage(payload)})
	envl, err := fanout.Decode(body)
	if err != nil {
		t.Fatal(err)
	}
	if res, err := e.fan.Handle(ctx, envl); err != nil || len(res.Inserted) != 2 {
		t.Fatalf("fan out: %v %+v", err, res)
	}
	span.End()
	rows, err := e.db.Query(`SELECT traceparent FROM notification.outbox_events WHERE event_type = 'notification.created' AND aggregate_id IN
		(SELECT id FROM notification.notifications WHERE object_id = $1)`, msg)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	n := 0
	for rows.Next() {
		var got *string
		if err := rows.Scan(&got); err != nil {
			t.Fatal(err)
		}
		if got == nil || *got != want {
			t.Fatalf("outbox traceparent %v, want %s", got, want)
		}
		n++
	}
	if n != 2 {
		t.Fatalf("one outbox row per recipient: %d", n)
	}
}
