package createchannel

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
	"github.com/devcldkai229/glitch/services/community/internal/ports"
	"github.com/google/uuid"
)

// Input for POST /v1/communities/{id}/channels (#37).
type Input struct {
	Issuer          string
	Subject         string
	CommunityID     uuid.UUID
	Name            string
	Slug            *string
	ChannelType     string
	CategoryID      *uuid.UUID
	Visibility      *string
	Topic           *string
	NSFW            bool
	SlowmodeSeconds *int
	// UserLimit caps a VOICE channel (1..25; nil = default 25).
	UserLimit *int
}

// Handler creates a channel.
type Handler struct {
	Users ports.UserResolver
	Repo  ports.CommunityRepository
	// Plans is Subscription #13 (community.channel_max). nil = hard cap only.
	Plans ports.Entitlements
}

// Handle requires MANAGE_CHANNELS.
func (h *Handler) Handle(ctx context.Context, in Input) (ports.ChannelDetail, error) {
	if in.CommunityID == uuid.Nil {
		return ports.ChannelDetail{}, apperrors.ErrInvalidInput
	}
	name := strings.TrimSpace(in.Name)
	if name == "" || utf8.RuneCountInString(name) > 100 {
		return ports.ChannelDetail{}, apperrors.ErrInvalidInput
	}
	ct := channel.ChannelType(in.ChannelType)
	if !ct.Valid() {
		return ports.ChannelDetail{}, apperrors.ErrInvalidInput
	}
	vis := channel.VisibilityInherit
	if in.Visibility != nil {
		vis = channel.Visibility(*in.Visibility)
		if !vis.Valid() {
			return ports.ChannelDetail{}, apperrors.ErrInvalidInput
		}
	}
	var slug string
	var err error
	if in.Slug != nil && strings.TrimSpace(*in.Slug) != "" {
		slug, err = channel.NormalizeSlug(*in.Slug)
	} else {
		slug, err = channel.SlugFromName(name)
	}
	if err != nil {
		return ports.ChannelDetail{}, apperrors.ErrInvalidInput
	}
	if in.SlowmodeSeconds != nil && (*in.SlowmodeSeconds < 0 || *in.SlowmodeSeconds > 21600) {
		return ports.ChannelDetail{}, apperrors.ErrInvalidInput
	}
	if in.UserLimit != nil && (ct != channel.ChannelTypeVoice || *in.UserLimit < 1 || *in.UserLimit > channel.DefaultVoiceUserLimit) {
		return ports.ChannelDetail{}, apperrors.ErrInvalidInput
	}
	var topic *string
	if in.Topic != nil {
		t := strings.TrimSpace(*in.Topic)
		if utf8.RuneCountInString(t) > 1024 {
			return ports.ChannelDetail{}, apperrors.ErrInvalidInput
		}
		if t != "" {
			topic = &t
		}
	}

	userID, err := createcategory.RequireManageChannels(ctx, h.Users, h.Repo, in.Issuer, in.Subject, in.CommunityID)
	if err != nil {
		return ports.ChannelDetail{}, err
	}
	maxChannels := 0
	if h.Plans != nil {
		e, err := h.Plans.Feature(ctx, "COMMUNITY", in.CommunityID, "community.channel_max")
		if err != nil {
			return ports.ChannelDetail{}, apperrors.ErrUnavailable
		}
		if !e.Allowed {
			return ports.ChannelDetail{}, &apperrors.QuotaError{Feature: "community.channel_max"}
		}
		if e.Limit != nil {
			maxChannels = int(*e.Limit)
		}
	}
	out, err := h.Repo.CreateChannel(ctx, ports.CreateChannelInput{
		MaxChannels: maxChannels,
		CommunityID: in.CommunityID, ChannelID: uuid.Must(uuid.NewV7()), CategoryID: in.CategoryID,
		Name: name, Slug: slug, ChannelType: string(ct), Visibility: string(vis),
		Topic: topic, NSFW: in.NSFW, SlowmodeSeconds: in.SlowmodeSeconds, UserLimit: in.UserLimit,
		ActorUserID: userID, AuditID: uuid.Must(uuid.NewV7()), OutboxID: uuid.Must(uuid.NewV7()),
		Now: time.Now().UTC(),
	})
	if err != nil {
		if maxChannels > 0 && errors.Is(err, postgres.ErrQuotaExceeded) {
			return ports.ChannelDetail{}, &apperrors.QuotaError{Feature: "community.channel_max", Limit: int64(maxChannels)}
		}
		return ports.ChannelDetail{}, createcategory.MapRepoErr(err)
	}
	return out, nil
}
