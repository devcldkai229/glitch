package movechannel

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

// Input for POST /v1/channels/{channelId}/move (#40).
type Input struct {
	Issuer          string
	Subject         string
	ChannelID       uuid.UUID
	ExpectedVersion int64
	CategoryID      *uuid.UUID
	SetCategory     bool
	ClearCategory   bool
	BeforeID        *uuid.UUID
	AfterID         *uuid.UUID
}

// Handler moves a channel.
type Handler struct {
	Users ports.UserResolver
	Repo  ports.CommunityRepository
}

// Handle requires MANAGE_CHANNELS + OCC.
func (h *Handler) Handle(ctx context.Context, in Input) (ports.ChannelDetail, error) {
	if in.ChannelID == uuid.Nil || in.ExpectedVersion < 1 {
		return ports.ChannelDetail{}, apperrors.ErrInvalidInput
	}
	if !in.SetCategory && !in.ClearCategory && in.BeforeID == nil && in.AfterID == nil {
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
	out, err := h.Repo.MoveChannel(ctx, ports.MoveChannelInput{
		ChannelID: in.ChannelID, ExpectedVersion: in.ExpectedVersion,
		CategoryID: in.CategoryID, SetCategory: in.SetCategory, ClearCategory: in.ClearCategory,
		BeforeID: in.BeforeID, AfterID: in.AfterID,
		ActorUserID: userID, AuditID: uuid.Must(uuid.NewV7()), OutboxID: uuid.Must(uuid.NewV7()),
		Now: time.Now().UTC(),
	})
	if err != nil {
		return ports.ChannelDetail{}, createcategory.MapRepoErr(err)
	}
	return out, nil
}
