package internalauthz

import (
	"context"
	"time"

	"github.com/devcldkai229/glitch/services/community/internal/application/apperrors"
	"github.com/devcldkai229/glitch/services/community/internal/domain/role"
	"github.com/devcldkai229/glitch/services/community/internal/ports"
	"github.com/google/uuid"
)

// defaultReadableNeed is what retrieval needs to show a message to a user.
var defaultReadableNeed = []string{"VIEW_CHANNEL", "READ_HISTORY"}

// ReadableInput asks which channels of one community a user can read.
type ReadableInput struct {
	UserID      uuid.UUID
	CommunityID uuid.UUID
	Need        []string
	// CategoryID keeps only the channels currently in that category
	// (Publishing category Glints). Nil: every channel.
	CategoryID *uuid.UUID
}

// ReadableResult lists the allowed channels (sorted by id) with the policy
// version the caller may cache against, and the community AI consent.
type ReadableResult struct {
	ChannelIDs         []uuid.UUID
	PolicyVersion      int64
	TTLMS              int
	AIEnabled          bool
	AIDisabledChannels []uuid.UUID
}

// AuthzBatchLoader is the one repository call ReadableHandler needs.
type AuthzBatchLoader interface {
	LoadAuthzBatch(ctx context.Context, userID uuid.UUID, channelIDs []uuid.UUID) (ports.AuthzBatch, error)
}

// ReadableHandler evaluates every live channel of one community for one user
// with the same evaluator as #57/#58 (Search ACL pre-filter, GL-ADR-029).
// Non-members, banned users and non-ACTIVE communities get an empty list.
type ReadableHandler struct {
	Repo      AuthzBatchLoader
	Directory ports.ChannelDirectory
	Now       func() time.Time
}

// Handle loads the channel list, then one authz batch for all of them.
func (h *ReadableHandler) Handle(ctx context.Context, in ReadableInput) (ReadableResult, error) {
	if in.UserID == uuid.Nil || in.CommunityID == uuid.Nil {
		return ReadableResult{}, apperrors.ErrInvalidInput
	}
	need := in.Need
	if len(need) == 0 {
		need = defaultReadableNeed
	}
	needBits, ok := role.ParsePermissionNames(need)
	if !ok {
		return ReadableResult{}, apperrors.ErrInvalidInput
	}
	dir, found, err := h.Directory.LoadCommunityChannels(ctx, in.CommunityID)
	if err != nil {
		return ReadableResult{}, err
	}
	out := ReadableResult{TTLMS: defaultTTLMS}
	if !found || len(dir.Channels) == 0 {
		return out, nil
	}
	out.AIEnabled = dir.AI.Enabled
	out.AIDisabledChannels = dir.AI.DisabledChannelIDs

	ids := make([]uuid.UUID, 0, len(dir.Channels))
	for _, c := range dir.Channels {
		if in.CategoryID != nil && (c.CategoryID == nil || *c.CategoryID != *in.CategoryID) {
			continue
		}
		ids = append(ids, c.ID)
	}
	if len(ids) == 0 {
		return out, nil
	}
	batch, err := h.Repo.LoadAuthzBatch(ctx, in.UserID, ids)
	if err != nil {
		return ReadableResult{}, err
	}
	if ca := batch.Communities[in.CommunityID]; ca != nil {
		out.PolicyVersion = ca.PolicyVersion
	}
	at := now(h.Now)
	for _, id := range ids {
		r := evaluate(batch, in.UserID, id, need, needBits, at)
		// A channel moved to another community between the two loads is skipped.
		if r.Allowed && r.CommunityID == in.CommunityID {
			out.ChannelIDs = append(out.ChannelIDs, id)
		}
	}
	return out, nil
}

// ListChannelsHandler lists a community's live channels (service-level, no
// user; Search backfill). Unknown or deleted communities → ErrNotFound.
type ListChannelsHandler struct {
	Directory ports.ChannelDirectory
}

// Handle returns channel refs sorted by id.
func (h *ListChannelsHandler) Handle(ctx context.Context, communityID uuid.UUID) (ports.CommunityChannels, error) {
	if communityID == uuid.Nil {
		return ports.CommunityChannels{}, apperrors.ErrInvalidInput
	}
	dir, found, err := h.Directory.LoadCommunityChannels(ctx, communityID)
	if err != nil {
		return ports.CommunityChannels{}, err
	}
	if !found {
		return ports.CommunityChannels{}, apperrors.ErrNotFound
	}
	return dir, nil
}
