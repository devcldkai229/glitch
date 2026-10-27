package listinvites

import (
	"context"
	"errors"

	"github.com/devcldkai229/glitch/services/community/internal/adapters/outbound/identityclient"
	"github.com/devcldkai229/glitch/services/community/internal/adapters/outbound/postgres"
	"github.com/devcldkai229/glitch/services/community/internal/application/apperrors"
	"github.com/devcldkai229/glitch/services/community/internal/domain/role"
	"github.com/devcldkai229/glitch/services/community/internal/ports"
	"github.com/google/uuid"
)

// Input for GET /v1/communities/{id}/invites (#47).
type Input struct {
	Issuer      string
	Subject     string
	CommunityID uuid.UUID
}

// Handler lists active invites (metadata only).
type Handler struct {
	Users ports.UserResolver
	Repo  ports.CommunityRepository
}

// Handle: MANAGE_INVITES → all; CREATE_INVITE only → own invites.
func (h *Handler) Handle(ctx context.Context, in Input) ([]ports.InviteRow, error) {
	if in.CommunityID == uuid.Nil {
		return nil, apperrors.ErrInvalidInput
	}
	userID, _, err := h.Users.Resolve(ctx, in.Issuer, in.Subject)
	if err != nil {
		return nil, mapResolveErr(err)
	}

	header, mem, roles, err := h.Repo.GetHeaderBatch(ctx, in.CommunityID.String(), true, userID)
	if err != nil {
		if errors.Is(err, postgres.ErrNotFound) {
			return nil, apperrors.ErrNotFound
		}
		return nil, err
	}
	if header.State != "ACTIVE" {
		return nil, apperrors.ErrNotFound
	}
	isOwner := header.OwnerUserID == userID
	isMember := mem.Found && mem.Status == "ACTIVE"
	if !isOwner && !isMember {
		return nil, apperrors.ErrNotMember
	}
	perms := role.EvaluateBase(header.OwnerUserID, userID, roles)
	canManage := isOwner || perms.Has(role.BitManageInvites)
	canCreate := isOwner || perms.Has(role.BitCreateInvite)
	if !canManage && !canCreate {
		return nil, apperrors.ErrForbidden
	}

	var createdBy *uuid.UUID
	if !canManage {
		createdBy = &userID
	}
	return h.Repo.ListActiveInvites(ctx, in.CommunityID, createdBy)
}

func mapResolveErr(err error) error {
	switch {
	case errors.Is(err, identityclient.ErrInactive):
		return apperrors.ErrInactive
	case errors.Is(err, identityclient.ErrUnavailable):
		return apperrors.ErrUnavailable
	default:
		return err
	}
}
