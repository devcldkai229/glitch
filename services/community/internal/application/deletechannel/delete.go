package deletechannel

import (
	"context"
	"time"

	"github.com/devcldkai229/glitch/services/community/internal/application/apperrors"
	"github.com/devcldkai229/glitch/services/community/internal/application/createcategory"
	"github.com/devcldkai229/glitch/services/community/internal/domain/role"
	"github.com/devcldkai229/glitch/services/community/internal/ports"
	"github.com/google/uuid"
)

// Input for DELETE /v1/channels/{channelId} (#42).
type Input struct {
	Issuer          string
	Subject         string
	ChannelID       uuid.UUID
	ExpectedVersion int64
}

// Result indicates idempotent soft-delete.
type Result struct {
	AlreadyDeleted bool
}

// Handler soft-deletes a channel.
type Handler struct {
	Users ports.UserResolver
	Repo  ports.CommunityRepository
}

// Handle requires MANAGE_CHANNELS + OCC; already DELETED → 204.
func (h *Handler) Handle(ctx context.Context, in Input) (Result, error) {
	if in.ChannelID == uuid.Nil {
		return Result{}, apperrors.ErrInvalidInput
	}
	communityID, state, _, err := h.Repo.LookupChannelMeta(ctx, in.ChannelID)
	if err != nil {
		return Result{}, createcategory.MapRepoErr(err)
	}
	if state != "DELETED" {
		if err := createcategory.RequireChannelAccess(ctx, h.Users, h.Repo, in.Issuer, in.Subject, communityID, in.ChannelID, role.BitManageChannels); err != nil {
			return Result{}, err
		}
	}
	userID, err := createcategory.RequireManageChannels(ctx, h.Users, h.Repo, in.Issuer, in.Subject, communityID)
	if err != nil {
		return Result{}, err
	}
	if state == "DELETED" {
		return Result{AlreadyDeleted: true}, nil
	}
	if in.ExpectedVersion < 1 {
		return Result{}, apperrors.ErrInvalidInput
	}
	already, err := h.Repo.SoftDeleteChannel(ctx, ports.ChannelLifecycleInput{
		ChannelID: in.ChannelID, ExpectedVersion: in.ExpectedVersion,
		ActorUserID: userID, AuditID: uuid.Must(uuid.NewV7()), OutboxID: uuid.Must(uuid.NewV7()),
		Now: time.Now().UTC(),
	})
	if err != nil {
		return Result{}, createcategory.MapRepoErr(err)
	}
	return Result{AlreadyDeleted: already}, nil
}
