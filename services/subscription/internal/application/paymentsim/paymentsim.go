// Package paymentsim is #12, the payment-provider webhook simulator (FR-106).
// It exists only when SUBSCRIPTION_SIMULATOR=enabled and never touches a real
// payment system (FR-109: no card data). An event key is processed once
// (F-036); events for invoices that are no longer ISSUED are recorded and ignored.
package paymentsim

import (
	"context"
	"errors"
	"time"

	"github.com/devcldkai229/glitch/services/subscription/internal/application/access"
	"github.com/devcldkai229/glitch/services/subscription/internal/application/apperrors"
	"github.com/devcldkai229/glitch/services/subscription/internal/application/settle"
	"github.com/devcldkai229/glitch/services/subscription/internal/ports"
	"github.com/google/uuid"
)

// Handler simulates payment outcomes.
type Handler struct {
	Enabled   bool
	Users     ports.UserResolver
	Community ports.CommunityAuthz
	Store     ports.SubscriptionStore
	Now       func() time.Time
}

// Input is one simulated webhook.
type Input struct {
	Issuer, Subject string
	InvoiceID       uuid.UUID
	EventKey        uuid.UUID
	Outcome         string // SUCCEEDED | FAILED
}

// Result reports the invoice and subscription after the event.
type Result struct {
	Invoice   ports.Invoice
	State     ports.SubState
	Duplicate bool
}

// Handle applies one event.
func (h *Handler) Handle(ctx context.Context, in Input) (Result, error) {
	if !h.Enabled {
		return Result{}, apperrors.ErrDisabled
	}
	if in.InvoiceID == uuid.Nil || in.EventKey == uuid.Nil || (in.Outcome != "SUCCEEDED" && in.Outcome != "FAILED") {
		return Result{}, apperrors.ErrInvalidInput
	}
	actor, err := access.Actor(ctx, h.Users, in.Issuer, in.Subject)
	if err != nil {
		return Result{}, err
	}
	inv, err := h.Store.GetInvoice(ctx, in.InvoiceID)
	if errors.Is(err, ports.ErrNotFound) {
		return Result{}, apperrors.ErrNotFound
	}
	if err != nil {
		return Result{}, err
	}
	if err := access.Subscriber(ctx, h.Community, actor, inv.SubscriberType, inv.SubscriberID, access.Manage); err != nil {
		return Result{}, err
	}
	now := time.Now().UTC()
	if h.Now != nil {
		now = h.Now().UTC()
	}
	inv, st, dup, err := h.Store.PaymentEvent(ctx, in.InvoiceID, in.EventKey, in.Outcome, now, settle.Decide(in.Outcome, now))
	switch {
	case errors.Is(err, ports.ErrNotFound):
		return Result{}, apperrors.ErrNotFound
	case errors.Is(err, ports.ErrIdempotencyMismatch):
		return Result{}, apperrors.ErrIdempotencyMismatch
	case errors.Is(err, ports.ErrVersion):
		return Result{}, apperrors.ErrVersion
	case err != nil:
		return Result{}, err
	}
	return Result{Invoice: inv, State: st, Duplicate: dup}, nil
}
