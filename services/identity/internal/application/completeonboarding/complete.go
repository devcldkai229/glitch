package completeonboarding

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/devcldkai229/glitch/services/identity/internal/adapters/outbound/postgres"
	"github.com/devcldkai229/glitch/services/identity/internal/domain/userprofile"
	"github.com/devcldkai229/glitch/services/identity/internal/ports"
)

var (
	ErrNotFound   = errors.New("completeonboarding: profile not found")
	ErrForbidden  = errors.New("completeonboarding: forbidden")
	ErrIncomplete = errors.New("completeonboarding: profile incomplete")
	ErrConflict   = errors.New("completeonboarding: version conflict")
)

// Input marks onboarding complete for the principal.
type Input struct {
	Issuer  string
	Subject string
}

// Handler sets onboarding_completed_at idempotently.
type Handler struct {
	Repo ports.ProfileRepository
	Now  func() time.Time
}

func (h *Handler) now() time.Time {
	if h.Now != nil {
		return h.Now().UTC()
	}
	return time.Now().UTC()
}

// Handle sets completion timestamp if not already set.
func (h *Handler) Handle(ctx context.Context, in Input) (userprofile.Profile, error) {
	p, err := h.Repo.FindByOIDC(ctx, in.Issuer, in.Subject)
	if err != nil {
		if errors.Is(err, postgres.ErrNotFound) {
			return userprofile.Profile{}, ErrNotFound
		}
		return userprofile.Profile{}, err
	}
	if p.Status != userprofile.UserStatusActive {
		return userprofile.Profile{}, ErrForbidden
	}
	if p.OnboardingCompletedAt != nil {
		return p, nil
	}
	if strings.TrimSpace(p.DisplayName) == "" {
		return userprofile.Profile{}, ErrIncomplete
	}
	if _, _, ok := userprofile.NormalizeHandle(p.Handle); !ok {
		return userprofile.Profile{}, ErrIncomplete
	}
	if !userprofile.HasValidAvatar(p) {
		return userprofile.Profile{}, ErrIncomplete
	}
	expected := p.Version
	now := h.now()
	p.OnboardingCompletedAt = &now
	p.UpdatedAt = now
	p.Version = expected + 1
	ok, err := h.Repo.UpdateIfVersion(ctx, p, expected)
	if err != nil {
		return userprofile.Profile{}, fmt.Errorf("completeonboarding: %w", err)
	}
	if !ok {
		return userprofile.Profile{}, ErrConflict
	}
	return p, nil
}
