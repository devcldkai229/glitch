package revokeinvite

import (
	"context"
	"errors"
	"time"

	"github.com/devcldkai229/glitch/services/community/internal/adapters/outbound/identityclient"
	"github.com/devcldkai229/glitch/services/community/internal/adapters/outbound/postgres"
	"github.com/devcldkai229/glitch/services/community/internal/application/apperrors"
	"github.com/devcldkai229/glitch/services/community/internal/domain/role"
	"github.com/devcldkai229/glitch/services/community/internal/ports"
	"github.com/google/uuid"
)

// Input for DELETE /v1/communities/{id}/invites/{inviteId} (#48).
type Input struct {
	Issuer          string
	Subject         string
	CommunityID     uuid.UUID
	InviteID        uuid.UUID
	ExpectedVersion int64
}

// Handler revokes an invite (FR-010).
type Handler struct {
	Users ports.UserResolver
	Repo  ports.CommunityRepository
}

// Handle allows MANAGE_INVITES or the invite creator.
func (h *Handler) Handle(ctx context.Context, in Input) (ports.InviteRow, error) {
	if in.CommunityID == uuid.Nil || in.InviteID == uuid.Nil || in.ExpectedVersion < 1 {
		return ports.InviteRow{}, apperrors.ErrInvalidInput
	}
	userID, _, err := h.Users.Resolve(ctx, in.Issuer, in.Subject)
	if err != nil {
		return ports.InviteRow{}, mapResolveErr(err)
	}

	header, mem, roles, err := h.Repo.GetHeaderBatch(ctx, in.CommunityID.String(), true, userID)
	if err != nil {
		if errors.Is(err, postgres.ErrNotFound) {
			return ports.InviteRow{}, apperrors.ErrNotFound
		}
		return ports.InviteRow{}, err
	}
	if header.State != "ACTIVE" {
		return ports.InviteRow{}, apperrors.ErrNotFound
	}
	isOwner := header.OwnerUserID == userID
	isMember := mem.Found && mem.Status == "ACTIVE"
	if !isOwner && !isMember {
		return ports.InviteRow{}, apperrors.ErrNotMember
	}

	inv, err := h.Repo.GetInviteByID(ctx, in.CommunityID, in.InviteID)
	if err != nil {
		if errors.Is(err, postgres.ErrNotFound) {
			return ports.InviteRow{}, apperrors.ErrNotFound
		}
		return ports.InviteRow{}, err
	}
	if inv.State != "ACTIVE" {
		return ports.InviteRow{}, apperrors.ErrInvalidState
	}

	perms := role.EvaluateBase(header.OwnerUserID, userID, roles)
	canManage := isOwner || perms.Has(role.BitManageInvites)
	isCreator := inv.CreatedByUserID == userID
	if !canManage && !isCreator {
		return ports.InviteRow{}, apperrors.ErrForbidden
	}

	out, err := h.Repo.RevokeInvite(ctx, ports.RevokeInviteInput{
		CommunityID: in.CommunityID, InviteID: in.InviteID,
		ExpectedVersion: in.ExpectedVersion, ActorUserID: userID, Now: time.Now().UTC(),
	})
	if err != nil {
		switch {
		case errors.Is(err, postgres.ErrNotFound):
			return ports.InviteRow{}, apperrors.ErrNotFound
		case errors.Is(err, postgres.ErrVersionConflict):
			return ports.InviteRow{}, apperrors.ErrVersionConflict
		default:
			return ports.InviteRow{}, err
		}
	}
	return out, nil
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
