// Package relay delivers committed Flares events. gift.sent becomes a "gift"
// frame on the broadcast's live-lane channel (rt:live:{broadcast}, GL-ADR-041);
// the lane fans it out unsampled and drops duplicates by gift_send_id, so an
// at-least-once relay is safe. Other events have no consumer yet and are
// marked delivered.
package relay

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Publisher sends one frame to a live-lane channel.
type Publisher interface {
	Publish(ctx context.Context, channel string, frame []byte) error
}

// Channel is the live-lane control channel of a broadcast.
func Channel(broadcast uuid.UUID) string { return "rt:live:" + broadcast.String() }

// Relay claims due outbox rows (FOR UPDATE SKIP LOCKED: replicas never
// publish the same row at once) and records the outcome.
type Relay struct {
	Pool      *pgxpool.Pool
	Publisher Publisher
	Limit     int
}

type event struct {
	id        uuid.UUID
	eventType string
	payload   []byte
}

// GiftFrame turns a gift.sent payload into the lane frame (no balances, no
// prices: viewers only see who sent what).
func GiftFrame(payload []byte) (channel string, frame []byte, err error) {
	var p struct {
		GiftSendID     uuid.UUID `json:"gift_send_id"`
		BroadcastID    uuid.UUID `json:"broadcast_id"`
		SenderID       uuid.UUID `json:"sender_id"`
		SKU            string    `json:"sku"`
		Tier           string    `json:"tier"`
		Quantity       int       `json:"quantity"`
		EffectItemID   uuid.UUID `json:"effect_item_id"`
		EffectRevision int       `json:"effect_revision"`
		SentAt         time.Time `json:"sent_at"`
	}
	if err := json.Unmarshal(payload, &p); err != nil {
		return "", nil, err
	}
	if p.GiftSendID == uuid.Nil || p.BroadcastID == uuid.Nil {
		return "", nil, fmt.Errorf("relay: gift.sent without ids")
	}
	frame, err = json.Marshal(map[string]any{"type": "gift", "gift_send_id": p.GiftSendID, "sender_id": p.SenderID,
		"sku": p.SKU, "tier": p.Tier, "quantity": p.Quantity,
		"effect": map[string]any{"item_id": p.EffectItemID, "revision": p.EffectRevision}, "at": p.SentAt})
	return Channel(p.BroadcastID), frame, err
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
		SELECT event_id, event_type, payload FROM commerce.outbox_events
		 WHERE published_at IS NULL AND COALESCE(next_attempt_at, created_at) <= now()
		 ORDER BY next_attempt_at, created_at
		 LIMIT $1
		 FOR UPDATE SKIP LOCKED`, limit)
	if err != nil {
		return 0, err
	}
	events, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (event, error) {
		var e event
		err := row.Scan(&e.id, &e.eventType, &e.payload)
		return e, err
	})
	if err != nil || len(events) == 0 {
		return 0, err
	}
	var ok, failed []uuid.UUID
	for _, e := range events {
		if e.eventType == "gift.sent" {
			ch, frame, ferr := GiftFrame(e.payload)
			if ferr == nil {
				ferr = r.Publisher.Publish(ctx, ch, frame)
			}
			if ferr != nil {
				log.Printf("relay: publish %s %s: %v", e.eventType, e.id, ferr)
				failed = append(failed, e.id)
				continue
			}
		}
		ok = append(ok, e.id)
	}
	if len(ok) > 0 {
		if _, err := tx.Exec(ctx, `UPDATE commerce.outbox_events SET published_at = now(), attempts = attempts + 1,
			failure_code = NULL WHERE event_id = ANY($1)`, ok); err != nil {
			return 0, err
		}
	}
	if len(failed) > 0 {
		if _, err := tx.Exec(ctx, `UPDATE commerce.outbox_events SET attempts = attempts + 1, failure_code = 'publish_failed',
			next_attempt_at = now() + least(interval '1 minute', interval '250 milliseconds' * power(2, least(attempts, 8)))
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
				log.Printf("relay: process: %v", err)
			}
			return
		}
		if n == 0 {
			return
		}
	}
}

// Cleanup deletes rows delivered more than a day ago, in bounded batches.
func (r *Relay) Cleanup(ctx context.Context) (int64, error) {
	tag, err := r.Pool.Exec(ctx, `DELETE FROM commerce.outbox_events WHERE event_id IN (
		SELECT event_id FROM commerce.outbox_events
		 WHERE published_at IS NOT NULL AND published_at < now() - interval '1 day' LIMIT 1000)`)
	return tag.RowsAffected(), err
}
