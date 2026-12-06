package acceptownershiptransfer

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

// Input for POST /v1/ownership-transfers/{id}/accept (#53).
type Input struct {
	Issuer          string
	Subject         string
	TransferID      uuid.UUID
	ExpectedVersion int64
}

// Handler accepts a PENDING ownership transfer.
type Handler struct {
	Users ports.UserResolver
	Repo  ports.CommunityRepository
}

// Handle requires actor == to_user, ACTIVE membership, owned quota.
func (h *Handler) Handle(ctx context.Context, in Input) (ports.AcceptOwnershipTransferResult, error) {
	if in.TransferID == uuid.Nil || in.ExpectedVersion < 1 {
		return ports.AcceptOwnershipTransferResult{}, apperrors.ErrInvalidInput
	}
	userID, _, err := h.Users.Resolve(ctx, in.Issuer, in.Subject)
	if err != nil {
		return ports.AcceptOwnershipTransferResult{}, mapResolveErr(err)
	}

	tr, err := h.Repo.GetOwnershipTransferByID(ctx, in.TransferID)
	if err != nil {
		if errors.Is(err, postgres.ErrNotFound) {
			return ports.AcceptOwnershipTransferResult{}, apperrors.ErrNotFound
		}
		return ports.AcceptOwnershipTransferResult{}, err
	}
	// Someone else's transfer does not exist for this caller (404, not 403).
	if tr.ToUserID != userID {
		return ports.AcceptOwnershipTransferResult{}, apperrors.ErrNotFound
	}
	if tr.State != "PENDING" {
		return ports.AcceptOwnershipTransferResult{}, apperrors.ErrTransferInvalid
	}
	if !tr.ExpiresAt.After(time.Now().UTC()) {
		return ports.AcceptOwnershipTransferResult{}, apperrors.ErrTransferInvalid
	}

	card, err := h.Repo.GetMemberCard(ctx, tr.CommunityID, userID)
	if err != nil {
		if errors.Is(err, postgres.ErrNotFound) {
			return ports.AcceptOwnershipTransferResult{}, apperrors.ErrNotMember
		}
		return ports.AcceptOwnershipTransferResult{}, err
	}
	if card.Status != "ACTIVE" {
		return ports.AcceptOwnershipTransferResult{}, apperrors.ErrNotMember
	}

	owned, err := h.Repo.CountOwned(ctx, userID)
	if err != nil {
		return ports.AcceptOwnershipTransferResult{}, err
	}
	if owned >= apperrors.MaxOwnedCommunities {
		return ports.AcceptOwnershipTransferResult{}, apperrors.ErrQuotaExceeded
	}

	out, err := h.Repo.AcceptOwnershipTransfer(ctx, ports.AcceptOwnershipTransferInput{
		TransferID: in.TransferID, ExpectedVersion: in.ExpectedVersion, ActorUserID: userID,
		AuditID: uuid.Must(uuid.NewV7()), OutboxID: uuid.Must(uuid.NewV7()), Now: time.Now().UTC(),
	})
	if err != nil {
		return ports.AcceptOwnershipTransferResult{}, mapAcceptErr(err)
	}
	return out, nil
}

func mapAcceptErr(err error) error {
	switch {
	case errors.Is(err, postgres.ErrNotFound):
		return apperrors.ErrNotFound
	case errors.Is(err, postgres.ErrVersionConflict):
		return apperrors.ErrVersionConflict
	case errors.Is(err, postgres.ErrTransferInvalid):
		return apperrors.ErrTransferInvalid
	case errors.Is(err, postgres.ErrInvalidState):
		return apperrors.ErrInvalidState
	default:
		return err
	}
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
