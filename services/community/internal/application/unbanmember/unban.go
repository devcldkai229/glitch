package unbanmember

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

// Input for DELETE /v1/communities/{id}/bans/{userId}.
type Input struct {
	Issuer       string
	Subject      string
	CommunityID  uuid.UUID
	TargetUserID uuid.UUID
}

// Handler revokes an ACTIVE ban.
type Handler struct {
	Users ports.UserResolver
	Repo  ports.CommunityRepository
}

// Handle requires BAN_MEMBERS (no hierarchy vs target).
func (h *Handler) Handle(ctx context.Context, in Input) error {
	if in.CommunityID == uuid.Nil || in.TargetUserID == uuid.Nil {
		return apperrors.ErrInvalidInput
	}
	userID, _, err := h.Users.Resolve(ctx, in.Issuer, in.Subject)
	if err != nil {
		return mapResolveErr(err)
	}

	header, mem, roles, err := h.Repo.GetHeaderBatch(ctx, in.CommunityID.String(), true, userID)
	if err != nil {
		if errors.Is(err, postgres.ErrNotFound) {
			return apperrors.ErrNotFound
		}
		return err
	}
	isOwner := header.OwnerUserID == userID
	isMember := mem.Found && mem.Status == "ACTIVE"
	if !isOwner && !isMember {
		return apperrors.ErrNotMember
	}
	perms := role.EvaluateBase(header.OwnerUserID, userID, roles)
	if !isOwner && !perms.Has(role.BitBanMembers) {
		return apperrors.ErrForbidden
	}

	err = h.Repo.UnbanMember(ctx, ports.UnbanMemberInput{
		CommunityID: in.CommunityID, UserID: in.TargetUserID, ActorUserID: userID,
		AuditID: uuid.Must(uuid.NewV7()), OutboxID: uuid.Must(uuid.NewV7()),
		Now: time.Now().UTC(),
	})
	if err != nil {
		if errors.Is(err, postgres.ErrNotFound) {
			return apperrors.ErrNotFound
		}
		return err
	}
	return nil
}

func mapResolveErr(err error) error {
	switch {
	case errors.Is(err, identityclient.ErrNotFound), errors.Is(err, identityclient.ErrInactive):
		return apperrors.ErrInactive
	case errors.Is(err, identityclient.ErrUnavailable):
		return apperrors.ErrUnavailable
	default:
		return err
	}
}
