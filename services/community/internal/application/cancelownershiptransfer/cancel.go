package cancelownershiptransfer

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

// Input for POST /v1/ownership-transfers/{id}/cancel (#54).
type Input struct {
	Issuer          string
	Subject         string
	TransferID      uuid.UUID
	ExpectedVersion int64
}

// Handler cancels a PENDING ownership transfer (owner only).
type Handler struct {
	Users ports.UserResolver
	Repo  ports.CommunityRepository
}

// Handle requires actor == from_user / current community owner.
func (h *Handler) Handle(ctx context.Context, in Input) (ports.OwnershipTransferRow, error) {
	if in.TransferID == uuid.Nil || in.ExpectedVersion < 1 {
		return ports.OwnershipTransferRow{}, apperrors.ErrInvalidInput
	}
	userID, _, err := h.Users.Resolve(ctx, in.Issuer, in.Subject)
	if err != nil {
		return ports.OwnershipTransferRow{}, mapResolveErr(err)
	}

	tr, err := h.Repo.GetOwnershipTransferByID(ctx, in.TransferID)
	if err != nil {
		if errors.Is(err, postgres.ErrNotFound) {
			return ports.OwnershipTransferRow{}, apperrors.ErrNotFound
		}
		return ports.OwnershipTransferRow{}, err
	}
	if tr.State != "PENDING" {
		return ports.OwnershipTransferRow{}, apperrors.ErrTransferInvalid
	}

	header, err := h.Repo.GetHeaderByID(ctx, tr.CommunityID)
	if err != nil {
		if errors.Is(err, postgres.ErrNotFound) {
			return ports.OwnershipTransferRow{}, apperrors.ErrNotFound
		}
		return ports.OwnershipTransferRow{}, err
	}
	if header.OwnerUserID != userID && tr.FromUserID != userID {
		return ports.OwnershipTransferRow{}, apperrors.ErrForbidden
	}
	// Prefer current owner; from_user must still match owner for safety.
	if header.OwnerUserID != userID {
		return ports.OwnershipTransferRow{}, apperrors.ErrForbidden
	}

	out, err := h.Repo.CancelOwnershipTransfer(ctx, ports.CancelOwnershipTransferInput{
		TransferID: in.TransferID, CommunityID: tr.CommunityID,
		ExpectedVersion: in.ExpectedVersion, ActorUserID: userID, Now: time.Now().UTC(),
	})
	if err != nil {
		switch {
		case errors.Is(err, postgres.ErrNotFound):
			return ports.OwnershipTransferRow{}, apperrors.ErrNotFound
		case errors.Is(err, postgres.ErrVersionConflict):
			return ports.OwnershipTransferRow{}, apperrors.ErrVersionConflict
		case errors.Is(err, postgres.ErrTransferInvalid):
			return ports.OwnershipTransferRow{}, apperrors.ErrTransferInvalid
		default:
			return ports.OwnershipTransferRow{}, err
		}
	}
	return out, nil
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
