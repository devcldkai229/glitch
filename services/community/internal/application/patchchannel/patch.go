package patchchannel

import (
	"context"
	"errors"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/devcldkai229/glitch/services/community/internal/adapters/outbound/postgres"
	"github.com/devcldkai229/glitch/services/community/internal/application/apperrors"
	"github.com/devcldkai229/glitch/services/community/internal/application/createcategory"
	"github.com/devcldkai229/glitch/services/community/internal/domain/channel"
	"github.com/devcldkai229/glitch/services/community/internal/domain/role"
	"github.com/devcldkai229/glitch/services/community/internal/ports"
	"github.com/google/uuid"
)

// Input for PATCH /v1/channels/{channelId} (#39).
type Input struct {
	Issuer          string
	Subject         string
	ChannelID       uuid.UUID
	ExpectedVersion int64
	Name            *string
	Topic           *string
	ClearTopic      bool
	SlowmodeSeconds *int
	ClearSlowmode   bool
	NSFW            *bool
	Visibility      *string
	RetentionDays   *int
	ClearRetention  bool
	// UserLimit / ClearUserLimit: VOICE channels only (1..25; clear = default 25).
	UserLimit      *int
	ClearUserLimit bool
}

// Handler patches a channel.
type Handler struct {
	Users ports.UserResolver
	Repo  ports.CommunityRepository
}

// Handle requires MANAGE_CHANNELS + OCC.
func (h *Handler) Handle(ctx context.Context, in Input) (ports.ChannelDetail, error) {
	if in.ChannelID == uuid.Nil || in.ExpectedVersion < 1 {
		return ports.ChannelDetail{}, apperrors.ErrInvalidInput
	}
	if in.Name == nil && in.Topic == nil && !in.ClearTopic && in.SlowmodeSeconds == nil && !in.ClearSlowmode &&
		in.NSFW == nil && in.Visibility == nil && in.RetentionDays == nil && !in.ClearRetention &&
		in.UserLimit == nil && !in.ClearUserLimit {
		return ports.ChannelDetail{}, apperrors.ErrInvalidInput
	}
	if in.Name != nil {
		n := strings.TrimSpace(*in.Name)
		if n == "" || utf8.RuneCountInString(n) > 100 {
			return ports.ChannelDetail{}, apperrors.ErrInvalidInput
		}
		in.Name = &n
	}
	if in.Visibility != nil {
		v := channel.Visibility(*in.Visibility)
		if !v.Valid() {
			return ports.ChannelDetail{}, apperrors.ErrInvalidInput
		}
	}
	if in.SlowmodeSeconds != nil && (*in.SlowmodeSeconds < 0 || *in.SlowmodeSeconds > 21600) {
		return ports.ChannelDetail{}, apperrors.ErrInvalidInput
	}
	if in.RetentionDays != nil && *in.RetentionDays < 0 {
		return ports.ChannelDetail{}, apperrors.ErrInvalidInput
	}
	if in.UserLimit != nil && (*in.UserLimit < 1 || *in.UserLimit > channel.DefaultVoiceUserLimit) {
		return ports.ChannelDetail{}, apperrors.ErrInvalidInput
	}

	detail, err := h.Repo.GetChannelDetail(ctx, in.ChannelID)
	if err != nil {
		if errors.Is(err, postgres.ErrNotFound) {
			return ports.ChannelDetail{}, apperrors.ErrNotFound
		}
		return ports.ChannelDetail{}, err
	}
	if (in.UserLimit != nil || in.ClearUserLimit) && detail.ChannelType != string(channel.ChannelTypeVoice) {
		return ports.ChannelDetail{}, apperrors.ErrInvalidInput // only VOICE channels have a user limit
	}
	if err := createcategory.RequireChannelAccess(ctx, h.Users, h.Repo, in.Issuer, in.Subject, detail.CommunityID, in.ChannelID, role.BitManageChannels); err != nil {
		return ports.ChannelDetail{}, err
	}
	userID, err := createcategory.RequireManageChannels(ctx, h.Users, h.Repo, in.Issuer, in.Subject, detail.CommunityID)
	if err != nil {
		return ports.ChannelDetail{}, err
	}
	out, err := h.Repo.PatchChannel(ctx, ports.PatchChannelInput{
		ChannelID: in.ChannelID, ExpectedVersion: in.ExpectedVersion,
		Name: in.Name, Topic: in.Topic, ClearTopic: in.ClearTopic,
		SlowmodeSeconds: in.SlowmodeSeconds, ClearSlowmode: in.ClearSlowmode,
		NSFW: in.NSFW, Visibility: in.Visibility,
		RetentionDays: in.RetentionDays, ClearRetention: in.ClearRetention,
		UserLimit: in.UserLimit, ClearUserLimit: in.ClearUserLimit,
		ActorUserID: userID, AuditID: uuid.Must(uuid.NewV7()),
		OutboxID: uuid.Must(uuid.NewV7()), OutboxPermID: uuid.Must(uuid.NewV7()),
		Now: time.Now().UTC(),
	})
	if err != nil {
		return ports.ChannelDetail{}, createcategory.MapRepoErr(err)
	}
	return out, nil
}
