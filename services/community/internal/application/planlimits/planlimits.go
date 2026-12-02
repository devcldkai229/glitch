// Package planlimits keeps communities.member_limit in step with the
// community's plan (subscription-api-plan §5 option A): on
// entitlement.changed for a COMMUNITY subscriber, the limit is re-resolved
// from Subscription #13 (the event may carry no features when it falls back
// to the FREE default) and stored.
package planlimits

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/devcldkai229/glitch/services/community/internal/ports"
	"github.com/google/uuid"
)

// Store writes the column.
type Store interface {
	SetMemberLimit(ctx context.Context, communityID uuid.UUID, limit *int, now time.Time) (bool, error)
}

// Consumer handles entitlement.changed.
type Consumer struct {
	Plans ports.Entitlements
	Store Store
	Now   func() time.Time
}

// HandleMessage processes one SQS body (relay envelope, raw delivery).
func (c *Consumer) HandleMessage(ctx context.Context, body []byte) error {
	var env struct {
		EventType string          `json:"event_type"`
		Payload   json.RawMessage `json:"payload"`
	}
	if err := json.Unmarshal(body, &env); err != nil || env.EventType != "entitlement.changed" {
		return nil
	}
	var p struct {
		SubscriberType string    `json:"subscriber_type"`
		SubscriberID   uuid.UUID `json:"subscriber_id"`
	}
	if err := json.Unmarshal(env.Payload, &p); err != nil || p.SubscriberType != "COMMUNITY" || p.SubscriberID == uuid.Nil {
		return nil
	}
	e, err := c.Plans.Feature(ctx, "COMMUNITY", p.SubscriberID, "community.member_limit")
	if err != nil {
		return fmt.Errorf("planlimits: resolve: %w", err) // redelivered
	}
	var limit *int
	if e.Limit != nil {
		n := int(*e.Limit)
		limit = &n
	}
	now := time.Now().UTC()
	if c.Now != nil {
		now = c.Now().UTC()
	}
	_, err = c.Store.SetMemberLimit(ctx, p.SubscriberID, limit, now)
	return err
}
