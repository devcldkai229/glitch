package createownershiptransfer

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"time"

	"github.com/devcldkai229/glitch/services/community/internal/adapters/outbound/identityclient"
	"github.com/devcldkai229/glitch/services/community/internal/adapters/outbound/postgres"
	"github.com/devcldkai229/glitch/services/community/internal/application/apperrors"
	"github.com/devcldkai229/glitch/services/community/internal/auth"
	"github.com/devcldkai229/glitch/services/community/internal/ports"
	"github.com/google/uuid"
)

const transferTTL = 7 * 24 * time.Hour

// Input for POST /v1/communities/{id}/ownership-transfers (#52).
type Input struct {
	Issuer         string
	Subject        string
	AuthTime       int64
	CommunityID    uuid.UUID
	ToUserID       uuid.UUID
	IdempotencyKey uuid.UUID
}

// Handler creates a PENDING ownership transfer (owner + re-auth).
type Handler struct {
	Users ports.UserResolver
	Repo  ports.CommunityRepository
}

// Handle requires current owner, recent auth_time, ACTIVE recipient.
func (h *Handler) Handle(ctx context.Context, in Input) (ports.OwnershipTransferRow, error) {
	if in.CommunityID == uuid.Nil || in.ToUserID == uuid.Nil || in.IdempotencyKey == uuid.Nil {
		return ports.OwnershipTransferRow{}, apperrors.ErrInvalidInput
	}
	p := auth.Principal{Issuer: in.Issuer, Subject: in.Subject, AuthTime: in.AuthTime}
	if !auth.RequireRecentAuth(p, apperrors.DeleteReauthWindow) {
		return ports.OwnershipTransferRow{}, apperrors.ErrReauthRequired
	}

	userID, _, err := h.Users.Resolve(ctx, in.Issuer, in.Subject)
	if err != nil {
		return ports.OwnershipTransferRow{}, mapResolveErr(err)
	}
	if userID == in.ToUserID {
		return ports.OwnershipTransferRow{}, apperrors.ErrInvalidInput
	}

	header, _, _, err := h.Repo.GetHeaderBatch(ctx, in.CommunityID.String(), true, userID)
	if err != nil {
		if errors.Is(err, postgres.ErrNotFound) {
			return ports.OwnershipTransferRow{}, apperrors.ErrNotFound
		}
		return ports.OwnershipTransferRow{}, err
	}
	if header.State != "ACTIVE" {
		return ports.OwnershipTransferRow{}, apperrors.ErrNotFound
	}
	if header.OwnerUserID != userID {
		return ports.OwnershipTransferRow{}, apperrors.ErrForbidden
	}

	card, err := h.Repo.GetMemberCard(ctx, in.CommunityID, in.ToUserID)
	if err != nil {
		if errors.Is(err, postgres.ErrNotFound) {
			return ports.OwnershipTransferRow{}, apperrors.ErrNotMember
		}
		return ports.OwnershipTransferRow{}, err
	}
	if card.Status != "ACTIVE" {
		return ports.OwnershipTransferRow{}, apperrors.ErrNotMember
	}

	now := time.Now().UTC()
	proof := sha256.Sum256([]byte(fmt.Sprintf("%d|%s|%s", in.AuthTime, in.Subject, in.CommunityID.String())))
	out, err := h.Repo.CreateOwnershipTransfer(ctx, ports.CreateOwnershipTransferInput{
		ID: uuid.Must(uuid.NewV7()), CommunityID: in.CommunityID,
		FromUserID: userID, ToUserID: in.ToUserID, RequestID: in.IdempotencyKey,
		ReauthProofHash: proof[:], ExpiresAt: now.Add(transferTTL), Now: now,
	})
	if err != nil {
		switch {
		case errors.Is(err, postgres.ErrTransferPending):
			return ports.OwnershipTransferRow{}, apperrors.ErrTransferPending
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
