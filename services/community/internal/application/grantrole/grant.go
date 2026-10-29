package grantrole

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

// Input for PUT /v1/communities/{id}/members/{userId}/roles/{roleId}.
type Input struct {
	Issuer       string
	Subject      string
	CommunityID  uuid.UUID
	TargetUserID uuid.UUID
	RoleID       uuid.UUID
	ExpiresAt    *time.Time
}

// Result reports whether a new grant row was created.
type Result struct {
	Created bool
}

// Handler grants a role (#30).
type Handler struct {
	Users ports.UserResolver
	Repo  ports.CommunityRepository
}

// Handle requires MANAGE_ROLES + CanModerate + role.priority < actorTop + F-014.
func (h *Handler) Handle(ctx context.Context, in Input) (Result, error) {
	if in.CommunityID == uuid.Nil || in.TargetUserID == uuid.Nil || in.RoleID == uuid.Nil {
		return Result{}, apperrors.ErrInvalidInput
	}
	if in.ExpiresAt != nil && !in.ExpiresAt.After(time.Now().UTC()) {
		return Result{}, apperrors.ErrInvalidInput
	}

	userID, _, err := h.Users.Resolve(ctx, in.Issuer, in.Subject)
	if err != nil {
		return Result{}, mapResolveErr(err)
	}
	header, mem, roles, err := h.Repo.GetHeaderBatch(ctx, in.CommunityID.String(), true, userID)
	if err != nil {
		if errors.Is(err, postgres.ErrNotFound) {
			return Result{}, apperrors.ErrNotFound
		}
		return Result{}, err
	}
	isOwner := header.OwnerUserID == userID
	isMember := mem.Found && mem.Status == "ACTIVE"
	if !isOwner && !isMember {
		return Result{}, apperrors.ErrNotMember
	}
	perms := role.EvaluateBase(header.OwnerUserID, userID, roles)
	if !isOwner && !perms.Has(role.BitManageRoles) {
		return Result{}, apperrors.ErrForbidden
	}
	actorTop, _, err := h.Repo.LoadMemberPriorities(ctx, in.CommunityID, userID)
	if err != nil {
		return Result{}, err
	}
	if !role.CanManageRolesHierarchy(isOwner, actorTop) {
		return Result{}, apperrors.ErrHierarchyViolation
	}

	targetIsOwner := header.OwnerUserID == in.TargetUserID
	targetTop, targetFound, err := h.Repo.LoadMemberPriorities(ctx, in.CommunityID, in.TargetUserID)
	if err != nil {
		return Result{}, err
	}
	if !targetFound {
		return Result{}, apperrors.ErrNotMember
	}
	if !role.CanModerate(isOwner, actorTop, targetTop, targetIsOwner) {
		return Result{}, apperrors.ErrHierarchyViolation
	}

	cur, err := h.Repo.GetRole(ctx, in.CommunityID, in.RoleID)
	if err != nil {
		if errors.Is(err, postgres.ErrNotFound) {
			return Result{}, apperrors.ErrNotFound
		}
		return Result{}, err
	}
	if cur.IsDefault {
		return Result{}, apperrors.ErrInvalidState
	}
	if !isOwner && !(cur.Priority < actorTop) {
		return Result{}, apperrors.ErrHierarchyViolation
	}
	if !role.CanAssignRoleBits(isOwner, perms, cur.AllowBits, cur.DenyBits) {
		return Result{}, apperrors.ErrHierarchyViolation
	}

	created, err := h.Repo.GrantRole(ctx, ports.GrantRoleInput{
		CommunityID: in.CommunityID, UserID: in.TargetUserID, RoleID: in.RoleID,
		GrantID: uuid.Must(uuid.NewV7()), ExpiresAt: in.ExpiresAt, ActorUserID: userID,
		AuditID: uuid.Must(uuid.NewV7()), OutboxID: uuid.Must(uuid.NewV7()),
		Now: time.Now().UTC(),
	})
	if err != nil {
		return Result{}, mapRepoErr(err)
	}
	return Result{Created: created}, nil
}

func mapRepoErr(err error) error {
	switch {
	case errors.Is(err, postgres.ErrNotMember):
		return apperrors.ErrNotMember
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
