package internalauthz

import (
	"context"

	"github.com/devcldkai229/glitch/services/community/internal/application/apperrors"
	"github.com/devcldkai229/glitch/services/community/internal/domain/role"
	"github.com/devcldkai229/glitch/services/community/internal/ports"
	"github.com/google/uuid"
)

// StructureLoader loads what every member of a community shares.
type StructureLoader interface {
	LoadChannelStructure(ctx context.Context, communityID uuid.UUID) (ports.ChannelStructure, error)
}

// MemberChannelsHandler lists the live channels every active member can read
// (role.EveryMemberHas). A public AI answer may only cite these channels and
// the one it is posted in (AI-3 Q5). It reads the source, not the cache: the
// caller is about to publish.
type MemberChannelsHandler struct{ Repo StructureLoader }

// Handle returns channel ids in display order; an inactive community has none.
func (h *MemberChannelsHandler) Handle(ctx context.Context, communityID uuid.UUID, need []string) ([]uuid.UUID, int64, error) {
	if communityID == uuid.Nil {
		return nil, 0, apperrors.ErrInvalidInput
	}
	if len(need) == 0 {
		need = defaultReadableNeed
	}
	bits, ok := role.ParsePermissionNames(need)
	if !ok {
		return nil, 0, apperrors.ErrInvalidInput
	}
	st, err := h.Repo.LoadChannelStructure(ctx, communityID)
	if err != nil {
		return nil, 0, err
	}
	if !st.Found || st.CommunityState != "ACTIVE" {
		return nil, 0, nil
	}
	byChannel := map[uuid.UUID][]role.ChannelOverride{}
	for _, o := range st.Overrides {
		byChannel[o.ChannelID] = append(byChannel[o.ChannelID], role.ChannelOverride{
			PrincipalType: o.PrincipalType, PrincipalID: o.PrincipalID, Allow: o.Allow, Deny: o.Deny})
	}
	var out []uuid.UUID
	for _, c := range st.Channels {
		ch := role.ChannelEval{ID: c.ID, CommunityID: communityID, Visibility: c.Visibility, State: c.State, ChannelType: c.ChannelType}
		if role.EveryMemberHas(st.Roles, ch, byChannel[c.ID], bits) {
			out = append(out, c.ID)
		}
	}
	return out, st.PolicyVersion, nil
}

// MaxCommunityPage bounds one page of CommunityIDs.
const MaxCommunityPage = 1000

// CommunityPager pages live communities by id.
type CommunityPager interface {
	ListCommunityIDs(ctx context.Context, after uuid.UUID, limit int) ([]uuid.UUID, error)
}

// CommunitiesHandler lists live communities for service jobs that must visit
// all of them (Search full backfill). Keyset on id.
type CommunitiesHandler struct{ Repo CommunityPager }

// Handle returns up to limit ids greater than after.
func (h *CommunitiesHandler) Handle(ctx context.Context, after uuid.UUID, limit int) ([]uuid.UUID, error) {
	if limit <= 0 || limit > MaxCommunityPage {
		limit = MaxCommunityPage
	}
	return h.Repo.ListCommunityIDs(ctx, after, limit)
}
