package putoverride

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

// Input for PUT .../permission-overrides/{type}/{principalId} (#44).
type Input struct {
	Issuer        string
	Subject       string
	ChannelID     uuid.UUID
	PrincipalType string
	PrincipalID   uuid.UUID
	AllowBits     role.PermissionSet
	DenyBits      role.PermissionSet
}

// Handler upserts a channel permission override.
type Handler struct {
	Users ports.UserResolver
	Repo  ports.CommunityRepository
}

// Handle requires MANAGE_ROLES + hierarchy + F-014.
func (h *Handler) Handle(ctx context.Context, in Input) (ports.ChannelOverrideRowDetail, error) {
	if in.ChannelID == uuid.Nil || in.PrincipalID == uuid.Nil {
		return ports.ChannelOverrideRowDetail{}, apperrors.ErrInvalidInput
	}
	pt := channel.PrincipalType(in.PrincipalType)
	if !pt.Valid() {
		return ports.ChannelOverrideRowDetail{}, apperrors.ErrInvalidInput
	}
	if !in.AllowBits.Disjoint(in.DenyBits) {
		return ports.ChannelOverrideRowDetail{}, apperrors.ErrInvalidInput
	}
	detail, err := h.Repo.GetChannelDetail(ctx, in.ChannelID)
	if err != nil {
		if errors.Is(err, postgres.ErrNotFound) {
			return ports.ChannelOverrideRowDetail{}, apperrors.ErrNotFound
		}
		return ports.ChannelOverrideRowDetail{}, err
	}
	if err := createcategory.RequireChannelAccess(ctx, h.Users, h.Repo, in.Issuer, in.Subject, detail.CommunityID, in.ChannelID, role.BitManageRoles); err != nil {
		return ports.ChannelOverrideRowDetail{}, err
	}
	actor, err := createcategory.RequireManageRoles(ctx, h.Users, h.Repo, in.Issuer, in.Subject, detail.CommunityID)
	if err != nil {
		return ports.ChannelOverrideRowDetail{}, err
	}
	if !role.CanAssignRoleBits(actor.IsOwner, actor.Perms, in.AllowBits, in.DenyBits) {
		return ports.ChannelOverrideRowDetail{}, apperrors.ErrHierarchyViolation
	}
	if pt == channel.PrincipalTypeRole {
		row, err := h.Repo.GetRole(ctx, detail.CommunityID, in.PrincipalID)
		if err != nil {
			return ports.ChannelOverrideRowDetail{}, createcategory.MapRepoErr(err)
		}
		if !actor.IsOwner && row.Priority >= actor.ActorTop {
			return ports.ChannelOverrideRowDetail{}, apperrors.ErrHierarchyViolation
		}
	}
	if pt == channel.PrincipalTypeMember {
		if err := createcategory.RequireMemberOverrideHierarchy(ctx, h.Repo, actor, detail.CommunityID, in.PrincipalID); err != nil {
			return ports.ChannelOverrideRowDetail{}, err
		}
	}

	out, err := h.Repo.UpsertChannelOverride(ctx, ports.UpsertChannelOverrideInput{
		ChannelID: in.ChannelID, OverrideID: uuid.Must(uuid.NewV7()),
		PrincipalType: string(pt), PrincipalID: in.PrincipalID,
		AllowBits: in.AllowBits, DenyBits: in.DenyBits,
		ActorUserID: actor.UserID, AuditID: uuid.Must(uuid.NewV7()), OutboxID: uuid.Must(uuid.NewV7()),
		Now: time.Now().UTC(),
	})
	if err != nil {
		return ports.ChannelOverrideRowDetail{}, createcategory.MapRepoErr(err)
	}
	return out, nil
}
