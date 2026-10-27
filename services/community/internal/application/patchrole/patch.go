package patchrole

import (
	"context"
	"errors"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/devcldkai229/glitch/services/community/internal/adapters/outbound/identityclient"
	"github.com/devcldkai229/glitch/services/community/internal/adapters/outbound/postgres"
	"github.com/devcldkai229/glitch/services/community/internal/application/apperrors"
	"github.com/devcldkai229/glitch/services/community/internal/domain/role"
	"github.com/devcldkai229/glitch/services/community/internal/ports"
	"github.com/google/uuid"
)

// Input for PATCH /v1/communities/{id}/roles/{roleId}.
type Input struct {
	Issuer          string
	Subject         string
	CommunityID     uuid.UUID
	RoleID          uuid.UUID
	ExpectedVersion int64
	SetName         bool
	Name            string
	SetPriority     bool
	Priority        int
	SetColor        bool
	ColorHex        *string
	SetAllow        bool
	AllowBits       role.PermissionSet
	SetDeny         bool
	DenyBits        role.PermissionSet
}

// Handler patches a role (#27).
type Handler struct {
	Users ports.UserResolver
	Repo  ports.CommunityRepository
}

// Handle requires MANAGE_ROLES + hierarchy + F-014 on resulting bits.
func (h *Handler) Handle(ctx context.Context, in Input) (ports.RoleRow, error) {
	if in.CommunityID == uuid.Nil || in.RoleID == uuid.Nil || in.ExpectedVersion < 1 {
		return ports.RoleRow{}, apperrors.ErrInvalidInput
	}
	if !in.SetName && !in.SetPriority && !in.SetColor && !in.SetAllow && !in.SetDeny {
		return ports.RoleRow{}, apperrors.ErrInvalidInput
	}
	if in.SetName {
		name := strings.TrimSpace(in.Name)
		if name == "" || utf8.RuneCountInString(name) > 80 {
			return ports.RoleRow{}, apperrors.ErrInvalidInput
		}
		in.Name = name
	}
	if in.SetColor && in.ColorHex != nil && !validColorHex(*in.ColorHex) {
		return ports.RoleRow{}, apperrors.ErrInvalidInput
	}

	userID, _, err := h.Users.Resolve(ctx, in.Issuer, in.Subject)
	if err != nil {
		return ports.RoleRow{}, mapResolveErr(err)
	}
	header, mem, roles, err := h.Repo.GetHeaderBatch(ctx, in.CommunityID.String(), true, userID)
	if err != nil {
		if errors.Is(err, postgres.ErrNotFound) {
			return ports.RoleRow{}, apperrors.ErrNotFound
		}
		return ports.RoleRow{}, err
	}
	isOwner := header.OwnerUserID == userID
	isMember := mem.Found && mem.Status == "ACTIVE"
	if !isOwner && !isMember {
		return ports.RoleRow{}, apperrors.ErrNotMember
	}
	perms := role.EvaluateBase(header.OwnerUserID, userID, roles)
	if !isOwner && !perms.Has(role.BitManageRoles) {
		return ports.RoleRow{}, apperrors.ErrForbidden
	}
	actorTop, _, err := h.Repo.LoadMemberPriorities(ctx, in.CommunityID, userID)
	if err != nil {
		return ports.RoleRow{}, err
	}
	if !role.CanManageRolesHierarchy(isOwner, actorTop) {
		return ports.RoleRow{}, apperrors.ErrHierarchyViolation
	}

	cur, err := h.Repo.GetRole(ctx, in.CommunityID, in.RoleID)
	if err != nil {
		if errors.Is(err, postgres.ErrNotFound) {
			return ports.RoleRow{}, apperrors.ErrNotFound
		}
		return ports.RoleRow{}, err
	}
	if !isOwner && cur.Priority >= actorTop {
		return ports.RoleRow{}, apperrors.ErrHierarchyViolation
	}
	if in.SetPriority && !isOwner && in.Priority >= actorTop {
		return ports.RoleRow{}, apperrors.ErrHierarchyViolation
	}

	allow, deny := cur.AllowBits, cur.DenyBits
	if in.SetAllow {
		allow = in.AllowBits
	}
	if in.SetDeny {
		deny = in.DenyBits
	}
	if !allow.Disjoint(deny) {
		return ports.RoleRow{}, apperrors.ErrInvalidInput
	}
	if !role.CanAssignRoleBits(isOwner, perms, allow, deny) {
		return ports.RoleRow{}, apperrors.ErrHierarchyViolation
	}

	out, err := h.Repo.PatchRole(ctx, ports.PatchRoleInput{
		CommunityID: in.CommunityID, RoleID: in.RoleID, ExpectedVersion: in.ExpectedVersion,
		SetName: in.SetName, Name: in.Name, SetPriority: in.SetPriority, Priority: in.Priority,
		SetColor: in.SetColor, ColorHex: in.ColorHex,
		SetAllow: in.SetAllow, AllowBits: allow, SetDeny: in.SetDeny, DenyBits: deny,
		ActorUserID: userID, AuditID: uuid.Must(uuid.NewV7()), OutboxID: uuid.Must(uuid.NewV7()),
		Now: time.Now().UTC(),
	})
	if err != nil {
		return ports.RoleRow{}, mapRepoErr(err)
	}
	return out, nil
}

func validColorHex(s string) bool {
	if len(s) != 7 || s[0] != '#' {
		return false
	}
	for i := 1; i < 7; i++ {
		c := s[i]
		if (c < '0' || c > '9') && (c < 'a' || c > 'f') && (c < 'A' || c > 'F') {
			return false
		}
	}
	return true
}

func mapRepoErr(err error) error {
	switch {
	case errors.Is(err, postgres.ErrRoleNameTaken):
		return apperrors.ErrRoleNameTaken
	case errors.Is(err, postgres.ErrVersionConflict):
		return apperrors.ErrVersionConflict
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
