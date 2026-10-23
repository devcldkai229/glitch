package handleavailability

import (
	"context"
	"errors"

	"github.com/devcldkai229/glitch/services/identity/internal/domain/userprofile"
	"github.com/devcldkai229/glitch/services/identity/internal/ports"
)

var ErrInvalidInput = errors.New("handleavailability: invalid handle")

// Handler checks whether a handle is available on the partial unique index.
type Handler struct {
	Repo ports.ProfileRepository
}

// Handle returns true when the normalized handle is free.
func (h *Handler) Handle(ctx context.Context, raw string) (available bool, err error) {
	_, norm, ok := userprofile.NormalizeHandle(raw)
	if !ok {
		return false, ErrInvalidInput
	}
	exists, err := h.Repo.HandleExists(ctx, norm)
	if err != nil {
		return false, err
	}
	return !exists, nil
}
