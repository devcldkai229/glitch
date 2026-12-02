package integration_test

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"

	"github.com/devcldkai229/glitch/services/broadcast/internal/adapters/outbound/postgres"
	"github.com/devcldkai229/glitch/services/broadcast/internal/domain/live"
)

// TestOutboxCarriesTheStartTrace (GL-ADR-051): the host's start request is
// traced; the watcher marks the broadcast LIVE later without a trace, and
// broadcast.started is still written with the start request's traceparent.
func TestOutboxCarriesTheStartTrace(t *testing.T) {
	pool := migrated(t)
	s := &postgres.Store{Pool: pool}
	now := time.Now().UTC().Truncate(time.Microsecond)
	b := live.Broadcast{ID: uuid.Must(uuid.NewV7()), HostID: uuid.Must(uuid.NewV7()), Origin: live.OriginPersonal, Title: "Trace",
		Orientation: "PORTRAIT", Audience: live.AudiencePublic, GiftsEnabled: true, ChatMode: "OPEN", StreamKey: live.NewStreamKey(), CreatedAt: now}
	if err := s.Create(context.Background(), b); err != nil {
		t.Fatal(err)
	}
	tp := sdktrace.NewTracerProvider()
	defer func() { _ = tp.Shutdown(context.Background()) }()
	reqCtx, span := tp.Tracer("test").Start(context.Background(), "POST /v1/broadcasts/{id}/start")
	_, hash := live.NewPublishSecret()
	started, err := s.StartGeneration(reqCtx, b.ID, 1, live.NewStreamKey(), hash, "room", 0, now)
	span.End()
	if err != nil {
		t.Fatal(err)
	}
	if _, moved, err := s.MarkLive(context.Background(), b.ID, started.Generation, now.Add(time.Second)); err != nil || !moved {
		t.Fatalf("mark live: %v %v", moved, err)
	}
	var tpStored *string
	if err := pool.QueryRow(context.Background(), `SELECT trace_parent FROM broadcast.outbox_events
		WHERE aggregate_id = $1 AND event_type = 'broadcast.started'`, b.ID).Scan(&tpStored); err != nil {
		t.Fatal(err)
	}
	if tpStored == nil || !strings.Contains(*tpStored, span.SpanContext().TraceID().String()) {
		t.Fatalf("broadcast.started continues the start request's trace: %v", tpStored)
	}
}
