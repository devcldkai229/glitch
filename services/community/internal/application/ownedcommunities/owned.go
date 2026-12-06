// Package ownedcommunities serves #61: the ACTIVE communities a user owns
// (Identity refuses a deletion request while this list is not empty).
package ownedcommunities

import (
	"context"

	"github.com/devcldkai229/glitch/services/community/internal/application/apperrors"
	"github.com/devcldkai229/glitch/services/community/internal/ports"
	"github.com/google/uuid"
)

// Handler lists owned communities.
type Handler struct {
	Repo ports.ErasureRepository
}

// Handle returns at most 100 communities, oldest first.
func (h *Handler) Handle(ctx context.Context, userID uuid.UUID) ([]ports.OwnedCommunity, error) {
	if userID == uuid.Nil {
		return nil, apperrors.ErrInvalidInput
	}
	return h.Repo.OwnedActive(ctx, userID)
}
