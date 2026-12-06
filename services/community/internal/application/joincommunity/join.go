package joincommunity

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

// Input for POST /v1/communities/{id}/join.
type Input struct {
	Issuer         string
	Subject        string
	CommunityID    uuid.UUID
	IdempotencyKey *uuid.UUID
}

// Result is the membership after join.
type Result struct {
	MembershipID uuid.UUID
	Status       string
	MemberCount  int
	Created      bool
}

// Handler joins a community (§5.4).
type Handler struct {
	Users ports.UserResolver
	Repo  ports.CommunityRepository
}

// Handle resolves actor, applies join_policy, then upserts membership.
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
	if header.State != "ACTIVE" {
		return Result{}, apperrors.ErrNotFound
	}

	// A PRIVATE community is reached only through an invite (redeeminvite);
	// to anyone who is not already a member it does not exist (404, not 403).
	isMember := mem.Found && (mem.Status == "ACTIVE" || mem.Status == "PENDING")
	if header.Visibility == "PRIVATE" && !isMember && header.OwnerUserID != userID {
		return Result{}, apperrors.ErrNotFound
	}

	var target string
	switch header.JoinPolicy {
	case "OPEN":
		target = "ACTIVE"
	case "APPROVAL":
		target = "PENDING"
	case "INVITE_ONLY":
		return Result{}, apperrors.ErrForbidden
	default:
		return Result{}, apperrors.ErrInvalidState
	}

	out, err := h.Repo.JoinCommunity(ctx, ports.JoinInput{
		CommunityID: in.CommunityID, UserID: userID, MembershipID: uuid.Must(uuid.NewV7()),
		TargetStatus: target, AuditID: uuid.Must(uuid.NewV7()), OutboxID: uuid.Must(uuid.NewV7()),
		IdempotencyKey: in.IdempotencyKey, Now: time.Now().UTC(),
	})
	if err != nil {
		return Result{}, mapJoinErr(err)
	}
	return Result{
		MembershipID: out.MembershipID,
		Status:       out.Status,
		MemberCount:  out.MemberCount,
		Created:      out.Created,
	}, nil
}

func mapJoinErr(err error) error {
	switch {
	case errors.Is(err, postgres.ErrBanned):
		return apperrors.ErrBanned
	case errors.Is(err, postgres.ErrCommunityFull):
		return apperrors.ErrCommunityFull
	case errors.Is(err, postgres.ErrNotFound):
		return apperrors.ErrNotFound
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
