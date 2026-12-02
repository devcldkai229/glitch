package relay

import (
	"context"
	"encoding/json"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"go.opentelemetry.io/otel/trace"

	evts "github.com/devcldkai229/glitch/libs/go/platform/events"
)

const defaultClaimLimit = 100

// Claimer loads and updates messaging.outbox_events.
type Claimer struct {
	Pool  *pgxpool.Pool
	Limit int
}

func (c *Claimer) limit() int {
	if c.Limit <= 0 {
		return defaultClaimLimit
	}
	return c.Limit
}

// ClaimDue locks up to Limit unpublished due rows (SKIP LOCKED).
func (c *Claimer) ClaimDue(ctx context.Context) ([]Event, pgx.Tx, error) {
	tx, err := c.Pool.Begin(ctx)
	if err != nil {
		return nil, nil, err
	}
	rows, err := tx.Query(ctx, `
		SELECT event_id, aggregate_type, aggregate_id, aggregate_version, event_type,
		       schema_version, occurred_at, payload, headers, traceparent, attempts
		  FROM messaging.outbox_events
		 WHERE published_at IS NULL AND next_attempt_at <= now()
		 ORDER BY next_attempt_at, created_at
		 LIMIT $1
		 FOR UPDATE SKIP LOCKED`, c.limit())
	if err != nil {
		_ = tx.Rollback(ctx)
		return nil, nil, err
	}
	defer rows.Close()

	var out []Event
	for rows.Next() {
		var e Event
		if err := rows.Scan(
			&e.EventID, &e.AggregateType, &e.AggregateID, &e.AggregateVersion, &e.EventType,
			&e.SchemaVersion, &e.OccurredAt, &e.Payload, &e.Headers, &e.Traceparent, &e.Attempts,
		); err != nil {
			_ = tx.Rollback(ctx)
			return nil, nil, err
		}
		out = append(out, e)
	}
	if err := rows.Err(); err != nil {
		_ = tx.Rollback(ctx)
		return nil, nil, err
	}
	return out, tx, nil
}

// MarkPublished sets published_at for successful event ids inside tx.
func (c *Claimer) MarkPublished(ctx context.Context, tx pgx.Tx, ids []uuid.UUID) error {
	if len(ids) == 0 {
		return nil
	}
	_, err := tx.Exec(ctx, `
		UPDATE messaging.outbox_events
		   SET published_at = now(), attempts = attempts + 1
		 WHERE event_id = ANY($1)`, ids)
	return err
}

// MarkFailed increments attempts and schedules backoff for failed ids.
func (c *Claimer) MarkFailed(ctx context.Context, tx pgx.Tx, ids []uuid.UUID, code string) error {
	if len(ids) == 0 {
		return nil
	}
	// Per-row backoff using current attempts; SQL uses least(5m, 1s * 2^least(attempts,8))
	_, err := tx.Exec(ctx, `
		UPDATE messaging.outbox_events
		   SET attempts = attempts + 1,
		       next_attempt_at = now() + least(interval '5 minutes', interval '1 second' * power(2, least(attempts, 8))),
		       failure_code = $2
		 WHERE event_id = ANY($1)`, ids, code)
	return err
}

// CleanupPublished deletes published rows older than retention.
func (c *Claimer) CleanupPublished(ctx context.Context, olderThan time.Duration, batch int) (int64, error) {
	if batch <= 0 {
		batch = 5000
	}
	secs := int(olderThan.Seconds())
	if secs <= 0 {
		secs = int((24 * time.Hour).Seconds())
	}
	tag, err := c.Pool.Exec(ctx, `
		DELETE FROM messaging.outbox_events
		 WHERE event_id IN (
		   SELECT event_id FROM messaging.outbox_events
		    WHERE created_at < now() - make_interval(secs => $1)
		      AND published_at IS NOT NULL AND published_at < now() - make_interval(secs => $1)
		    LIMIT $2
		 )`, secs, batch)
	if err != nil {
		return 0, err
	}
	return tag.RowsAffected(), nil
}

