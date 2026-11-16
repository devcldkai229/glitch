package internalauthz

import (
	"context"
	"time"

	"github.com/devcldkai229/glitch/services/community/internal/application/apperrors"
	"github.com/devcldkai229/glitch/services/community/internal/domain/role"
	"github.com/devcldkai229/glitch/services/community/internal/ports"
	"github.com/google/uuid"
)

// defaultBatchNeed is what a subscribe/list caller needs when it does not say.
var defaultBatchNeed = []string{"VIEW_CHANNEL"}

// BatchInput for POST /internal/v1/authz/check-batch (#58).
type BatchInput struct {
	UserID     uuid.UUID
	ChannelIDs []uuid.UUID
	Need       []string
}

// BatchResult keeps the input order of ChannelIDs.
type BatchResult struct {
	Items []Result
	TTLMS int
}

// BatchHandler evaluates up to apperrors.MaxAuthzBatchChannels channels with one DB round trip.
type BatchHandler struct {
	Repo ports.CommunityRepository
	Now  func() time.Time
}

// Handle validates the batch, loads it once, and evaluates every channel with a single clock.
func (h *BatchHandler) Handle(ctx context.Context, in BatchInput) (BatchResult, error) {
	if in.UserID == uuid.Nil || len(in.ChannelIDs) == 0 || len(in.ChannelIDs) > apperrors.MaxAuthzBatchChannels {
		return BatchResult{}, apperrors.ErrInvalidInput
	}
	seen := make(map[uuid.UUID]struct{}, len(in.ChannelIDs))
	for _, id := range in.ChannelIDs {
		if id == uuid.Nil {
			return BatchResult{}, apperrors.ErrInvalidInput
		}
		if _, dup := seen[id]; dup {
			return BatchResult{}, apperrors.ErrInvalidInput
		}
		seen[id] = struct{}{}
	}
	need := in.Need
	if len(need) == 0 {
		need = defaultBatchNeed
	}
	needBits, ok := role.ParsePermissionNames(need)
	if !ok {
		return BatchResult{}, apperrors.ErrInvalidInput
	}

	batch, err := h.Repo.LoadAuthzBatch(ctx, in.UserID, in.ChannelIDs)
	if err != nil {
		return BatchResult{}, err
	}
	at := now(h.Now)
	items := make([]Result, len(in.ChannelIDs))
	for i, id := range in.ChannelIDs {
		items[i] = evaluate(batch, in.UserID, id, need, needBits, at)
	}
	return BatchResult{Items: items, TTLMS: defaultTTLMS}, nil
}
