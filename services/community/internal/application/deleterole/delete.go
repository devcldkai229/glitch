package deleterole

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

// Input for DELETE /v1/communities/{id}/roles/{roleId}.
type Input struct {
	Issuer      string
	Subject     string
	CommunityID uuid.UUID
	RoleID      uuid.UUID
}

// Handler deletes a role (§5.8, #28).
type Handler struct {
	Users ports.UserResolver
	Repo  ports.CommunityRepository
}

// Handle requires MANAGE_ROLES + actorTop > role.priority.
func (h *Handler) Handle(ctx context.Context, in Input) error {
	if in.CommunityID == uuid.Nil || in.RoleID == uuid.Nil {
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
	if !isOwner && !perms.Has(role.BitManageRoles) {
		return apperrors.ErrForbidden
	}
	actorTop, _, err := h.Repo.LoadMemberPriorities(ctx, in.CommunityID, userID)
	if err != nil {
		return err
	}
	if !role.CanManageRolesHierarchy(isOwner, actorTop) {
		return apperrors.ErrHierarchyViolation
	}

	cur, err := h.Repo.GetRole(ctx, in.CommunityID, in.RoleID)
	if err != nil {
		if errors.Is(err, postgres.ErrNotFound) {
			return apperrors.ErrNotFound
		}
		return err
	}
	if cur.IsDefault || cur.IsManaged {
		return apperrors.ErrInvalidState
	}
	if !isOwner && !(actorTop > cur.Priority) {
		return apperrors.ErrHierarchyViolation
	}

	err = h.Repo.DeleteRole(ctx, ports.DeleteRoleInput{
		CommunityID: in.CommunityID, RoleID: in.RoleID, ActorUserID: userID,
		AuditID: uuid.Must(uuid.NewV7()), OutboxID: uuid.Must(uuid.NewV7()),
		Now: time.Now().UTC(),
	})
	if err != nil {
		return mapRepoErr(err)
	}
	return nil
}

func mapRepoErr(err error) error {
	switch {
	case errors.Is(err, postgres.ErrInvalidState):
		return apperrors.ErrInvalidState
	case errors.Is(err, postgres.ErrNotFound):
		return apperrors.ErrNotFound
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
