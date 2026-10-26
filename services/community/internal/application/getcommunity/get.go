package getcommunity

import (
	"context"
	"errors"
	"strconv"

	"github.com/devcldkai229/glitch/services/community/internal/adapters/outbound/identityclient"
	"github.com/devcldkai229/glitch/services/community/internal/adapters/outbound/postgres"
	"github.com/devcldkai229/glitch/services/community/internal/application/apperrors"
	"github.com/devcldkai229/glitch/services/community/internal/domain/role"
	"github.com/devcldkai229/glitch/services/community/internal/ports"
	"github.com/google/uuid"
)

// Result is the community header plus caller membership/permissions.
type Result struct {
	Header      ports.CommunityHeader
	IsMember    bool
	IsOwner     bool
	Permissions role.PermissionSet
	ETag        string
	NotModified bool
}

// Handler loads a community by id or slug with concealment rules.
type Handler struct {
	Users ports.UserResolver
	Repo  ports.CommunityRepository
}

// Handle returns the header or ErrNotFound (including private concealment → 404).
func (h *Handler) Handle(ctx context.Context, issuer, subject, idOrSlug, ifNoneMatch string) (Result, error) {
	userID, _, err := h.Users.Resolve(ctx, issuer, subject)
	if err != nil {
		return Result{}, mapResolveErr(err)
	}

	asUUID := false
	if _, err := uuid.Parse(idOrSlug); err == nil {
		asUUID = true
	}

	header, mem, roles, err := h.Repo.GetHeaderBatch(ctx, idOrSlug, asUUID, userID)
	if err != nil {
		if errors.Is(err, postgres.ErrNotFound) {
			return Result{}, apperrors.ErrNotFound
		}
		return Result{}, err
	}

	isMember := mem.Found && mem.Status == "ACTIVE"
	isOwner := header.OwnerUserID == userID
	perms := role.EvaluateBase(header.OwnerUserID, userID, roles)

	// Concealment: PRIVATE/UNLISTED + not member → 404 (not 403).
	if header.Visibility == "PRIVATE" || header.Visibility == "UNLISTED" {
		if !isMember && !isOwner {
			return Result{}, apperrors.ErrNotFound
		}
	}
	// PUBLIC visible to any authenticated ACTIVE user.

	etag := strconv.FormatInt(header.Version, 10)
	if ifNoneMatch != "" && (ifNoneMatch == etag || ifNoneMatch == `"`+etag+`"`) {
		return Result{ETag: etag, NotModified: true}, nil
	}

	return Result{
		Header:      header,
		IsMember:    isMember,
		IsOwner:     isOwner,
		Permissions: perms,
		ETag:        etag,
	}, nil
}

func mapResolveErr(err error) error {
	switch {
	case err == identityclient.ErrNotFound, err == identityclient.ErrInactive:
		return apperrors.ErrInactive
	case err == identityclient.ErrUnavailable:
		return apperrors.ErrUnavailable
	default:
		return err
	}
}
