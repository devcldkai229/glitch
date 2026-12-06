package restorechannel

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

// Input for POST /v1/channels/{channelId}/restore (#41).
type Input struct {
	Issuer          string
	Subject         string
	ChannelID       uuid.UUID
	ExpectedVersion int64
}

// Handler restores an archived channel.
type Handler struct {
	Users ports.UserResolver
	Repo  ports.CommunityRepository
}

// Handle requires MANAGE_CHANNELS + OCC; channel must be ARCHIVED.
func (h *Handler) Handle(ctx context.Context, in Input) (ports.ChannelDetail, error) {
	if in.ChannelID == uuid.Nil || in.ExpectedVersion < 1 {
		return ports.ChannelDetail{}, apperrors.ErrInvalidInput
	}
	detail, err := h.Repo.GetChannelDetail(ctx, in.ChannelID)
	if err != nil {
		if errors.Is(err, postgres.ErrNotFound) {
			return ports.ChannelDetail{}, apperrors.ErrNotFound
		}
		return ports.ChannelDetail{}, err
	}
	if err := createcategory.RequireChannelAccess(ctx, h.Users, h.Repo, in.Issuer, in.Subject, detail.CommunityID, in.ChannelID, role.BitManageChannels); err != nil {
		return ports.ChannelDetail{}, err
	}
	userID, err := createcategory.RequireManageChannels(ctx, h.Users, h.Repo, in.Issuer, in.Subject, detail.CommunityID)
	if err != nil {
		return ports.ChannelDetail{}, err
	}
	out, err := h.Repo.RestoreChannel(ctx, ports.ChannelLifecycleInput{
		ChannelID: in.ChannelID, ExpectedVersion: in.ExpectedVersion,
		ActorUserID: userID, AuditID: uuid.Must(uuid.NewV7()), OutboxID: uuid.Must(uuid.NewV7()),
		Now: time.Now().UTC(),
	})
	if err != nil {
		return ports.ChannelDetail{}, createcategory.MapRepoErr(err)
	}
	return out, nil
}
