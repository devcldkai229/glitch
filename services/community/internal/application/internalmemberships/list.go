package internalmemberships

import (
	"context"

	"github.com/devcldkai229/glitch/services/community/internal/application/apperrors"
	"github.com/devcldkai229/glitch/services/community/internal/ports"
	"github.com/google/uuid"
)

// Input for GET /internal/v1/users/{id}/memberships (#60).
type Input struct {
	UserID uuid.UUID
}

// Handler lists the communities where a user is an ACTIVE member (Realtime, Notification).
type Handler struct {
	Repo ports.CommunityRepository
}

// Handle returns ACTIVE community ids, newest join first; an unknown user is an empty list.
func (h *Handler) Handle(ctx context.Context, in Input) ([]uuid.UUID, error) {
	if in.UserID == uuid.Nil {
		return nil, apperrors.ErrInvalidInput
	}
	return h.Repo.ListActiveCommunityIDs(ctx, in.UserID)
}
