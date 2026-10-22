package getme

import (
	"context"
	"errors"

	"github.com/devcldkai229/glitch/services/identity/internal/application/syncprofile"
	"github.com/devcldkai229/glitch/services/identity/internal/domain/userprofile"
)

// Input is the verified principal for GetMe.
type Input struct {
	Issuer   string
	Subject  string
	Username string
}

// Handler returns the caller's profile, provisioning on first login.
type Handler struct {
	Sync *syncprofile.Handler
}

// Handle loads (or lazily syncs) the profile for the principal.
func (h *Handler) Handle(ctx context.Context, in Input) (userprofile.Profile, error) {
	if h.Sync == nil {
		return userprofile.Profile{}, errors.New("getme: sync handler required")
	}
	// Lazy sync: upsert then return (creates on first login, refreshes last_seen).
	return h.Sync.Handle(ctx, syncprofile.Input{
		Issuer:   in.Issuer,
		Subject:  in.Subject,
		Username: in.Username,
	})
}
