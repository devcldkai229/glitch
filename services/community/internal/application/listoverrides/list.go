package listoverrides

import (
	"context"
	"errors"

	"github.com/devcldkai229/glitch/services/community/internal/adapters/outbound/postgres"
	"github.com/devcldkai229/glitch/services/community/internal/application/apperrors"
	"github.com/devcldkai229/glitch/services/community/internal/application/createcategory"
	"github.com/devcldkai229/glitch/services/community/internal/domain/role"
	"github.com/devcldkai229/glitch/services/community/internal/ports"
	"github.com/google/uuid"
)

// Input for GET /v1/channels/{channelId}/permission-overrides (#43).
type Input struct {
	Issuer    string
	Subject   string
	ChannelID uuid.UUID
}

// Handler lists channel permission overrides.
type Handler struct {
	Users ports.UserResolver
	Repo  ports.CommunityRepository
}

// Handle requires MANAGE_ROLES.
func (h *Handler) Handle(ctx context.Context, in Input) ([]ports.ChannelOverrideRowDetail, error) {
	if in.ChannelID == uuid.Nil {
		return nil, apperrors.ErrInvalidInput
	}
	detail, err := h.Repo.GetChannelDetail(ctx, in.ChannelID)
	if err != nil {
		if errors.Is(err, postgres.ErrNotFound) {
			return nil, apperrors.ErrNotFound
		}
		return nil, err
	}
	if err := createcategory.RequireChannelAccess(ctx, h.Users, h.Repo, in.Issuer, in.Subject, detail.CommunityID, in.ChannelID, role.BitManageRoles); err != nil {
		return nil, err
	}
	if _, err := createcategory.RequireManageRoles(ctx, h.Users, h.Repo, in.Issuer, in.Subject, detail.CommunityID); err != nil {
		return nil, err
	}
	items, err := h.Repo.ListChannelOverrides(ctx, in.ChannelID)
	if err != nil {
		return nil, createcategory.MapRepoErr(err)
	}
	if len(items) > apperrors.MaxOverridesPerChannel {
		items = items[:apperrors.MaxOverridesPerChannel]
	}
	return items, nil
}
