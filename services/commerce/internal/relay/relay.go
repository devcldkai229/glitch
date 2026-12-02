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
	evts "github.com/devcldkai229/glitch/libs/go/platform/events"
	"go.opentelemetry.io/otel/trace"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/devcldkai229/glitch/libs/go/platform/obs"
)

// Publisher sends one frame to a live-lane channel.
type Publisher interface {
	Publish(ctx context.Context, channel string, frame []byte) error
}

// Channel is the live-lane control channel of a broadcast.
func Channel(broadcast uuid.UUID) string { return "rt:live:" + broadcast.String() }

// GlobalChannel reaches every viewer of every live: each lane node relays it
// to all its rooms (platform-wide announcements such as a LEGENDARY gift).
const GlobalChannel = "rt:live:global"

// Relay claims due outbox rows (FOR UPDATE SKIP LOCKED: replicas never
// publish the same row at once) and records the outcome.
type Relay struct {
	Pool      *pgxpool.Pool
	Publisher Publisher
	Limit     int
	// GiftChanged marks the leaderboards of a gift sent (or refunded) at t
	// stale (GL-ADR-047). Best effort: a lost call heals within LiveBoardTTL.
	GiftChanged func(ctx context.Context, t time.Time)
}

// sentAt reads the original send time of a gift.sent / gift.refunded payload.
func sentAt(payload []byte) (time.Time, bool) {
	var p struct {
		SentAt time.Time `json:"sent_at"`
	}
	if json.Unmarshal(payload, &p) != nil || p.SentAt.IsZero() {
		return time.Time{}, false
	}
	return p.SentAt, true
}

type event struct {
	id        uuid.UUID
	eventType string
	payload   []byte
	trace     *string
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
		Rarity         string    `json:"rarity"`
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
		"sku": p.SKU, "tier": p.Tier, "rarity": p.Rarity, "quantity": p.Quantity,
		"effect": map[string]any{"item_id": p.EffectItemID, "revision": p.EffectRevision}, "at": p.SentAt})
	return Channel(p.BroadcastID), frame, err
}

