package requestdeletion

import (
	"context"
	"errors"
	"time"

	"github.com/devcldkai229/glitch/services/identity/internal/adapters/outbound/postgres"
	"github.com/devcldkai229/glitch/services/identity/internal/domain/accountdeletion"
	"github.com/devcldkai229/glitch/services/identity/internal/domain/userprofile"
	"github.com/devcldkai229/glitch/services/identity/internal/ports"
	"github.com/google/uuid"
)

var (
	ErrNotFound     = errors.New("requestdeletion: not found")
	ErrForbidden    = errors.New("requestdeletion: forbidden")
	ErrInvalidInput = errors.New("requestdeletion: invalid input")
	ErrConflict     = errors.New("requestdeletion: open request exists")
	ErrIneligible   = errors.New("requestdeletion: account not eligible")
	// ErrUnavailable: Community could not confirm ownership (fail closed).
	ErrUnavailable = errors.New("requestdeletion: ownership check unavailable")
)

// OwnsCommunitiesError lists communities the user must transfer or archive
// before the account can be deleted.
type OwnsCommunitiesError struct {
	Communities []ports.OwnedCommunity
}

func (e *OwnsCommunitiesError) Error() string { return "requestdeletion: user still owns communities" }

// Input schedules account deletion for the authenticated principal.
type Input struct {
	Issuer         string
	Subject        string
	IdempotencyKey uuid.UUID
}

// Result is the accepted (or replayed) deletion request.
type Result struct {
	Request accountdeletion.Request
	Created bool
}

// Handler accepts an idempotent deletion schedule request.
type Handler struct {
	Profiles  ports.ProfileRepository
	Deletions ports.DeletionRequestRepository
	// Ownership is Community #61; nil skips the guard (tests, no Community).
	Ownership ports.CommunityOwnership
	GraceDays int
	Now       func() time.Time
}

func (h *Handler) now() time.Time {
	if h.Now != nil {
		return h.Now().UTC()
	}
	return time.Now().UTC()
}

func (h *Handler) graceDays() int {
	if h.GraceDays > 0 {
		return h.GraceDays
	}
	return 30
}

// Handle creates or returns a SCHEDULED deletion request; never runs destructive purge.
func (h *Handler) Handle(ctx context.Context, in Input) (Result, error) {
	if in.Issuer == "" || in.Subject == "" || in.IdempotencyKey == uuid.Nil {
		return Result{}, ErrInvalidInput
	}

	profile, err := h.Profiles.FindByOIDC(ctx, in.Issuer, in.Subject)
	if err != nil {
		if errors.Is(err, postgres.ErrNotFound) {
			return Result{}, ErrNotFound
		}
		return Result{}, err
	}

	// Idempotent replay even if status already DELETION_PENDING.
	if existing, err := h.Deletions.FindByUserAndKey(ctx, profile.ID, in.IdempotencyKey); err == nil {
		return Result{Request: existing, Created: false}, nil
	} else if !errors.Is(err, postgres.ErrNotFound) {
		return Result{}, err
	}

	if profile.Status != userprofile.UserStatusActive {
		if profile.Status == userprofile.UserStatusDeletionPending {
			if _, err := h.Deletions.FindOpenByUser(ctx, profile.ID); err == nil {
				return Result{}, ErrConflict
			} else if !errors.Is(err, postgres.ErrNotFound) {
				return Result{}, err
			}
		}
		return Result{}, ErrIneligible
	}

	if h.Ownership != nil {
		owned, err := h.Ownership.OwnedCommunities(ctx, profile.ID)
		if err != nil {
			return Result{}, ErrUnavailable
		}
		if len(owned) > 0 {
			return Result{}, &OwnsCommunitiesError{Communities: owned}
		}
	}

	now := h.now()
	scheduled := now.Add(time.Duration(h.graceDays()) * 24 * time.Hour)
	id, err := uuid.NewV7()
	if err != nil {
		return Result{}, err
	}
	req := accountdeletion.Request{
		ID:             id,
		UserID:         profile.ID,
		RequestedAt:    now,
		ScheduledFor:   &scheduled,
		State:          accountdeletion.StateScheduled,
		LegalHold:      false,
		IdempotencyKey: in.IdempotencyKey,
		CreatedAt:      now,
		UpdatedAt:      now,
		Version:        1,
	}
	event := &ports.DeletionRequestedPayload{
		UserID:       profile.ID,
		RequestID:    id,
		ScheduledFor: scheduled,
		OccurredAt:   now,
	}

	out, created, err := h.Deletions.CreateOrGet(ctx, req, event)
	if err != nil {
		if errors.Is(err, postgres.ErrDeletionConflict) {
			return Result{}, ErrConflict
		}
		if errors.Is(err, postgres.ErrDeletionIneligible) {
			return Result{}, ErrIneligible
		}
		return Result{}, err
	}
	return Result{Request: out, Created: created}, nil
}
