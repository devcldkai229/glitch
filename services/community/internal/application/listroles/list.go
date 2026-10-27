package listroles

import (
	"context"
	"errors"
	"strconv"

	"github.com/devcldkai229/glitch/services/community/internal/adapters/outbound/identityclient"
	"github.com/devcldkai229/glitch/services/community/internal/adapters/outbound/postgres"
	"github.com/devcldkai229/glitch/services/community/internal/application/apperrors"
	"github.com/devcldkai229/glitch/services/community/internal/ports"
	"github.com/google/uuid"
)

// Input for GET /v1/communities/{id}/roles.
type Input struct {
	Issuer      string
	Subject     string
	CommunityID uuid.UUID
	IfNoneMatch string
}

// Result is the role list with ETag = policy_version.
type Result struct {
	Items       []ports.RoleRow
	ETag        string
	NotModified bool
}

// Handler lists roles (#25).
type Handler struct {
	Users ports.UserResolver
	Repo  ports.CommunityRepository
}

// Handle requires ACTIVE membership (or owner).
func (h *Handler) Handle(ctx context.Context, in Input) (Result, error) {
	if in.CommunityID == uuid.Nil {
		return Result{}, apperrors.ErrInvalidInput
	}
	userID, _, err := h.Users.Resolve(ctx, in.Issuer, in.Subject)
	if err != nil {
		return Result{}, mapResolveErr(err)
	}
	header, mem, _, err := h.Repo.GetHeaderBatch(ctx, in.CommunityID.String(), true, userID)
	if err != nil {
		if errors.Is(err, postgres.ErrNotFound) {
			return Result{}, apperrors.ErrNotFound
		}
		return Result{}, err
	}
	isOwner := header.OwnerUserID == userID
	isMember := mem.Found && mem.Status == "ACTIVE"
	if !isOwner && !isMember {
		return Result{}, apperrors.ErrNotFound
	}

	items, pv, err := h.Repo.ListRoles(ctx, in.CommunityID)
	if err != nil {
		if errors.Is(err, postgres.ErrNotFound) {
			return Result{}, apperrors.ErrNotFound
		}
		return Result{}, err
	}
	etag := strconv.FormatInt(pv, 10)
	if in.IfNoneMatch != "" && (in.IfNoneMatch == etag || in.IfNoneMatch == `"`+etag+`"`) {
		return Result{ETag: etag, NotModified: true}, nil
	}
	return Result{Items: items, ETag: etag}, nil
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
