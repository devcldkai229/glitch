package getonboarding

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/devcldkai229/glitch/services/identity/internal/adapters/outbound/postgres"
	"github.com/devcldkai229/glitch/services/identity/internal/domain/userprofile"
	"github.com/devcldkai229/glitch/services/identity/internal/ports"
)

var (
	ErrNotFound  = errors.New("getonboarding: not found")
	ErrForbidden = errors.New("getonboarding: forbidden")
)

// Input identifies the authenticated principal.
type Input struct {
	Issuer  string
	Subject string
}

// Steps summarizes derived onboarding progress (no separate progress table).
type Steps struct {
	Profile   bool `json:"profile"`
	Avatar    bool `json:"avatar"`
	Interests bool `json:"interests"`
}

// Result is the GET /me/onboarding response body.
type Result struct {
	CompletedAt   *time.Time `json:"completed_at,omitempty"`
	Steps         Steps      `json:"steps"`
	InterestCount int        `json:"interest_count"`
	CanComplete   bool       `json:"can_complete"`
}

// Handler derives onboarding progress from profile + explicit interests.
type Handler struct {
	Profiles  ports.ProfileRepository
	Interests ports.InterestRepository
}

// Handle returns persisted-derived onboarding state.
func (h *Handler) Handle(ctx context.Context, in Input) (Result, error) {
	if in.Issuer == "" || in.Subject == "" {
		return Result{}, ErrNotFound
	}
	p, err := h.Profiles.FindByOIDCProjected(ctx, in.Issuer, in.Subject)
	if err != nil {
		if errors.Is(err, postgres.ErrNotFound) {
			return Result{}, ErrNotFound
		}
		return Result{}, err
	}
	if p.Status != userprofile.UserStatusActive {
		return Result{}, ErrForbidden
	}

	rows, err := h.Interests.ListExplicitByUser(ctx, p.ID)
	if err != nil {
		return Result{}, err
	}

	_, _, handleOK := userprofile.NormalizeHandle(p.Handle)
	profileOK := handleOK && strings.TrimSpace(p.DisplayName) != ""
	avatarOK := userprofile.HasValidAvatar(p)
	interestCount := len(rows)

	return Result{
		CompletedAt: p.OnboardingCompletedAt,
		Steps: Steps{
			Profile:   profileOK,
			Avatar:    avatarOK,
			Interests: interestCount > 0,
		},
		InterestCount: interestCount,
		CanComplete:   profileOK && avatarOK,
	}, nil
}
