package createrole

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

// Input for POST /v1/communities/{id}/roles.
type Input struct {
	Issuer      string
	Subject     string
	CommunityID uuid.UUID
	Name        string
	Priority    *int
	ColorHex    *string
	AllowBits   *role.PermissionSet
	DenyBits    *role.PermissionSet
}

// Handler creates a custom role (#26).
type Handler struct {
	Users ports.UserResolver
	Repo  ports.CommunityRepository
}

// Handle requires MANAGE_ROLES + hierarchy + F-014.
func (h *Handler) Handle(ctx context.Context, in Input) (ports.RoleRow, error) {
	if in.CommunityID == uuid.Nil {
		return ports.RoleRow{}, apperrors.ErrInvalidInput
	}
	name := strings.TrimSpace(in.Name)
	if name == "" || utf8.RuneCountInString(name) > 80 || name == "@everyone" {
		return ports.RoleRow{}, apperrors.ErrInvalidInput
	}
	if in.ColorHex != nil && !validColorHex(*in.ColorHex) {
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

	var allow, deny role.PermissionSet
	if in.AllowBits != nil {
		allow = *in.AllowBits
	}
	if in.DenyBits != nil {
		deny = *in.DenyBits
	}
	if !allow.Disjoint(deny) {
		return ports.RoleRow{}, apperrors.ErrInvalidInput
	}
	if !role.CanAssignRoleBits(isOwner, perms, allow, deny) {
		return ports.RoleRow{}, apperrors.ErrHierarchyViolation
	}

	priority := 1
	if isOwner {
		if in.Priority != nil {
			priority = *in.Priority
		}
	} else {
		if in.Priority != nil {
			priority = *in.Priority
		} else {
			priority = actorTop - 1
		}
		if priority < 0 || priority >= actorTop {
			return ports.RoleRow{}, apperrors.ErrHierarchyViolation
		}
	}
	if priority < 0 {
		return ports.RoleRow{}, apperrors.ErrInvalidInput
	}

	out, err := h.Repo.CreateRole(ctx, ports.CreateRoleInput{
		CommunityID: in.CommunityID, RoleID: uuid.Must(uuid.NewV7()),
		Name: name, Priority: priority, AllowBits: allow, DenyBits: deny, ColorHex: in.ColorHex,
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
	case errors.Is(err, postgres.ErrQuotaExceeded):
		return apperrors.ErrQuotaExceeded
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
