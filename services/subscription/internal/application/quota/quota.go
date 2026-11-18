// Package quota serves internal #14 reserve, #15 commit, #16 release
// (FR-103, F-037, plan §4.4). The limit comes from the subscriber's current
// entitlement; counters are per UTC calendar month. A retry with the same
// operation key never reserves twice.
package quota

import (
	"context"
	"errors"
	"time"

	"github.com/devcldkai229/glitch/services/subscription/internal/application/apperrors"
	"github.com/devcldkai229/glitch/services/subscription/internal/application/billing"
	"github.com/devcldkai229/glitch/services/subscription/internal/application/entitlements"
	"github.com/devcldkai229/glitch/services/subscription/internal/ports"
	"github.com/google/uuid"
)

const (
	// DefaultLease and MaxLease bound how long units stay reserved.
	DefaultLease = 5 * time.Minute
	MaxLease     = time.Hour
	// MaxUnits bounds one reservation.
	MaxUnits = 1 << 40
)

// Handler serves the quota endpoints.
type Handler struct {
	Usage    ports.UsageStore
	Resolver *entitlements.Resolver
	Now      func() time.Time
}

func (h *Handler) now() time.Time {
	if h.Now != nil {
		return h.Now().UTC()
	}
	return time.Now().UTC()
}

// ReserveInput is #14.
type ReserveInput struct {
	OperationKey   uuid.UUID
	SubscriberType string
	SubscriberID   uuid.UUID
	FeatureKey     string
	Units          int64
	Lease          time.Duration
}

func mapErr(err error) error {
	switch {
	case errors.Is(err, ports.ErrQuotaExceeded):
		return apperrors.ErrQuotaExceeded
	case errors.Is(err, ports.ErrNotFound):
		return apperrors.ErrNotFound
	case errors.Is(err, ports.ErrReservationState):
		return apperrors.ErrConflict
	}
	return err
}

// Reserve holds units against this month's limit.
func (h *Handler) Reserve(ctx context.Context, in ReserveInput) (ports.Reservation, error) {
	if in.OperationKey == uuid.Nil || in.Units <= 0 || in.Units > MaxUnits || in.FeatureKey == "" {
		return ports.Reservation{}, apperrors.ErrInvalidInput
	}
	lease := in.Lease
	if lease == 0 {
		lease = DefaultLease
	}
	if lease < time.Second || lease > MaxLease {
		return ports.Reservation{}, apperrors.ErrInvalidInput
	}
	ent, err := h.Resolver.Resolve(ctx, in.SubscriberType, in.SubscriberID, []string{in.FeatureKey})
	if err != nil {
		return ports.Reservation{}, err
	}
	f := ent.Features[in.FeatureKey]
	if !f.Allowed {
		return ports.Reservation{}, apperrors.ErrQuotaExceeded // feature not in the plan
	}
	now := h.now()
	start := billing.MonthStart(now)
	r, err := h.Usage.Reserve(ctx, ports.ReserveInput{
		ReservationID: uuid.Must(uuid.NewV7()), PeriodID: uuid.Must(uuid.NewV7()), OperationKey: in.OperationKey,
		SubscriberType: in.SubscriberType, SubscriberID: in.SubscriberID, FeatureKey: in.FeatureKey,
		Units: in.Units, HardLimit: f.Limit, PeriodStart: start, PeriodEnd: start.AddDate(0, 1, 0),
		Lease: lease, Now: now,
	})
	if err != nil {
		return ports.Reservation{}, mapErr(err)
	}
	if r.Replayed && (r.SubscriberType != in.SubscriberType || r.SubscriberID != in.SubscriberID ||
		r.FeatureKey != in.FeatureKey || r.Units != in.Units) {
		return ports.Reservation{}, apperrors.ErrIdempotencyMismatch
	}
	return r, nil
}

// Commit is #15; unitsActual ≤ reserved units (the rest returns to the period).
func (h *Handler) Commit(ctx context.Context, operationKey uuid.UUID, unitsActual int64) (ports.Reservation, error) {
	if operationKey == uuid.Nil || unitsActual < 0 {
		return ports.Reservation{}, apperrors.ErrInvalidInput
	}
	r, err := h.Usage.Commit(ctx, operationKey, unitsActual, uuid.Must(uuid.NewV7()), h.now())
	if errors.Is(err, ports.ErrQuotaExceeded) {
		return ports.Reservation{}, apperrors.ErrInvalidInput // more than was reserved
	}
	return r, mapErr(err)
}

// Release is #16.
func (h *Handler) Release(ctx context.Context, operationKey uuid.UUID) (ports.Reservation, error) {
	if operationKey == uuid.Nil {
		return ports.Reservation{}, apperrors.ErrInvalidInput
	}
	r, err := h.Usage.Release(ctx, operationKey, h.now())
	return r, mapErr(err)
}
