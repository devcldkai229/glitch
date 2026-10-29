package getchannel

import (
	"context"
	"errors"
	"time"

	"github.com/devcldkai229/glitch/services/community/internal/adapters/outbound/identityclient"
	"github.com/devcldkai229/glitch/services/community/internal/adapters/outbound/postgres"
	"github.com/devcldkai229/glitch/services/community/internal/application/apperrors"
	"github.com/devcldkai229/glitch/services/community/internal/domain/role"
	"github.com/devcldkai229/glitch/services/community/internal/ports"
	"github.com/google/uuid"
)

// Input for GET /v1/channels/{channelId} (#38).
type Input struct {
	Issuer    string
	Subject   string
	ChannelID uuid.UUID
}

// Result includes channel fields + effective permissions.
type Result struct {
	Channel           ports.ChannelDetail
	Permissions       role.PermissionSet
	PermissionVersion int64
}

// Handler loads a channel with VIEW_CHANNEL gate (404 concealment).
type Handler struct {
	Users ports.UserResolver
	Repo  ports.CommunityRepository
}

// Handle returns 404 when missing VIEW_CHANNEL (FR-019).
func (h *Handler) Handle(ctx context.Context, in Input) (Result, error) {
	if in.ChannelID == uuid.Nil {
		return Result{}, apperrors.ErrInvalidInput
	}
	userID, _, err := h.Users.Resolve(ctx, in.Issuer, in.Subject)
	if err != nil {
		return Result{}, mapResolveErr(err)
	}
	detail, err := h.Repo.GetChannelDetail(ctx, in.ChannelID)
	if err != nil {
		if errors.Is(err, postgres.ErrNotFound) {
			return Result{}, apperrors.ErrNotFound
		}
		return Result{}, err
	}
	snap, err := h.Repo.LoadAuthzSnapshot(ctx, detail.CommunityID, userID, &in.ChannelID)
	if err != nil {
		if errors.Is(err, postgres.ErrNotFound) {
			return Result{}, apperrors.ErrNotFound
		}
		return Result{}, err
	}
	if !snap.Found {
		return Result{}, apperrors.ErrNotFound
	}
	bits, ok := role.EvaluateEffective(role.EffectiveInput{
		OwnerUserID: snap.OwnerUserID, UserID: userID, MembershipID: snap.MembershipID,
		MemberStatus: snap.MemberStatus, BannedUntil: snap.BannedUntil, MutedUntil: snap.MutedUntil,
		CommunityID: detail.CommunityID, CommunityState: snap.CommunityState,
		Roles: snap.Roles, Channel: snap.Channel, Overrides: snap.Overrides, Now: time.Now().UTC(),
	})
	if !ok || !bits.Has(role.BitViewChannel) {
		return Result{}, apperrors.ErrNotFound
	}
	return Result{
		Channel: detail, Permissions: bits, PermissionVersion: detail.PermissionVersion,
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
