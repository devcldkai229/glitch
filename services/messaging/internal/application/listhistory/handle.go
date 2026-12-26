package listhistory

import (
	"context"
	"fmt"
	"slices"

	"github.com/devcldkai229/glitch/libs/go/platform/coalesce"
	"github.com/devcldkai229/glitch/services/messaging/internal/application/access"
	"github.com/devcldkai229/glitch/services/messaging/internal/application/apperrors"
	"github.com/devcldkai229/glitch/services/messaging/internal/ports"
	"github.com/google/uuid"
)

const (
	maxBeforeLimit = 50
	maxAfterLimit  = 200
	maxAroundLimit = 50
	resetGap       = 1000
)

// Direction selects before_seq vs after_seq.
type Direction int

const (
	Before Direction = iota
	After
	// Around centers the page on Cursor (#4: jump to a reply, pin or search hit).
	Around
)

// Input for GET /v1/channels/{cid}/messages.
type Input struct {
	Issuer    string
	Subject   string
	ChannelID uuid.UUID
	Cursor    int64
	Limit     int
	Dir       Direction
}

// Handler lists history / backfill (plan §5.2).
type Handler struct {
	Users ports.UserResolver
	Authz ports.AuthzChecker
	Repo  ports.MessageRepository
	// Around serves around_seq; nil makes it unavailable.
	Around ports.AroundReader

	pages coalesce.Group[[]ports.MessageDTO]
}

// before pages the timeline. Everyone who opens a channel at the same moment
// (an announcement, a raid) asks for the same page, so the page is read once
// for all of them and only the viewer's own reactions are read per caller.
// The caller has already been authorized; redaction happens afterwards on
// this caller's copy.
func (h *Handler) before(ctx context.Context, viewer, channel uuid.UUID, cursor int64, limit int) ([]ports.MessageDTO, error) {
	key := fmt.Sprintf("%s|%d|%d", channel, cursor, limit)
	shared, err := h.pages.Do(ctx, key, func(ctx context.Context) ([]ports.MessageDTO, error) {
		raw, err := h.Repo.ListBefore(ctx, channel, cursor, limit)
		if err != nil {
			return nil, err
		}
		return h.Repo.Enrich(ctx, uuid.Nil, raw)
	})
	if err != nil {
		return nil, err
	}
	msgs := slices.Clone(shared)
	var reacted []uuid.UUID
	for _, m := range msgs {
		if len(m.Reactions) > 0 {
			reacted = append(reacted, m.ID)
		}
	}
	if len(reacted) == 0 {
		return msgs, nil
	}
	mine, err := h.Repo.MyReactions(ctx, viewer, reacted)
	if err != nil {
		return nil, err
	}
	for i := range msgs {
		own := mine[msgs[i].ID]
		if len(own) == 0 {
			continue
		}
		rs := slices.Clone(msgs[i].Reactions)
		for j := range rs {
			rs[j].Me = slices.Contains(own, rs[j].Emoji)
		}
		msgs[i].Reactions = rs
	}
	return msgs, nil
}

// Handle authorizes VIEW+READ then pages on uq_messages_channel_seq.
func (h *Handler) Handle(ctx context.Context, in Input) (ports.HistoryPage, error) {
	if in.ChannelID == uuid.Nil || in.Cursor < 0 {
		return ports.HistoryPage{}, apperrors.ErrInvalidInput
	}
	userID, _, err := h.Users.Resolve(ctx, in.Issuer, in.Subject)
	if err != nil {
		return ports.HistoryPage{}, access.MapResolveErr(err)
	}
	az, err := h.Authz.Check(ctx, userID, in.ChannelID, []string{"VIEW_CHANNEL", "READ_HISTORY"})
	if err != nil {
		return ports.HistoryPage{}, access.MapAuthzErr(err)
	}
	if !az.Allowed {
		return ports.HistoryPage{}, apperrors.ErrNotFound
	}

	limit := in.Limit
	var msgs []ports.MessageDTO
	reset := false
	switch in.Dir {
	case Before:
		if limit <= 0 || limit > maxBeforeLimit {
			limit = maxBeforeLimit
		}
		if msgs, err = h.before(ctx, userID, in.ChannelID, in.Cursor, limit); err != nil {
			return ports.HistoryPage{}, err
		}
	case After:
		if limit <= 0 || limit > maxAfterLimit {
			limit = maxAfterLimit
		}
		last, err := h.Repo.LastSeq(ctx, in.ChannelID)
		if err != nil {
			return ports.HistoryPage{}, err
		}
		if last-in.Cursor > resetGap {
			return ports.HistoryPage{Items: []ports.MessageDTO{}, Reset: true}, nil
		}
		raw, err := h.Repo.ListAfter(ctx, in.ChannelID, in.Cursor, limit)
		if err != nil {
			return ports.HistoryPage{}, err
		}
		msgs, err = h.Repo.Enrich(ctx, userID, raw)
		if err != nil {
			return ports.HistoryPage{}, err
		}
	case Around:
		if h.Around == nil {
			return ports.HistoryPage{}, apperrors.ErrUnavailable
		}
		if limit <= 0 || limit > maxAroundLimit {
			limit = maxAroundLimit
		}
		// The anchor counts on the older side: limit 50 → anchor + 24 older + 25 newer.
		older := (limit + 1) / 2
		page, err := h.Around.ListAround(ctx, in.ChannelID, in.Cursor, older, limit-older)
		if err != nil {
			return ports.HistoryPage{}, err
		}
		if msgs, err = h.Repo.Enrich(ctx, userID, page.Messages); err != nil {
			return ports.HistoryPage{}, err
		}
		access.RedactModerated(ctx, h.Authz, userID, msgs)
		if msgs == nil {
			msgs = []ports.MessageDTO{}
		}
		return ports.HistoryPage{Items: msgs, HasMoreBefore: page.HasMoreBefore, HasMoreAfter: page.HasMoreAfter}, nil
	default:
		return ports.HistoryPage{}, apperrors.ErrInvalidInput
	}
	access.RedactModerated(ctx, h.Authz, userID, msgs)
	if msgs == nil {
		msgs = []ports.MessageDTO{}
	}
	return ports.HistoryPage{Items: msgs, Reset: reset}, nil
}
