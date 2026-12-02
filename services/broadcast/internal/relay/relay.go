// Package relay publishes broadcast.outbox_events (broadcast.started /
// broadcast.ended) to the domain-events SNS topic with the event-backbone
// envelope (GL-ADR-040). Consumers: Community Discovery, Notification
// (friends are told a friend went live).
package relay

import (
	"context"
	"encoding/json"
	evts "github.com/devcldkai229/glitch/libs/go/platform/events"
	"go.opentelemetry.io/otel/trace"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/devcldkai229/glitch/libs/go/platform/obs"
)

// Envelope is the SNS message body.
type Envelope struct {
	EventID          string          `json:"event_id"`
	EventType        string          `json:"event_type"`
	SchemaVersion    int             `json:"schema_version"`
	AggregateType    string          `json:"aggregate_type"`
	AggregateID      string          `json:"aggregate_id"`
	AggregateVersion *int64          `json:"aggregate_version,omitempty"`
	CommunityID      string          `json:"community_id,omitempty"`
	ChannelID        string          `json:"channel_id,omitempty"`
	OccurredAt       string          `json:"occurred_at"`
	Payload          json.RawMessage `json:"payload"`
}

// Publisher sends one envelope.
type Publisher interface {
	Publish(ctx context.Context, env Envelope) error
}

// Event is one claimed outbox row.
type Event struct {
	EventID          uuid.UUID
	AggregateType    string
	AggregateID      uuid.UUID
	AggregateVersion *int64
	EventType        string
	SchemaVersion    int
	OccurredAt       time.Time
	Payload          []byte
	// TraceParent of the request that wrote the event (GL-ADR-051).
	TraceParent *string
}

// BuildEnvelope maps an outbox row to the wire envelope.
func BuildEnvelope(e Event) Envelope {
	payload := e.Payload
	if len(payload) == 0 || string(payload) == "null" {
		payload = []byte("{}")
	}
	var meta struct {
		CommunityID *string `json:"community_id"`
		ChannelID   *string `json:"channel_id"`
	}
	_ = json.Unmarshal(payload, &meta)
	env := Envelope{
		EventID: e.EventID.String(), EventType: e.EventType, SchemaVersion: e.SchemaVersion,
		AggregateType: e.AggregateType, AggregateID: e.AggregateID.String(), AggregateVersion: e.AggregateVersion,
		OccurredAt: e.OccurredAt.UTC().Format(time.RFC3339Nano), Payload: payload,
	}
	if meta.CommunityID != nil {
		env.CommunityID = *meta.CommunityID
	}
	if meta.ChannelID != nil {
		env.ChannelID = *meta.ChannelID
	}
	return env
}

// Backoff is the retry delay after attempts failures: 1s·2^n, at most 5 min.
func Backoff(attempts int) time.Duration {
	if attempts < 0 {
		attempts = 0
	}
	if attempts > 8 {
		attempts = 8
	}
	d := time.Second << uint(attempts)
	if d > 5*time.Minute {
		return 5 * time.Minute
	}
	return d
}

// Relay claims due rows (FOR UPDATE SKIP LOCKED, so replicas never publish
// the same row at once), publishes them and records the outcome.
type Relay struct {
	Pool      *pgxpool.Pool
	Publisher Publisher
	Limit     int
}

// ProcessOnce handles one batch and returns how many rows it touched.
func (r *Relay) ProcessOnce(ctx context.Context) (int, error) {
	limit := r.Limit
	if limit <= 0 {
		limit = 100
	}
	tx, err := r.Pool.Begin(ctx)
	if err != nil {
		return 0, err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	rows, err := tx.Query(ctx, `
		SELECT event_id, aggregate_type, aggregate_id, aggregate_version, event_type, schema_version, occurred_at, payload, trace_parent
		  FROM broadcast.outbox_events
		 WHERE published_at IS NULL AND COALESCE(next_attempt_at, created_at) <= now()
		 ORDER BY next_attempt_at, created_at
		 LIMIT $1
		 FOR UPDATE SKIP LOCKED`, limit)
	if err != nil {
		return 0, err
	}
	events, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (Event, error) {
		var e Event
		err := row.Scan(&e.EventID, &e.AggregateType, &e.AggregateID, &e.AggregateVersion, &e.EventType,
			&e.SchemaVersion, &e.OccurredAt, &e.Payload, &e.TraceParent)
		return e, err
	})
	if err != nil || len(events) == 0 {
		return 0, err
	}
	var ok, failed []uuid.UUID
	for _, e := range events {
		// The publish span continues the trace of the request that wrote the event.
		pctx, span := evts.Start(evts.FromTraceParent(ctx, deref(e.TraceParent)), trace.SpanKindProducer, "publish", e.EventType)
		err := r.Publisher.Publish(pctx, BuildEnvelope(e))
		if err != nil {
			span.RecordError(err)
		}
		span.End()
		if err != nil {
			obs.Logf(ctx, "relay: publish %s %s: %v", e.EventType, e.EventID, err)
			failed = append(failed, e.EventID)
			continue
		}
		ok = append(ok, e.EventID)
	}
	if len(ok) > 0 {
		if _, err := tx.Exec(ctx, `UPDATE broadcast.outbox_events SET published_at = now(), attempts = attempts + 1,
			lease_owner = NULL, lease_until = NULL, failure_code = NULL WHERE event_id = ANY($1)`, ok); err != nil {
			return 0, err
		}
	}
	if len(failed) > 0 {
		if _, err := tx.Exec(ctx, `UPDATE broadcast.outbox_events SET attempts = attempts + 1, failure_code = 'publish_failed',
			next_attempt_at = now() + least(interval '5 minutes', interval '1 second' * power(2, least(attempts, 8)))
			WHERE event_id = ANY($1)`, failed); err != nil {
			return 0, err
		}
	}
	return len(events), tx.Commit(ctx)
}

// Drain processes batches until none is due or an error occurs.
func (r *Relay) Drain(ctx context.Context) {
	for {
		n, err := r.ProcessOnce(ctx)
		if err != nil {
			if ctx.Err() == nil {
				obs.Logf(ctx, "relay: process: %v", err)
			}
			return
		}
		if n == 0 {
			return
		}
	}
}

// Cleanup deletes rows published more than a day ago, in bounded batches.
func (r *Relay) Cleanup(ctx context.Context) (int64, error) {
	tag, err := r.Pool.Exec(ctx, `DELETE FROM broadcast.outbox_events WHERE event_id IN (
		SELECT event_id FROM broadcast.outbox_events
		 WHERE published_at IS NOT NULL AND published_at < now() - interval '1 day' LIMIT 5000)`)
	if err != nil {
		return 0, err
	}
	return tag.RowsAffected(), nil
}

// engagementLock serializes the engagement scan across replicas.
const engagementLock int64 = 0x676c696e74656e67 // "glinteng"

// MaxEngagementBatch bounds one engagement scan.
const MaxEngagementBatch = 500

func deref(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}
