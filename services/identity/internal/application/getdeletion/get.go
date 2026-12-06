// Package getdeletion returns the caller's open deletion request (banner
// "account will be deleted on …" with a cancel action).
package getdeletion

import (
	"context"
	"errors"

	"github.com/devcldkai229/glitch/services/identity/internal/adapters/outbound/postgres"
	"github.com/devcldkai229/glitch/services/identity/internal/domain/accountdeletion"
	"github.com/devcldkai229/glitch/services/identity/internal/ports"
)

var (
	ErrInvalidInput = errors.New("getdeletion: invalid input")
	ErrNotFound     = errors.New("getdeletion: no open deletion request")
)

// Input identifies the principal.
type Input struct {
	Issuer  string
	Subject string
}

// Handler reads the open request.
type Handler struct {
	Profiles  ports.ProfileRepository
	Deletions ports.DeletionRequestRepository
}

// Handle returns the open request or ErrNotFound.
func (h *Handler) Handle(ctx context.Context, in Input) (accountdeletion.Request, error) {
	if in.Issuer == "" || in.Subject == "" {
		return accountdeletion.Request{}, ErrInvalidInput
	}
	profile, err := h.Profiles.FindByOIDC(ctx, in.Issuer, in.Subject)
	if err != nil {
		if errors.Is(err, postgres.ErrNotFound) {
			return accountdeletion.Request{}, ErrNotFound
		}
		return accountdeletion.Request{}, err
	}
	out, err := h.Deletions.FindOpenByUser(ctx, profile.ID)
	if errors.Is(err, postgres.ErrNotFound) {
		return accountdeletion.Request{}, ErrNotFound
	}
	return out, err
}
