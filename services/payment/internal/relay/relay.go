// Package relay delivers Payment outbox events to their owner service
// (GL-ADR-053): an HTTP POST of a structured CloudEvent to the owner's
// internal callback, authenticated with the owner's internal key. At least
// once: the owner is idempotent on the event id and on the intent state.
// Failures back off up to a minute; after MaxAttempts an event is a dead
// letter (failure_code dead_letter) until replayed.
package relay

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"go.opentelemetry.io/otel/propagation"
	"go.opentelemetry.io/otel/trace"

	"github.com/devcldkai229/glitch/libs/go/platform/events"
	"github.com/devcldkai229/glitch/services/payment/internal/adapters/outbound/snspub"

	"github.com/devcldkai229/glitch/libs/go/platform/obs"
)

// MaxAttempts before an event becomes a dead letter.
const MaxAttempts = 12

// Owner is where one owner service takes its events.
type Owner struct {
	URL string // e.g. http://127.0.0.1:8094/internal/v1/payment-events
	Key string // that service's internal key
}

// Bus publishes the event-bus copy of an event (GL-ADR-058: Notification).
type Bus interface {
	Publish(ctx context.Context, e snspub.Event) error
}

// Relay claims due events (FOR UPDATE SKIP LOCKED) and delivers each on its
// channel: the owner's callback, or the event bus.
type Relay struct {
	Pool   *pgxpool.Pool
	Owners map[string]Owner
	HTTP   *http.Client
	Bus    Bus // nil: bus rows fail (they are written only when the bus is configured)
}

type row struct {
	id        uuid.UUID
	aggregate uuid.UUID
	eventType string
	owner     string
	at        time.Time
	payload   json.RawMessage
	trace     *string
	channel   string
}

// ProcessOnce delivers one batch; returns how many it handled.
func (r *Relay) ProcessOnce(ctx context.Context) (int, error) {
	tx, err := r.Pool.Begin(ctx)
	if err != nil {
		return 0, err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	rows, err := tx.Query(ctx, `SELECT event_id, aggregate_id, event_type, owner, occurred_at, payload, trace_parent, channel
		FROM payment.outbox_events WHERE published_at IS NULL AND next_attempt_at <= now()
		ORDER BY next_attempt_at LIMIT 50 FOR UPDATE SKIP LOCKED`)
	if err != nil {
		return 0, err
	}
	batch, err := pgx.CollectRows(rows, func(rw pgx.CollectableRow) (row, error) {
		var x row
		err := rw.Scan(&x.id, &x.aggregate, &x.eventType, &x.owner, &x.at, &x.payload, &x.trace, &x.channel)
		return x, err
	})
	if err != nil || len(batch) == 0 {
		return 0, err
	}
	var ok, failed []uuid.UUID
	for _, e := range batch {
		tp := ""
		if e.trace != nil {
			tp = *e.trace
		}
		pctx, span := events.Start(events.FromTraceParent(ctx, tp), trace.SpanKindProducer, "deliver", e.eventType)
		err := r.deliver(pctx, e)
		if err != nil {
			span.RecordError(err)
			obs.Logf(ctx, "payment relay: %s %s → %s: %v", e.eventType, e.id, e.owner, err)
			failed = append(failed, e.id)
		} else {
			ok = append(ok, e.id)
		}
		span.End()
	}
	if len(ok) > 0 {
		if _, err := tx.Exec(ctx, `UPDATE payment.outbox_events SET published_at = now(), attempts = attempts + 1, failure_code = NULL
			WHERE event_id = ANY($1)`, ok); err != nil {
			return 0, err
		}
	}
	if len(failed) > 0 {
		if _, err := tx.Exec(ctx, `UPDATE payment.outbox_events SET attempts = attempts + 1,
			failure_code = CASE WHEN attempts + 1 >= $2 THEN 'dead_letter' ELSE 'deliver_failed' END,
			next_attempt_at = CASE WHEN attempts + 1 >= $2 THEN 'infinity'::timestamptz
				ELSE now() + least(interval '1 minute', interval '500 milliseconds' * power(2, least(attempts, 7))) END
			WHERE event_id = ANY($1)`, failed, MaxAttempts); err != nil {
			return 0, err
		}
	}
	return len(batch), tx.Commit(ctx)
}

// deliver posts one structured CloudEvent with the trace context to the
// owner, or publishes the bus copy.
func (r *Relay) deliver(ctx context.Context, e row) error {
	if e.channel == "bus" {
		if r.Bus == nil {
			return fmt.Errorf("no event bus configured")
		}
		return r.Bus.Publish(ctx, snspub.Event{ID: e.id.String(), Type: e.eventType, Intent: e.aggregate.String(), OccurredAt: e.at, Payload: e.payload})
	}
	o, ok := r.Owners[e.owner]
	if !ok || o.URL == "" || o.Key == "" {
		return fmt.Errorf("no callback configured for %s", e.owner)
	}
	body, err := json.Marshal(map[string]any{
		"specversion": events.SpecVersion, "id": e.id, "source": "/glitch/payment", "type": events.Type(e.eventType),
		"time": e.at.UTC().Format(time.RFC3339Nano), "subject": e.aggregate, "datacontenttype": "application/json", "data": e.payload,
	})
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, o.URL, bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/cloudevents+json")
	req.Header.Set("X-Glitch-Internal-Key", o.Key)
	propagation.TraceContext{}.Inject(ctx, propagation.HeaderCarrier(req.Header))
	resp, err := r.HTTP.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 4096))
	if resp.StatusCode/100 != 2 {
		return fmt.Errorf("owner answered %d", resp.StatusCode)
	}
	return nil
}
