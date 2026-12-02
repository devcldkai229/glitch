// Package erasure is Subscription's step of the account erasure saga: the
// user's own (USER) subscription is cancelled at once through the normal
// state machine (open invoice voided, entitlements cleared, outbox events),
// saved cards are removed,
// then subscription.user_erasure_completed answers Identity. Community
// subscriptions stay with their community (archived by Community).
package erasure

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/devcldkai229/glitch/services/subscription/internal/domain/subscription"
	"github.com/devcldkai229/glitch/services/subscription/internal/ports"
	"github.com/google/uuid"

	"github.com/devcldkai229/glitch/libs/go/platform/obs"
)

// Store is what erasure needs from the subscription store.
type Store interface {
	CurrentFor(ctx context.Context, subscriberType string, subscriberID uuid.UUID) (*ports.SubState, error)
	Mutate(ctx context.Context, id uuid.UUID, expectedVersion *int64, decide func(ports.SubState) (ports.SubChange, error)) (ports.SubState, error)
	WriteErasureCompleted(ctx context.Context, userID, requestID uuid.UUID, now time.Time) error
}

// Cards erases a holder's saved cards (the Payment Service's vault, GL-ADR-059).
type Cards interface {
	EraseHolder(ctx context.Context, subscriberType string, subscriberID uuid.UUID) error
}

// Consumer handles identity.user.deletion_started (idempotent).
type Consumer struct {
	Store Store
	Cards Cards // nil: no vault configured
	Now   func() time.Time
}

func (c *Consumer) now() time.Time {
	if c.Now != nil {
		return c.Now().UTC()
	}
	return time.Now().UTC()
}

// HandleMessage processes one SQS body (relay envelope, raw delivery).
func (c *Consumer) HandleMessage(ctx context.Context, body []byte) error {
	var env struct {
		EventType string          `json:"event_type"`
		Payload   json.RawMessage `json:"payload"`
	}
	if err := json.Unmarshal(body, &env); err != nil || env.EventType != "identity.user.deletion_started" {
		return nil
	}
	var p struct {
		UserID    uuid.UUID `json:"user_id"`
		RequestID uuid.UUID `json:"request_id"`
		Services  []string  `json:"services"`
	}
	if err := json.Unmarshal(env.Payload, &p); err != nil || p.UserID == uuid.Nil || p.RequestID == uuid.Nil {
		return nil
	}
	if len(p.Services) > 0 && !slices.Contains(p.Services, "subscription") {
		return nil
	}
	if err := c.cancelCurrent(ctx, p.UserID); err != nil {
		return err
	}
	if c.Cards != nil {
		// Fails the message (retried) while the Payment Service is down.
		if err := c.Cards.EraseHolder(ctx, "USER", p.UserID); err != nil {
			return err
		}
	}
	if err := c.Store.WriteErasureCompleted(ctx, p.UserID, p.RequestID, c.now()); err != nil {
		return err
	}
	obs.Logf(ctx, "erasure: request %s: subscriptions closed", p.RequestID)
	return nil
}

func (c *Consumer) cancelCurrent(ctx context.Context, userID uuid.UUID) error {
	cur, err := c.Store.CurrentFor(ctx, "USER", userID)
	if errors.Is(err, ports.ErrNotFound) || (err == nil && cur == nil) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("erasure: current subscription: %w", err)
	}
	_, err = c.Store.Mutate(ctx, cur.Sub.ID, nil, func(st ports.SubState) (ports.SubChange, error) {
		if !st.Sub.Status.Current() {
			return ports.SubChange{}, subscription.ErrNoChange
		}
		now := c.now()
		cancelled := false
		return ports.SubChange{
			Status: subscription.StatusCanceled, Cause: subscription.TransitionCauseCancel,
			EventID: uuid.Must(uuid.NewV7()), Now: now,
			CanceledAt: &now, CancelAtPeriodEnd: &cancelled,
			ClearNextTransition: true, ClearGrace: true, ClearScheduled: true,
			VoidOpenInvoice: st.OpenInvoice != nil,
			Snapshot:        ports.SnapshotClear,
		}, nil
	})
	if errors.Is(err, ports.ErrNotFound) {
		return nil
	}
	return err
}
