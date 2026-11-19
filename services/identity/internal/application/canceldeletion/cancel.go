// Package canceldeletion withdraws the caller's account deletion request
// while it is still in its grace period (REQUESTED/SCHEDULED).
package canceldeletion

import (
	"context"
	"errors"
	"time"

	"github.com/devcldkai229/glitch/services/identity/internal/adapters/outbound/postgres"
	"github.com/devcldkai229/glitch/services/identity/internal/domain/accountdeletion"
	"github.com/devcldkai229/glitch/services/identity/internal/ports"
)

var (
	ErrInvalidInput   = errors.New("canceldeletion: invalid input")
	ErrNotFound       = errors.New("canceldeletion: no open deletion request")
	ErrNotCancellable = errors.New("canceldeletion: erasure already started")
)

// Input identifies the principal; never a client-supplied user id.
type Input struct {
	Issuer  string
	Subject string
}

// Handler cancels the open request and restores the account.
type Handler struct {
	Profiles  ports.ProfileRepository
	Deletions ports.DeletionRequestRepository
	Now       func() time.Time
}

// Handle returns the cancelled request.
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
	now := time.Now().UTC()
	if h.Now != nil {
		now = h.Now().UTC()
	}
	out, err := h.Deletions.Cancel(ctx, profile.ID, now)
	switch {
	case errors.Is(err, postgres.ErrNotFound):
		return accountdeletion.Request{}, ErrNotFound
	case errors.Is(err, postgres.ErrDeletionNotCancellable):
		return accountdeletion.Request{}, ErrNotCancellable
	}
	return out, err
}