// LegendaryFrame is the platform-wide announcement of a LEGENDARY gift (ok
// false for any other rarity): every live shows who sent which gift, and a
// click opens the receiving broadcast. Names of people are resolved by the
// viewer (ids only here); the gift name travels in both languages.
func LegendaryFrame(payload []byte) (frame []byte, ok bool, err error) {
	var p struct {
		GiftSendID  uuid.UUID `json:"gift_send_id"`
		BroadcastID uuid.UUID `json:"broadcast_id"`
		SenderID    uuid.UUID `json:"sender_id"`
		RecipientID uuid.UUID `json:"recipient_id"`
		SKU         string    `json:"sku"`
		Rarity      string    `json:"rarity"`
		NameEN      string    `json:"name_en"`
		NameVI      string    `json:"name_vi"`
		Quantity    int       `json:"quantity"`
		SentAt      time.Time `json:"sent_at"`
		// The pinned effect: viewers draw the gift's designed banner from it.
		EffectItemID   uuid.UUID `json:"effect_item_id"`
		EffectRevision int       `json:"effect_revision"`
	}
	if err := json.Unmarshal(payload, &p); err != nil {
		return nil, false, err
	}
	if p.Rarity != "LEGENDARY" || p.GiftSendID == uuid.Nil || p.BroadcastID == uuid.Nil {
		return nil, false, nil
	}
	frame, err = json.Marshal(map[string]any{"type": "legendary", "gift_send_id": p.GiftSendID, "broadcast_id": p.BroadcastID,
		"sender_id": p.SenderID, "recipient_id": p.RecipientID, "sku": p.SKU, "quantity": p.Quantity,
		"gift": map[string]string{"en": p.NameEN, "vi": p.NameVI}, "at": p.SentAt,
		"effect": map[string]any{"item_id": p.EffectItemID, "revision": p.EffectRevision}})
	return frame, err == nil, err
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
		SELECT event_id, event_type, payload, trace_parent FROM commerce.outbox_events
		 WHERE published_at IS NULL AND COALESCE(next_attempt_at, created_at) <= now()
		 ORDER BY next_attempt_at, created_at
		 LIMIT $1
		 FOR UPDATE SKIP LOCKED`, limit)
	if err != nil {
		return 0, err
	}
	events, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (event, error) {
		var e event
		err := row.Scan(&e.id, &e.eventType, &e.payload, &e.trace)
		return e, err
	})
	if err != nil || len(events) == 0 {
		return 0, err
	}
	var ok, failed []uuid.UUID
	kind := map[uuid.UUID]string{}
	for _, e := range events {
		kind[e.id] = e.eventType
		// The delivery span continues the trace of the request that wrote it (GL-ADR-051).
		ectx, span := evts.Start(evts.FromTraceParent(ctx, derefTrace(e.trace)), trace.SpanKindProducer, "publish", e.eventType)
		ctx := ectx
		if e.eventType == "live.goal_changed" {
			// Viewers refetch the live's board (GL-ADR-046); the frame carries no numbers.
			var g struct {
				BroadcastID uuid.UUID `json:"broadcast_id"`
			}
			if json.Unmarshal(e.payload, &g) == nil && g.BroadcastID != uuid.Nil {
				if err := r.Publisher.Publish(ctx, Channel(g.BroadcastID), []byte(`{"type":"goal"}`)); err != nil {
					obs.Logf(ctx, "relay: publish %s %s: %v", e.eventType, e.id, err)
					failed = append(failed, e.id)
					span.End()
					continue
				}
			}
		}
		if e.eventType == "gift.sent" {
			ch, frame, ferr := GiftFrame(e.payload)
			if ferr == nil {
				ferr = r.Publisher.Publish(ctx, ch, frame)
			}
			// LEGENDARY: also on every live (at-least-once; lanes drop repeats by gift_send_id).
			if lf, legendary, lerr := LegendaryFrame(e.payload); ferr == nil && lerr == nil && legendary {
				ferr = r.Publisher.Publish(ctx, GlobalChannel, lf)
			}
			if ferr != nil {
				obs.Logf(ctx, "relay: publish %s %s: %v", e.eventType, e.id, ferr)
				failed = append(failed, e.id)
				span.End()
				continue
			}
		}
		if (e.eventType == "gift.sent" || e.eventType == "gift.refunded") && r.GiftChanged != nil {
			if t, has := sentAt(e.payload); has {
				r.GiftChanged(ctx, t)
			}
		}
		span.End()
		ok = append(ok, e.id)
	}
	for _, id := range ok {
		published.WithLabelValues("commerce", kind[id]).Inc()
	}
	for _, id := range failed {
		publishFailures.WithLabelValues("commerce", kind[id]).Inc()
	}
	if len(ok) > 0 {
		if _, err := tx.Exec(ctx, `UPDATE commerce.outbox_events SET published_at = now(), attempts = attempts + 1,
			failure_code = NULL WHERE event_id = ANY($1)`, ok); err != nil {
			return 0, err
		}
	}
	if len(failed) > 0 {
		// Backoff up to a minute; after MaxAttempts the event is a dead letter
		// (never due again, counted, replayable through the internal API).
		if _, err := tx.Exec(ctx, `UPDATE commerce.outbox_events SET attempts = attempts + 1,
			failure_code = CASE WHEN attempts + 1 >= $2 THEN 'dead_letter' ELSE 'publish_failed' END,
			next_attempt_at = CASE WHEN attempts + 1 >= $2 THEN 'infinity'::timestamptz
				ELSE now() + least(interval '1 minute', interval '250 milliseconds' * power(2, least(attempts, 8))) END
			WHERE event_id = ANY($1)`, failed, MaxAttempts); err != nil {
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

// Cleanup deletes rows delivered more than a day ago, in bounded batches.
func (r *Relay) Cleanup(ctx context.Context) (int64, error) {
	tag, err := r.Pool.Exec(ctx, `DELETE FROM commerce.outbox_events WHERE event_id IN (
		SELECT event_id FROM commerce.outbox_events
		 WHERE published_at IS NOT NULL AND published_at < now() - interval '1 day' LIMIT 1000)`)
	return tag.RowsAffected(), err
}

func derefTrace(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}
