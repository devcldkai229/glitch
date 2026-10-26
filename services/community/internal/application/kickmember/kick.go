package kickmember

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

// Input for POST /v1/communities/{id}/members/{userId}/kick.
type Input struct {
	Issuer       string
	Subject      string
	CommunityID  uuid.UUID
	TargetUserID uuid.UUID
}

// Handler kicks an ACTIVE member (§5.6).
type Handler struct {
	Users ports.UserResolver
	Repo  ports.CommunityRepository
}

// Handle requires KICK_MEMBERS + hierarchy; cannot kick owner/self.
func (h *Handler) Handle(ctx context.Context, in Input) error {
	if in.CommunityID == uuid.Nil || in.TargetUserID == uuid.Nil {
		return apperrors.ErrInvalidInput
	}
	userID, _, err := h.Users.Resolve(ctx, in.Issuer, in.Subject)
	if err != nil {
		return mapResolveErr(err)
	}
	if userID == in.TargetUserID {
		return apperrors.ErrForbidden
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
	if !isOwner && !perms.Has(role.BitKickMembers) {
		return apperrors.ErrForbidden
	}

	targetIsOwner := header.OwnerUserID == in.TargetUserID
	actorTop, _, err := h.Repo.LoadMemberPriorities(ctx, in.CommunityID, userID)
	if err != nil {
		return err
	}
	targetTop, targetFound, err := h.Repo.LoadMemberPriorities(ctx, in.CommunityID, in.TargetUserID)
	if err != nil {
		return err
	}
	if !targetFound {
		return apperrors.ErrNotMember
	}
	if !role.CanModerate(isOwner, actorTop, targetTop, targetIsOwner) {
		return apperrors.ErrHierarchyViolation
	}

	err = h.Repo.KickMember(ctx, ports.KickMemberInput{
		CommunityID: in.CommunityID, UserID: in.TargetUserID, ActorUserID: userID,
		AuditID: uuid.Must(uuid.NewV7()), OutboxID: uuid.Must(uuid.NewV7()),
		Now: time.Now().UTC(),
	})
	if err != nil {
		return mapKickErr(err)
	}
	return nil
}

func mapKickErr(err error) error {
	switch {
	case errors.Is(err, postgres.ErrNotMember):
		return apperrors.ErrNotMember
	case errors.Is(err, postgres.ErrInvalidState):
		return apperrors.ErrInvalidState
	default:
		return err
	}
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