// ProcessOnce claims, publishes via pub, and commits marks. Returns processed count.
func (c *Claimer) ProcessOnce(ctx context.Context, pub Publisher) (int, error) {
	events, tx, err := c.ClaimDue(ctx)
	if err != nil {
		return 0, err
	}
	if len(events) == 0 {
		_ = tx.Rollback(ctx)
		return 0, nil
	}
	defer func() { _ = tx.Rollback(ctx) }()

	var okIDs, failIDs []uuid.UUID
	failCode := "publish_failed"
	dms, err := directParticipants(ctx, tx, events)
	if err != nil {
		return 0, err
	}
	for _, e := range events {
		env, ch, err := BuildEnvelope(e)
		if err != nil {
			failIDs = append(failIDs, e.EventID)
			failCode = "bad_envelope"
			continue
		}
		// A DM (GL-ADR-031) has no Community ACL behind its channel id: its
		// events go to the two participants' private streams instead of rt:ch.
		targets := []string{ch}
		if users, ok := dms[env.ChannelID]; ok && strings.HasPrefix(ch, "rt:ch:") {
			targets = []string{"rt:user:" + users[0], "rt:user:" + users[1]}
		}
		// The delivery span continues the producing request's trace (GL-ADR-051, R-12).
		pctx, span := evts.Start(evts.FromTraceParent(ctx, env.Traceparent), trace.SpanKindProducer, "publish", e.EventType)
		perr := publishAll(pctx, pub, targets, env)
		span.End()
		if perr != nil {
			failIDs = append(failIDs, e.EventID)
			continue
		}
		okIDs = append(okIDs, e.EventID)
	}
	if err := c.MarkPublished(ctx, tx, okIDs); err != nil {
		return 0, err
	}
	if err := c.MarkFailed(ctx, tx, failIDs, failCode); err != nil {
		return 0, err
	}
	if err := tx.Commit(ctx); err != nil {
		return 0, err
	}
	return len(okIDs) + len(failIDs), nil
}

// directParticipants maps the channel ids of this batch that are direct
// conversations to their two users: one PK lookup (= ANY) per batch, inside
// the claim transaction.
func directParticipants(ctx context.Context, tx pgx.Tx, events []Event) (map[string][2]string, error) {
	ids := make([]uuid.UUID, 0, len(events))
	seen := map[uuid.UUID]bool{}
	for _, e := range events {
		var meta struct {
			ChannelID string `json:"channel_id"`
		}
		if json.Unmarshal(e.Payload, &meta) != nil {
			continue
		}
		if id, err := uuid.Parse(meta.ChannelID); err == nil && !seen[id] {
			seen[id] = true
			ids = append(ids, id)
		}
	}
	out := map[string][2]string{}
	if len(ids) == 0 {
		return out, nil
	}
	rows, err := tx.Query(ctx, `SELECT id, user_low_id, user_high_id FROM messaging.direct_conversations WHERE id = ANY($1)`, ids)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var id, low, high uuid.UUID
		if err := rows.Scan(&id, &low, &high); err != nil {
			return nil, err
		}
		out[id.String()] = [2]string{low.String(), high.String()}
	}
	return out, rows.Err()
}

// publishAll sends one envelope to several Redis channels. A FanoutPublisher
// publishes the durable copy (SNS) once; otherwise each target is a Publish.
func publishAll(ctx context.Context, pub Publisher, targets []string, env Envelope) error {
	if len(targets) == 1 {
		return pub.Publish(ctx, targets[0], env)
	}
	if f, ok := pub.(FanoutPublisher); ok {
		return f.PublishFanout(ctx, targets, env)
	}
	for _, t := range targets {
		if err := pub.Publish(ctx, t, env); err != nil {
			return err
		}
	}
	return nil
}
