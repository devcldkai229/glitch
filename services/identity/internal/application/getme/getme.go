package getme

import (
	"context"
	"errors"
	"fmt"

	"github.com/devcldkai229/glitch/services/identity/internal/adapters/outbound/postgres"
	"github.com/devcldkai229/glitch/services/identity/internal/application/syncprofile"
	"github.com/devcldkai229/glitch/services/identity/internal/domain/userprofile"
	"github.com/devcldkai229/glitch/services/identity/internal/ports"
)

// Input identifies the authenticated Cognito principal.
type Input struct {
	Issuer  string
	Subject string
}

// Handler returns the caller's profile. Existing rows are read-only (no last_seen write);
// missing rows are lazily provisioned once via Sync.
type Handler struct {
	Repo ports.ProfileRepository
	Sync *syncprofile.Handler
}

// Handle loads the projected profile or provisions on first miss.
func (h *Handler) Handle(ctx context.Context, in Input) (userprofile.Profile, error) {
	if in.Issuer == "" || in.Subject == "" {
		return userprofile.Profile{}, fmt.Errorf("getme: issuer and subject required")
	}
	p, err := h.Repo.FindByOIDCProjected(ctx, in.Issuer, in.Subject)
	if err == nil {
		if blocked(p.Status) {
			return userprofile.Profile{}, syncprofile.ErrForbidden
		}
		return p, nil
	}
	if !errors.Is(err, postgres.ErrNotFound) {
		return userprofile.Profile{}, err
	}
	if h.Sync == nil {
		return userprofile.Profile{}, postgres.ErrNotFound
	}
	return h.Sync.Handle(ctx, syncprofile.Input{
		Issuer:  in.Issuer,
		Subject: in.Subject,
	})
}

func blocked(s userprofile.UserStatus) bool {
	switch s {
	case userprofile.UserStatusSuspended, userprofile.UserStatusDeactivated,
		userprofile.UserStatusDeletionPending, userprofile.UserStatusDeleted:
		return true
	default:
		return false
	}
}
