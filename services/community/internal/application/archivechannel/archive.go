package archivechannel

import (
	"context"
	"errors"
	"time"

	"github.com/devcldkai229/glitch/services/community/internal/adapters/outbound/postgres"
	"github.com/devcldkai229/glitch/services/community/internal/application/apperrors"
	"github.com/devcldkai229/glitch/services/community/internal/application/createcategory"
	"github.com/devcldkai229/glitch/services/community/internal/domain/role"
	"github.com/devcldkai229/glitch/services/community/internal/ports"
	"github.com/google/uuid"
)

// Input for POST /v1/channels/{channelId}/archive (#41).
type Input struct {
	Issuer          string
	Subject         string
	ChannelID       uuid.UUID
	ExpectedVersion int64
}

// Result indicates idempotent archive.
type Result struct {
	AlreadyArchived bool
	Channel         ports.ChannelDetail
}

// Handler archives a channel.
type Handler struct {
	Users ports.UserResolver
	Repo  ports.CommunityRepository
}

// Handle requires MANAGE_CHANNELS + OCC (skipped when already archived).
func (h *Handler) Handle(ctx context.Context, in Input) (Result, error) {
	if in.ChannelID == uuid.Nil {
		return Result{}, apperrors.ErrInvalidInput
	}
	detail, err := h.Repo.GetChannelDetail(ctx, in.ChannelID)
	if err != nil {
		if errors.Is(err, postgres.ErrNotFound) {
			return Result{}, apperrors.ErrNotFound
		}
		return Result{}, err
	}
	if err := createcategory.RequireChannelAccess(ctx, h.Users, h.Repo, in.Issuer, in.Subject, detail.CommunityID, in.ChannelID, role.BitManageChannels); err != nil {
		return Result{}, err
	}
	if detail.State == "ARCHIVED" {
		return Result{AlreadyArchived: true, Channel: detail}, nil
	}
	if in.ExpectedVersion < 1 {
		return Result{}, apperrors.ErrInvalidInput
	}
	userID, err := createcategory.RequireManageChannels(ctx, h.Users, h.Repo, in.Issuer, in.Subject, detail.CommunityID)
	if err != nil {
		return Result{}, err
	}
	already, out, err := h.Repo.ArchiveChannel(ctx, ports.ChannelLifecycleInput{
		ChannelID: in.ChannelID, ExpectedVersion: in.ExpectedVersion,
		ActorUserID: userID, AuditID: uuid.Must(uuid.NewV7()), OutboxID: uuid.Must(uuid.NewV7()),
		Now: time.Now().UTC(),
	})
	if err != nil {
		return Result{}, createcategory.MapRepoErr(err)
	}
	return Result{AlreadyArchived: already, Channel: out}, nil
}
