package getpreferences

import (
	"context"
	"errors"

	"github.com/devcldkai229/glitch/services/identity/internal/adapters/outbound/postgres"
	"github.com/devcldkai229/glitch/services/identity/internal/domain/userprofile"
	"github.com/devcldkai229/glitch/services/identity/internal/ports"
)

var (
	ErrNotFound  = errors.New("getpreferences: not found")
	ErrForbidden = errors.New("getpreferences: forbidden")
)

// Input identifies the authenticated Cognito principal.
type Input struct {
	Issuer  string
	Subject string
}

// Handler returns preferences, ensuring a defaults row exists once if missing.
type Handler struct {
	Profiles    ports.ProfileRepository
	Preferences ports.PreferencesRepository
}

// Handle resolves the profile and returns preferences (lazy CreateDefaults on miss only).
func (h *Handler) Handle(ctx context.Context, in Input) (userprofile.Preferences, error) {
	if in.Issuer == "" || in.Subject == "" {
		return userprofile.Preferences{}, ErrNotFound
	}
	p, err := h.Profiles.FindByOIDCProjected(ctx, in.Issuer, in.Subject)
	if err != nil {
		if errors.Is(err, postgres.ErrNotFound) {
			return userprofile.Preferences{}, ErrNotFound
		}
		return userprofile.Preferences{}, err
	}
	if p.Status != userprofile.UserStatusActive {
		return userprofile.Preferences{}, ErrForbidden
	}

	prefs, err := h.Preferences.FindByUserID(ctx, p.ID)
	if err == nil {
		return prefs, nil
	}
	if !errors.Is(err, postgres.ErrNotFound) {
		return userprofile.Preferences{}, err
	}
	if err := h.Preferences.CreateDefaults(ctx, p.ID); err != nil {
		return userprofile.Preferences{}, err
	}
	prefs, err = h.Preferences.FindByUserID(ctx, p.ID)
	if err != nil {
		return userprofile.Preferences{}, err
	}
	return prefs, nil
}
