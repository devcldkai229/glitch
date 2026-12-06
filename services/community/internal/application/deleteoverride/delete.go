package deleteoverride

import (
	"context"
	"errors"
	"time"

	"github.com/devcldkai229/glitch/services/community/internal/adapters/outbound/postgres"
	"github.com/devcldkai229/glitch/services/community/internal/application/apperrors"
	"github.com/devcldkai229/glitch/services/community/internal/application/createcategory"
	"github.com/devcldkai229/glitch/services/community/internal/domain/channel"
	"github.com/devcldkai229/glitch/services/community/internal/domain/role"
	"github.com/devcldkai229/glitch/services/community/internal/ports"
	"github.com/google/uuid"
)

// Input for DELETE .../permission-overrides/{type}/{principalId} (#45).
type Input struct {
	Issuer        string
	Subject       string
	ChannelID     uuid.UUID
	PrincipalType string
	PrincipalID   uuid.UUID
}

// Handler deletes a channel permission override.
type Handler struct {
	Users ports.UserResolver
	Repo  ports.CommunityRepository
}

// Handle requires MANAGE_ROLES.
func (h *Handler) Handle(ctx context.Context, in Input) error {
	if in.ChannelID == uuid.Nil || in.PrincipalID == uuid.Nil {
		return apperrors.ErrInvalidInput
	}
	pt := channel.PrincipalType(in.PrincipalType)
	if !pt.Valid() {
		return apperrors.ErrInvalidInput
	}
	detail, err := h.Repo.GetChannelDetail(ctx, in.ChannelID)
	if err != nil {
		if errors.Is(err, postgres.ErrNotFound) {
			return apperrors.ErrNotFound
		}
		return err
	}
	if err := createcategory.RequireChannelAccess(ctx, h.Users, h.Repo, in.Issuer, in.Subject, detail.CommunityID, in.ChannelID, role.BitManageRoles); err != nil {
		return err
	}
	actor, err := createcategory.RequireManageRoles(ctx, h.Users, h.Repo, in.Issuer, in.Subject, detail.CommunityID)
	if err != nil {
		return err
	}
	if pt == channel.PrincipalTypeRole {
		row, err := h.Repo.GetRole(ctx, detail.CommunityID, in.PrincipalID)
		if err != nil {
			return createcategory.MapRepoErr(err)
		}
		if !actor.IsOwner && row.Priority >= actor.ActorTop {
			return apperrors.ErrHierarchyViolation
		}
	}
	if pt == channel.PrincipalTypeMember {
		if err := createcategory.RequireMemberOverrideHierarchy(ctx, h.Repo, actor, detail.CommunityID, in.PrincipalID); err != nil {
			return err
		}
	}
	err = h.Repo.DeleteChannelOverride(ctx, ports.DeleteChannelOverrideInput{
		ChannelID: in.ChannelID, PrincipalType: string(pt), PrincipalID: in.PrincipalID,
		ActorUserID: actor.UserID, AuditID: uuid.Must(uuid.NewV7()), OutboxID: uuid.Must(uuid.NewV7()),
		Now: time.Now().UTC(),
	})
	return createcategory.MapRepoErr(err)
}
