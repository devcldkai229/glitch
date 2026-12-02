package postgres

import (
	"context"
	"encoding/json"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// notifyOutboxSQL wakes cmd/outbox-relay (LISTEN messaging_outbox); delivered on COMMIT.
const notifyOutboxSQL = `SELECT pg_notify('messaging_outbox', '')`

// outboxEvent is one row of messaging.outbox_events written in the caller's transaction.
type outboxEvent struct {
	ID               uuid.UUID
	AggregateType    string
	AggregateID      uuid.UUID
	AggregateVersion *int64
	EventType        string
	Payload          any
	At               time.Time
}

// insertOutbox writes the event and the relay notification inside tx (GL-ADR-009:
// state change and event commit together, ACK only after COMMIT).
func insertOutbox(ctx context.Context, tx pgx.Tx, ev outboxEvent) error {
	payload, err := json.Marshal(ev.Payload)
	if err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `
		INSERT INTO messaging.outbox_events (
			event_id, aggregate_type, aggregate_id, aggregate_version, event_type,
			schema_version, occurred_at, created_at, payload, next_attempt_at, traceparent
		) VALUES ($1, $2, $3, $4, $5, 1, $6, $6, $7, $6, $8)`,
		ev.ID, ev.AggregateType, ev.AggregateID, ev.AggregateVersion, ev.EventType, ev.At, payload, traceOf(ctx)); err != nil {
		return err
	}
	_, err = tx.Exec(ctx, notifyOutboxSQL)
	return err
}

func int64Ptr(v int64) *int64 { return &v }
