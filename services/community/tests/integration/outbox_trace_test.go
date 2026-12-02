package integration_test

import (
	"context"
	"database/sql"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"go.opentelemetry.io/otel/trace"

	"github.com/devcldkai229/glitch/services/community/internal/domain/role"
	"github.com/devcldkai229/glitch/services/community/internal/ports"
)

// R-12: an outbox event written inside a traced request stores its W3C
// traceparent, so the relay's publish span continues the same trace; without
// a span the column stays NULL (background jobs).
func TestOutboxStoresTraceparent(t *testing.T) {
	dsn, cleanup := startPostgres(t)
	t.Cleanup(cleanup)
	migrateCommunity(t, dsn)
	repo := openRepo(t, dsn)

	tid, _ := trace.TraceIDFromHex("4bf92f3577b34da6a3ce929d0e0e4736")
	sid, _ := trace.SpanIDFromHex("00f067aa0ba902b7")
	ctx := trace.ContextWithSpanContext(context.Background(),
		trace.NewSpanContext(trace.SpanContextConfig{TraceID: tid, SpanID: sid, TraceFlags: trace.FlagsSampled}))

	create := func(ctx context.Context, slug string) ports.CreateCommunityInput {
		in := ports.CreateCommunityInput{
			ID: uuid.Must(uuid.NewV7()), OwnerUserID: uuid.Must(uuid.NewV7()),
			Slug: slug, SlugNormalized: slug, Name: slug, Visibility: "PUBLIC", JoinPolicy: "OPEN",
			EveryoneAllow: role.EveryoneDefaultAllow,
			RoleID:        uuid.Must(uuid.NewV7()), MembershipID: uuid.Must(uuid.NewV7()),
			CategoryID: uuid.Must(uuid.NewV7()), GeneralID: uuid.Must(uuid.NewV7()),
			AnnouncementsID: uuid.Must(uuid.NewV7()), AuditID: uuid.Must(uuid.NewV7()),
			OutboxCommunity: uuid.Must(uuid.NewV7()), OutboxGeneral: uuid.Must(uuid.NewV7()),
			OutboxAnnounce: uuid.Must(uuid.NewV7()), Now: time.Now().UTC(),
		}
		if _, err := repo.CreateCommunity(ctx, in); err != nil {
			t.Fatalf("create: %v", err)
		}
		return in
	}
	traced := create(ctx, "trace-on")
	plain := create(context.Background(), "trace-off")

	db, err := sql.Open("pgx", dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	var tp *string
	for _, id := range []uuid.UUID{traced.OutboxCommunity, traced.OutboxGeneral, traced.OutboxAnnounce} {
		if err := db.QueryRow(`SELECT traceparent FROM community.outbox_events WHERE event_id = $1`, id).Scan(&tp); err != nil {
			t.Fatal(err)
		}
		if tp == nil || !strings.Contains(*tp, "4bf92f3577b34da6a3ce929d0e0e4736") {
			t.Fatalf("traced event %s: traceparent %v", id, tp)
		}
	}
	if err := db.QueryRow(`SELECT traceparent FROM community.outbox_events WHERE event_id = $1`, plain.OutboxCommunity).Scan(&tp); err != nil {
		t.Fatal(err)
	}
	if tp != nil {
		t.Fatalf("untraced event has traceparent %q", *tp)
	}
}
