package createcategory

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

// Input for POST /v1/communities/{id}/categories (#34).
type Input struct {
	Issuer      string
	Subject     string
	CommunityID uuid.UUID
	Name        string
}

// Handler creates a category.
type Handler struct {
	Users ports.UserResolver
	Repo  ports.CommunityRepository
}

// Handle requires MANAGE_CHANNELS (owner exempt).
func (h *Handler) Handle(ctx context.Context, in Input) (ports.CategoryRow, error) {
	if in.CommunityID == uuid.Nil {
		return ports.CategoryRow{}, apperrors.ErrInvalidInput
	}
	name := strings.TrimSpace(in.Name)
	if name == "" || utf8.RuneCountInString(name) > 120 {
		return ports.CategoryRow{}, apperrors.ErrInvalidInput
	}
	userID, err := RequireManageChannels(ctx, h.Users, h.Repo, in.Issuer, in.Subject, in.CommunityID)
	if err != nil {
		return ports.CategoryRow{}, err
	}
	out, err := h.Repo.CreateCategory(ctx, ports.CreateCategoryInput{
		CommunityID: in.CommunityID, CategoryID: uuid.Must(uuid.NewV7()), Name: name,
		ActorUserID: userID, AuditID: uuid.Must(uuid.NewV7()), OutboxID: uuid.Must(uuid.NewV7()),
		Now: time.Now().UTC(),
	})
	if err != nil {
		return ports.CategoryRow{}, MapRepoErr(err)
	}
	return out, nil
}

// RequireManageChannels resolves the actor and checks MANAGE_CHANNELS (owner exempt).
func RequireManageChannels(ctx context.Context, users ports.UserResolver, repo ports.CommunityRepository, issuer, subject string, communityID uuid.UUID) (uuid.UUID, error) {
	userID, _, err := users.Resolve(ctx, issuer, subject)
	if err != nil {
		return uuid.Nil, mapResolveErr(err)
	}
	header, mem, roles, err := repo.GetHeaderBatch(ctx, communityID.String(), true, userID)
	if err != nil {
		if errors.Is(err, postgres.ErrNotFound) {
			return uuid.Nil, apperrors.ErrNotFound
		}
		return uuid.Nil, err
	}
	isOwner := header.OwnerUserID == userID
	isMember := mem.Found && mem.Status == "ACTIVE"
	if !isOwner && !isMember {
		return uuid.Nil, apperrors.ErrNotFound
	}
	if header.State != "ACTIVE" {
		return uuid.Nil, apperrors.ErrInvalidState
	}
	if isOwner {
		return userID, nil
	}
	perms := role.EvaluateBase(header.OwnerUserID, userID, roles)
	if !perms.Has(role.BitManageChannels) {
		return uuid.Nil, apperrors.ErrForbidden
	}
	return userID, nil
}

// ManageRolesActor is the resolved actor for MANAGE_ROLES use cases.
type ManageRolesActor struct {
	UserID   uuid.UUID
	IsOwner  bool
	ActorTop int
	Perms    role.PermissionSet
}

// RequireManageRoles resolves the actor and checks MANAGE_ROLES (owner exempt).
func RequireManageRoles(ctx context.Context, users ports.UserResolver, repo ports.CommunityRepository, issuer, subject string, communityID uuid.UUID) (ManageRolesActor, error) {
	userID, _, err := users.Resolve(ctx, issuer, subject)
	if err != nil {
		return ManageRolesActor{}, mapResolveErr(err)
	}
	header, mem, roles, err := repo.GetHeaderBatch(ctx, communityID.String(), true, userID)
	if err != nil {
		if errors.Is(err, postgres.ErrNotFound) {
			return ManageRolesActor{}, apperrors.ErrNotFound
		}
		return ManageRolesActor{}, err
	}
	isOwner := header.OwnerUserID == userID
	isMember := mem.Found && mem.Status == "ACTIVE"
	if !isOwner && !isMember {
		return ManageRolesActor{}, apperrors.ErrNotFound
	}
	if header.State != "ACTIVE" {
		return ManageRolesActor{}, apperrors.ErrInvalidState
	}
	actorTop, _, err := repo.LoadMemberPriorities(ctx, communityID, userID)
	if err != nil {
		return ManageRolesActor{}, err
	}
	perms := role.EvaluateBase(header.OwnerUserID, userID, roles)
	if !isOwner && !perms.Has(role.BitManageRoles) {
		return ManageRolesActor{}, apperrors.ErrForbidden
	}
	if !role.CanManageRolesHierarchy(isOwner, actorTop) {
		return ManageRolesActor{}, apperrors.ErrHierarchyViolation
	}
	return ManageRolesActor{UserID: userID, IsOwner: isOwner, ActorTop: actorTop, Perms: perms}, nil
}

// MapRepoErr maps postgres channel/category errors to apperrors.
func MapRepoErr(err error) error {
	switch {
	case errors.Is(err, postgres.ErrQuotaExceeded):
		return apperrors.ErrQuotaExceeded
	case errors.Is(err, postgres.ErrNotFound):
		return apperrors.ErrNotFound
	case errors.Is(err, postgres.ErrVersionConflict):
		return apperrors.ErrVersionConflict
	case errors.Is(err, postgres.ErrSlugTaken):
		return apperrors.ErrSlugTaken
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
