package integration_test

import (
	"context"
	"database/sql"
	"encoding/json"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	_ "github.com/jackc/pgx/v5/stdlib"
	"github.com/pressly/goose/v3"

	"github.com/devcldkai229/glitch/services/messaging/internal/relay"
	"github.com/devcldkai229/glitch/services/messaging/migrations"
)

func TestOutboxRelayProcessOnce(t *testing.T) {
	dsn, cleanup := startPostgres(t)
	t.Cleanup(cleanup)

	db, err := sql.Open("pgx", dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })

	if _, err := db.Exec(`CREATE SCHEMA IF NOT EXISTS messaging`); err != nil {
		t.Fatal(err)
	}
	if err := goose.SetDialect("postgres"); err != nil {
		t.Fatal(err)
	}
	goose.SetBaseFS(migrations.Files)
	goose.SetTableName("messaging.goose_db_version")
	if err := goose.Up(db, "."); err != nil {
		t.Fatalf("goose up: %v", err)
	}

	ctx := context.Background()
	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)

	eventID := uuid.Must(uuid.NewV7())
	aggID := uuid.Must(uuid.NewV7())
	channelID := uuid.Must(uuid.NewV7())
	communityID := uuid.Must(uuid.NewV7())
	payload, _ := json.Marshal(map[string]any{
		"id": aggID.String(), "channel_id": channelID.String(),
		"community_id": communityID.String(), "seq": 1,
	})
	_, err = pool.Exec(ctx, `
		INSERT INTO messaging.outbox_events (
			event_id, aggregate_type, aggregate_id, event_type, schema_version,
			occurred_at, created_at, payload, next_attempt_at
		) VALUES ($1,'message',$2,'message.created',1,now(),now(),$3,now())`,
		eventID, aggID, payload)
	if err != nil {
		t.Fatalf("insert outbox: %v", err)
	}

	pub := &relay.RecordingPublisher{}
	claimer := &relay.Claimer{Pool: pool, Limit: 100}
	n, err := claimer.ProcessOnce(ctx, pub)
	if err != nil {
		t.Fatalf("process: %v", err)
	}
	if n != 1 {
		t.Fatalf("processed=%d", n)
	}
	if len(pub.Calls) != 1 {
		t.Fatalf("publishes=%d", len(pub.Calls))
	}
	wantCh := "rt:ch:" + channelID.String()
	if pub.Calls[0].Channel != wantCh {
		t.Fatalf("channel=%s want %s", pub.Calls[0].Channel, wantCh)
	}
	if pub.Calls[0].Envelope.EventType != "message.created" {
		t.Fatalf("event_type=%s", pub.Calls[0].Envelope.EventType)
	}

	var publishedAt *time.Time
	err = pool.QueryRow(ctx, `SELECT published_at FROM messaging.outbox_events WHERE event_id=$1`, eventID).Scan(&publishedAt)
	if err != nil {
		t.Fatal(err)
	}
	if publishedAt == nil {
		t.Fatal("expected published_at set")
	}

	// Second pass should be idle.
	n, err = claimer.ProcessOnce(ctx, pub)
	if err != nil {
		t.Fatal(err)
	}
	if n != 0 {
		t.Fatalf("second process=%d", n)
	}
}
