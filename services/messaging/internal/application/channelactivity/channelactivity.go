// Package channelactivity serves #26 POST /internal/v1/channels/last-seq: the
// newest committed seq per channel for the BFF Home activity view (D-M4).
// Service-to-service only; the caller already filtered channels by permission.
package channelactivity

import (
	"context"

	"github.com/devcldkai229/glitch/services/messaging/internal/application/apperrors"
	"github.com/devcldkai229/glitch/services/messaging/internal/ports"
	"github.com/google/uuid"
)

// MaxChannels bounds one request (same cap as #22 read-state query).
const MaxChannels = 500

// Reader is the #26 store.
type Reader interface {
	LastSeqs(ctx context.Context, channelIDs []uuid.UUID) ([]ports.ChannelActivity, error)
}

// Handler answers #26.
type Handler struct {
	Repo Reader
}

// Handle returns one row per requested channel that has messages.
func (h *Handler) Handle(ctx context.Context, channelIDs []uuid.UUID) ([]ports.ChannelActivity, error) {
	ids, err := dedupe(channelIDs, MaxChannels)
	if err != nil {
		return nil, err
	}
	out, err := h.Repo.LastSeqs(ctx, ids)
	if err != nil {
		return nil, err
	}
	if out == nil {
		out = []ports.ChannelActivity{}
	}
	return out, nil
}

func dedupe(ids []uuid.UUID, max int) ([]uuid.UUID, error) {
	if len(ids) == 0 || len(ids) > max {
		return nil, apperrors.ErrInvalidInput
	}
	seen := make(map[uuid.UUID]struct{}, len(ids))
	out := make([]uuid.UUID, 0, len(ids))
	for _, id := range ids {
		if id == uuid.Nil {
			return nil, apperrors.ErrInvalidInput
		}
		if _, dup := seen[id]; dup {
			continue
		}
		seen[id] = struct{}{}
		out = append(out, id)
	}
	return out, nil
}
