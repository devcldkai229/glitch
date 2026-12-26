package reorderroles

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

// Item is one reorder entry.
type Item struct {
	RoleID          uuid.UUID
	Priority        int
	ExpectedVersion int64
}

// Input for PATCH /v1/communities/{id}/roles/order.
type Input struct {
	Issuer      string
	Subject     string
	CommunityID uuid.UUID
	Items       []Item
}

// Handler reorders roles (#29).
type Handler struct {
	Users ports.UserResolver
	Repo  ports.CommunityRepository
}

// Handle requires MANAGE_ROLES; OCC on every row. A non-owner may only move
// roles that are strictly below its own top role, to a priority still below
// it (security review 2026-12-06: the current priority was not checked, so a
// manager could pull an admin role under itself and then edit or strip it).
func (h *Handler) Handle(ctx context.Context, in Input) error {
	if in.CommunityID == uuid.Nil || len(in.Items) == 0 {
		return apperrors.ErrInvalidInput
	}
	seen := map[uuid.UUID]struct{}{}
	for _, it := range in.Items {
		if it.RoleID == uuid.Nil || it.ExpectedVersion < 1 || it.Priority < 0 {
			return apperrors.ErrInvalidInput
		}
		if _, ok := seen[it.RoleID]; ok {
			return apperrors.ErrInvalidInput
		}
		seen[it.RoleID] = struct{}{}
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
	if !isOwner {
		for _, it := range in.Items {
			if it.Priority >= actorTop {
				return apperrors.ErrHierarchyViolation
			}
		}
	}

	items := make([]ports.RoleOrderItem, 0, len(in.Items))
	for _, it := range in.Items {
		items = append(items, ports.RoleOrderItem{
			RoleID: it.RoleID, Priority: it.Priority, ExpectedVersion: it.ExpectedVersion,
		})
	}
	err = h.Repo.ReorderRoles(ctx, ports.ReorderRolesInput{
		CommunityID: in.CommunityID, Items: items, ActorUserID: userID,
		ActorIsOwner: isOwner, ActorTop: actorTop,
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
	case errors.Is(err, postgres.ErrVersionConflict):
		return apperrors.ErrVersionConflict
	case errors.Is(err, postgres.ErrHierarchy):
		return apperrors.ErrHierarchyViolation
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
