package listredemptions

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

// Input for GET .../invites/{inviteId}/redemptions (#51).
type Input struct {
	Issuer      string
	Subject     string
	CommunityID uuid.UUID
	InviteID    uuid.UUID
	Cursor      *ports.InviteRedemptionCursor
	Limit       int
}

// Handler lists forensic redemptions.
type Handler struct {
	Users ports.UserResolver
	Repo  ports.CommunityRepository
}

// Handle requires MANAGE_INVITES (owner included via EvaluateBase AllBits).
func (h *Handler) Handle(ctx context.Context, in Input) ([]ports.InviteRedemptionRow, error) {
	if in.CommunityID == uuid.Nil || in.InviteID == uuid.Nil {
		return nil, apperrors.ErrInvalidInput
	}
	limit := in.Limit
	if limit <= 0 {
		limit = 50
	}
	if limit > 100 {
		limit = 100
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
	if !isOwner && !perms.Has(role.BitManageInvites) {
		return nil, apperrors.ErrForbidden
	}

	rows, err := h.Repo.ListInviteRedemptions(ctx, in.CommunityID, in.InviteID, in.Cursor, limit)
	if err != nil {
		if errors.Is(err, postgres.ErrNotFound) {
			return nil, apperrors.ErrNotFound
		}
		return nil, err
	}
	return rows, nil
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
