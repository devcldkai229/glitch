// Package billing serves the read side: #1 plan catalogue, #2/#3 billing
// overview, #8 transitions, #9/#10 invoices, #11 usage. Reads are authorized
// with access.Read (self for USER, MANAGE_COMMUNITY for COMMUNITY).
package billing

import (
	"context"
	"errors"
	"time"

	"github.com/devcldkai229/glitch/services/subscription/internal/application/access"
	"github.com/devcldkai229/glitch/services/subscription/internal/application/apperrors"
	"github.com/devcldkai229/glitch/services/subscription/internal/application/entitlements"
	"github.com/devcldkai229/glitch/services/subscription/internal/ports"
	"github.com/google/uuid"
)

// Handler serves the read endpoints.
type Handler struct {
	Users     ports.UserResolver
	Community ports.CommunityAuthz
	Store     ports.SubscriptionStore
	Usage     ports.UsageStore
	Resolver  *entitlements.Resolver
	Now       func() time.Time
}

func (h *Handler) now() time.Time {
	if h.Now != nil {
		return h.Now().UTC()
	}
	return time.Now().UTC()
}

// MonthStart is the UTC calendar month containing t (metered period, §4.4).
func MonthStart(t time.Time) time.Time {
	t = t.UTC()
	return time.Date(t.Year(), t.Month(), 1, 0, 0, 0, 0, time.UTC)
}

// Plans is #1 (scope "", USER or COMMUNITY).
func (h *Handler) Plans(ctx context.Context, scope string) ([]ports.CatalogPlan, error) {
	if scope != "" && scope != "USER" && scope != "COMMUNITY" {
		return nil, apperrors.ErrInvalidInput
	}
	return h.Store.ListPlans(ctx, scope)
}

// Principal is the verified caller.
type Principal struct{ Issuer, Subject string }

func (h *Handler) authorize(ctx context.Context, p Principal, subscriberType string, subscriberID uuid.UUID) (uuid.UUID, error) {
	actor, err := access.Actor(ctx, h.Users, p.Issuer, p.Subject)
	if err != nil {
		return uuid.Nil, err
	}
	if subscriberType == "USER" && subscriberID == uuid.Nil {
		subscriberID = actor // "/me"
	}
	if err := access.Subscriber(ctx, h.Community, actor, subscriberType, subscriberID, access.Read); err != nil {
		return uuid.Nil, err
	}
	return subscriberID, nil
}

// Overview is #2/#3: one call for the Billing page.
type Overview struct {
	SubscriberType string
	SubscriberID   uuid.UUID
	Current        *ports.SubState // nil = FREE
	Plan           ports.CatalogPlan
	Entitlements   entitlements.Result
	Usage          []ports.UsagePeriod
	PeriodStart    time.Time
	PeriodEnd      time.Time
}

// Billing returns the overview. subscriberID uuid.Nil with USER means the caller.
func (h *Handler) Billing(ctx context.Context, p Principal, subscriberType string, subscriberID uuid.UUID) (Overview, error) {
	id, err := h.authorize(ctx, p, subscriberType, subscriberID)
	if err != nil {
		return Overview{}, err
	}
	cur, err := h.Store.CurrentFor(ctx, subscriberType, id)
	if err != nil {
		return Overview{}, err
	}
	out := Overview{SubscriberType: subscriberType, SubscriberID: id, Current: cur}
	if cur != nil {
		out.Plan = cur.Plan
	} else if out.Plan, err = h.Store.PlanByCode(ctx, entitlements.FreePlanCode(subscriberType)); err != nil {
		return Overview{}, err
	}
	keys := make([]string, 0, len(out.Plan.Entitlements))
	for _, e := range out.Plan.Entitlements {
		keys = append(keys, e.FeatureKey)
	}
	if len(keys) > 0 {
		if out.Entitlements, err = h.Resolver.Resolve(ctx, subscriberType, id, keys); err != nil {
			return Overview{}, err
		}
	}
	out.PeriodStart = MonthStart(h.now())
	out.PeriodEnd = out.PeriodStart.AddDate(0, 1, 0)
	if out.Usage, err = h.Usage.Periods(ctx, subscriberType, id, out.PeriodStart); err != nil {
		return Overview{}, err
	}
	return out, nil
}

// Transitions is #8.
func (h *Handler) Transitions(ctx context.Context, p Principal, subscriptionID uuid.UUID, after *ports.TransitionCursor, limit int) ([]ports.Transition, error) {
	st, err := h.Store.Get(ctx, subscriptionID)
	if errors.Is(err, ports.ErrNotFound) {
		return nil, apperrors.ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	if _, err := h.authorize(ctx, p, string(st.Sub.SubscriberType), st.Sub.SubscriberID); err != nil {
		return nil, err
	}
	return h.Store.ListTransitions(ctx, subscriptionID, after, clamp(limit))
}

// Invoices is #9.
func (h *Handler) Invoices(ctx context.Context, p Principal, subscriberType string, subscriberID uuid.UUID, after *ports.InvoiceCursor, limit int) ([]ports.Invoice, error) {
	id, err := h.authorize(ctx, p, subscriberType, subscriberID)
	if err != nil {
		return nil, err
	}
	return h.Store.ListInvoices(ctx, subscriberType, id, after, clamp(limit))
}

// Invoice is #10.
func (h *Handler) Invoice(ctx context.Context, p Principal, invoiceID uuid.UUID) (ports.Invoice, error) {
	inv, err := h.Store.GetInvoice(ctx, invoiceID)
	if errors.Is(err, ports.ErrNotFound) {
		return ports.Invoice{}, apperrors.ErrNotFound
	}
	if err != nil {
		return ports.Invoice{}, err
	}
	if _, err := h.authorize(ctx, p, inv.SubscriberType, inv.SubscriberID); err != nil {
		return ports.Invoice{}, err
	}
	return inv, nil
}

// UsageView is #11: counters of the current month with their reset instant.
type UsageView struct {
	PeriodStart time.Time
	ResetAt     time.Time
	Periods     []ports.UsagePeriod
}

// UsageFor is #11; feature "" returns every metered feature.
func (h *Handler) UsageFor(ctx context.Context, p Principal, subscriberType string, subscriberID uuid.UUID, feature string) (UsageView, error) {
	id, err := h.authorize(ctx, p, subscriberType, subscriberID)
	if err != nil {
		return UsageView{}, err
	}
	start := MonthStart(h.now())
	periods, err := h.Usage.Periods(ctx, subscriberType, id, start)
	if err != nil {
		return UsageView{}, err
	}
	if feature != "" {
		kept := periods[:0]
		for _, x := range periods {
			if x.FeatureKey == feature {
				kept = append(kept, x)
			}
		}
		periods = kept
	}
	return UsageView{PeriodStart: start, ResetAt: start.AddDate(0, 1, 0), Periods: periods}, nil
}

func clamp(limit int) int {
	if limit <= 0 || limit > 50 {
		return 20
	}
	return limit
}
