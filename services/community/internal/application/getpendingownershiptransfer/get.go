package getpendingownershiptransfer

import (
	"context"
	"errors"

	"github.com/devcldkai229/glitch/services/community/internal/adapters/outbound/identityclient"
	"github.com/devcldkai229/glitch/services/community/internal/adapters/outbound/postgres"
	"github.com/devcldkai229/glitch/services/community/internal/application/apperrors"
	"github.com/devcldkai229/glitch/services/community/internal/ports"
	"github.com/google/uuid"
)

// Input for GET /v1/communities/{id}/ownership-transfers/pending (#55).
type Input struct {
	Issuer      string
	Subject     string
	CommunityID uuid.UUID
}

// Handler returns the open PENDING transfer if visible to actor.
type Handler struct {
	Users ports.UserResolver
	Repo  ports.CommunityRepository
}

// ErrNonePending: the caller owns the community and no transfer is pending.
var ErrNonePending = errors.New("getpendingownershiptransfer: none pending")

// Handle allows current owner or designated recipient.
func (h *Handler) Handle(ctx context.Context, in Input) (ports.OwnershipTransferRow, error) {
	if in.CommunityID == uuid.Nil {
		return ports.OwnershipTransferRow{}, apperrors.ErrInvalidInput
	}
	userID, _, err := h.Users.Resolve(ctx, in.Issuer, in.Subject)
	if err != nil {
		return ports.OwnershipTransferRow{}, mapResolveErr(err)
	}

	header, err := h.Repo.GetHeaderByID(ctx, in.CommunityID)
	if err != nil {
		if errors.Is(err, postgres.ErrNotFound) {
			return ports.OwnershipTransferRow{}, apperrors.ErrNotFound
		}
		return ports.OwnershipTransferRow{}, err
	}
	if header.State != "ACTIVE" {
		return ports.OwnershipTransferRow{}, apperrors.ErrNotFound
	}

	tr, err := h.Repo.GetPendingOwnershipTransfer(ctx, in.CommunityID)
	if err != nil {
		if errors.Is(err, postgres.ErrNotFound) {
			// The owner learns "none pending"; anyone else gets the same 404 as
			// before, so it never reveals whether a transfer is pending.
			if header.OwnerUserID == userID {
				return ports.OwnershipTransferRow{}, ErrNonePending
			}
			return ports.OwnershipTransferRow{}, apperrors.ErrNotFound
		}
		return ports.OwnershipTransferRow{}, err
	}
	if header.OwnerUserID != userID && tr.ToUserID != userID {
		return ports.OwnershipTransferRow{}, apperrors.ErrForbidden
	}
	return tr, nil
}

func mapResolveErr(err error) error {
	switch {
	case errors.Is(err, identityclient.ErrInactive):
		return apperrors.ErrInactive
	case errors.Is(err, identityclient.ErrUnavailable):
		return apperrors.ErrUnavailable
	default:
		return err
	}
}
