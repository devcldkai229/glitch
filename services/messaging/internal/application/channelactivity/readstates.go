package channelactivity

import (
	"context"

	"github.com/devcldkai229/glitch/services/messaging/internal/application/apperrors"
	"github.com/devcldkai229/glitch/services/messaging/internal/ports"
	"github.com/google/uuid"
)

// ReadStateReader is the #32 store (messaging.read_cursors + sequences).
type ReadStateReader interface {
	QueryReadStates(ctx context.Context, userID uuid.UUID, channelIDs []uuid.UUID) ([]ports.ReadState, error)
}

// ReadStates serves #32 POST /internal/v1/users/{uid}/read-states: one user's
// cursor per channel for Catch-up (AI-5), which needs it without the user's
// token for the daily digest. Service-to-service only: the caller already
// filtered the channels with Community ReadableChannels.
type ReadStates struct {
	Repo ReadStateReader
}

// Handle returns one row per requested channel (zeros for an empty channel or
// a user without a cursor), in request order after de-duplication.
func (h *ReadStates) Handle(ctx context.Context, userID uuid.UUID, channelIDs []uuid.UUID) ([]ports.ReadState, error) {
	if userID == uuid.Nil {
		return nil, apperrors.ErrInvalidInput
	}
	ids, err := dedupe(channelIDs, MaxChannels)
	if err != nil {
		return nil, err
	}
	out, err := h.Repo.QueryReadStates(ctx, userID, ids)
	if err != nil {
		return nil, err
	}
	if out == nil {
		out = []ports.ReadState{}
	}
	return out, nil
}
