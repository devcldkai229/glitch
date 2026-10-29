package leavecommunity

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

// Input for POST /v1/communities/{id}/leave.
type Input struct {
	Issuer      string
	Subject     string
	CommunityID uuid.UUID
}

// Handler leaves a community (§5.6); owner is blocked (FR-017).
type Handler struct {
	Users ports.UserResolver
	Repo  ports.CommunityRepository
}

// Handle resolves actor, blocks owner, then leaves.
func (h *Handler) Handle(ctx context.Context, in Input) error {
	if in.CommunityID == uuid.Nil {
		return apperrors.ErrInvalidInput
	}
	userID, _, err := h.Users.Resolve(ctx, in.Issuer, in.Subject)
	if err != nil {
		return mapResolveErr(err)
	}

	header, err := h.Repo.GetHeaderByID(ctx, in.CommunityID)
	if err != nil {
		if errors.Is(err, postgres.ErrNotFound) {
			return apperrors.ErrNotFound
		}
		return err
	}
	if header.OwnerUserID == userID {
		return apperrors.ErrForbidden
	}

	err = h.Repo.LeaveCommunity(ctx, ports.LeaveInput{
		CommunityID: in.CommunityID, UserID: userID,
		AuditID: uuid.Must(uuid.NewV7()), OutboxID: uuid.Must(uuid.NewV7()),
		Now: time.Now().UTC(),
	})
	if err != nil {
		return mapLeaveErr(err)
	}
	return nil
}

func mapLeaveErr(err error) error {
	switch {
	case errors.Is(err, postgres.ErrNotMember):
		return apperrors.ErrNotMember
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
