// Package relay publishes publishing.outbox_events to the domain-events SNS
// topic (event-backbone §2.5, same envelope as Community and Messaging) and
// announces engagement changes of discoverable Glints once a minute.
package relay

import (
	"context"
	"encoding/json"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"go.opentelemetry.io/otel/trace"

	evts "github.com/devcldkai229/glitch/libs/go/platform/events"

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
	// TraceParent is the producing request's trace (GL-ADR-051), "" when none.
	TraceParent string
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
		SELECT event_id, aggregate_type, aggregate_id, aggregate_version, event_type, schema_version, occurred_at, payload,
		       coalesce(trace_parent, '')
		  FROM publishing.outbox_events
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
		// The delivery span continues the producing request's trace (GL-ADR-051).
		pctx, span := evts.Start(evts.FromTraceParent(ctx, e.TraceParent), trace.SpanKindProducer, "publish", e.EventType)
		err := r.Publisher.Publish(pctx, BuildEnvelope(e))
		span.End()
		if err != nil {
			obs.Logf(ctx, "relay: publish %s %s: %v", e.EventType, e.EventID, err)
			failed = append(failed, e.EventID)
			continue
		}
		ok = append(ok, e.EventID)
	}
	if len(ok) > 0 {
		if _, err := tx.Exec(ctx, `UPDATE publishing.outbox_events SET published_at = now(), attempts = attempts + 1,
			lease_owner = NULL, lease_until = NULL, failure_code = NULL WHERE event_id = ANY($1)`, ok); err != nil {
			return 0, err
		}
	}
	if len(failed) > 0 {
		if _, err := tx.Exec(ctx, `UPDATE publishing.outbox_events SET attempts = attempts + 1, failure_code = 'publish_failed',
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
	tag, err := r.Pool.Exec(ctx, `DELETE FROM publishing.outbox_events WHERE event_id IN (
		SELECT event_id FROM publishing.outbox_events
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

// EmitEngagement writes one glint.engagement outbox row per discoverable
// Glint of the last 7 days whose reaction or comment total changed since the
// last announcement, and records the new marks, in one transaction. Uses
// idx_glints_discoverable for the window. Returns how many it announced.
func EmitEngagement(ctx context.Context, pool *pgxpool.Pool, now time.Time) (int, error) {
	tx, err := pool.Begin(ctx)
	if err != nil {
		return 0, err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	var got bool
	if err := tx.QueryRow(ctx, `SELECT pg_try_advisory_xact_lock($1)`, engagementLock).Scan(&got); err != nil || !got {
		return 0, err
	}
	rows, err := tx.Query(ctx, `
		SELECT g.id, g.reaction_count, g.comment_count, g.community_id, g.channel_id
		  FROM publishing.glints g
		  LEFT JOIN publishing.engagement_marks m ON m.glint_id = g.id
		 WHERE g.state = 'PUBLISHED' AND g.discoverable AND g.audience = 'PUBLIC'
		   AND g.published_at >= $1::timestamptz - interval '7 days'
		   AND (m.glint_id IS NULL OR m.reactions <> g.reaction_count OR m.comments <> g.comment_count)
		 ORDER BY g.published_at DESC, g.id DESC
		 LIMIT $2`, now, MaxEngagementBatch)
	if err != nil {
		return 0, err
	}
	type changed struct {
		id                  uuid.UUID
		reactions, comments int64
		community, channel  *uuid.UUID
	}
	list, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (changed, error) {
		var c changed
		err := row.Scan(&c.id, &c.reactions, &c.comments, &c.community, &c.channel)
		return c, err
	})
	if err != nil || len(list) == 0 {
		return 0, err
	}
	for _, c := range list {
		payload, _ := json.Marshal(map[string]any{
			"glint_id": c.id, "reactions": c.reactions, "comments": c.comments, "observed_at": now,
			"community_id": c.community, "channel_id": c.channel,
		})
		if _, err := tx.Exec(ctx, `INSERT INTO publishing.outbox_events (event_id, aggregate_type, aggregate_id,
			event_type, occurred_at, created_at, payload, next_attempt_at) VALUES ($1, 'glints', $2, 'glint.engagement', $3, now(), $4, now())`,
			uuid.Must(uuid.NewV7()), c.id, now, payload); err != nil {
			return 0, err
		}
		if _, err := tx.Exec(ctx, `INSERT INTO publishing.engagement_marks (glint_id, reactions, comments, emitted_at)
			VALUES ($1, $2, $3, $4) ON CONFLICT (glint_id) DO UPDATE
			SET reactions = EXCLUDED.reactions, comments = EXCLUDED.comments, emitted_at = EXCLUDED.emitted_at`,
			c.id, c.reactions, c.comments, now); err != nil {
			return 0, err
		}
	}
	return len(list), tx.Commit(ctx)
}
