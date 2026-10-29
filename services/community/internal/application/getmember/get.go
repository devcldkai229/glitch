package getmember

import (
	"context"
	"errors"
	"time"

	"github.com/devcldkai229/glitch/services/community/internal/adapters/outbound/identityclient"
	"github.com/devcldkai229/glitch/services/community/internal/adapters/outbound/postgres"
	"github.com/devcldkai229/glitch/services/community/internal/application/apperrors"
	"github.com/devcldkai229/glitch/services/community/internal/ports"
	"github.com/google/uuid"
)

// Input for GET /v1/communities/{id}/members/{userId}.
type Input struct {
	Issuer      string
	Subject     string
	CommunityID uuid.UUID
	TargetUser  uuid.UUID
}

// Result is the member card (includes OCC version for PATCH #16/#17).
type Result struct {
	UserID     uuid.UUID
	Nickname   *string
	JoinedAt   time.Time
	MutedUntil *time.Time
	Status     string
	Version    int64
	RoleIDs    []uuid.UUID
}

// Handler loads one ACTIVE member card.
type Handler struct {
	Users ports.UserResolver
	Repo  ports.CommunityRepository
}

// Handle requires the caller to be an ACTIVE member (or owner).
func (h *Handler) Handle(ctx context.Context, in Input) (Result, error) {
	if in.CommunityID == uuid.Nil || in.TargetUser == uuid.Nil {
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
		if header.Visibility == "PRIVATE" || header.Visibility == "UNLISTED" {
			return Result{}, apperrors.ErrNotFound
		}
		return Result{}, apperrors.ErrNotMember
	}

	card, err := h.Repo.GetMemberCard(ctx, in.CommunityID, in.TargetUser)
	if err != nil {
		if errors.Is(err, postgres.ErrNotFound) {
			return Result{}, apperrors.ErrNotFound
		}
		return Result{}, err
	}
	return Result{
		UserID: card.UserID, Nickname: card.Nickname, JoinedAt: card.JoinedAt,
		MutedUntil: card.MutedUntil, Status: card.Status, Version: card.Version,
		RoleIDs: card.RoleIDs,
	}, nil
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
