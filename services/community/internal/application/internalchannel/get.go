package internalchannel

import (
	"context"
	"errors"

	"github.com/devcldkai229/glitch/services/community/internal/adapters/outbound/postgres"
	"github.com/devcldkai229/glitch/services/community/internal/application/apperrors"
	"github.com/devcldkai229/glitch/services/community/internal/ports"
	"github.com/google/uuid"
)

// Input for GET /internal/v1/channels/{id} (#59).
type Input struct {
	ChannelID uuid.UUID
}

// Result is the channel metadata Messaging needs for tenant binding.
type Result struct {
	CommunityID       uuid.UUID
	ChannelType       string
	State             string
	SlowmodeSeconds   *int
	RetentionDays     *int
	PermissionVersion int64
	// UserLimit is the VOICE seat cap (nil = DefaultVoiceUserLimit); Media reads it.
	UserLimit *int
}

// Handler loads channel detail without end-user JWT (internal key only).
type Handler struct {
	Repo ports.CommunityRepository
}

// Handle returns channel fields or NotFound.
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
	return Result{
		CommunityID:       detail.CommunityID,
		ChannelType:       detail.ChannelType,
		State:             detail.State,
		SlowmodeSeconds:   detail.SlowmodeSeconds,
		RetentionDays:     detail.RetentionDays,
		PermissionVersion: detail.PermissionVersion,
		UserLimit:         detail.UserLimit,
	}, nil
}
