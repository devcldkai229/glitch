package listhistory

import (
	"context"
	"errors"

	"github.com/devcldkai229/glitch/services/messaging/internal/adapters/outbound/communityclient"
	"github.com/devcldkai229/glitch/services/messaging/internal/adapters/outbound/identityclient"
	"github.com/devcldkai229/glitch/services/messaging/internal/application/apperrors"
	"github.com/devcldkai229/glitch/services/messaging/internal/ports"
	"github.com/google/uuid"
)

const (
	maxBeforeLimit = 50
	maxAfterLimit  = 200
	resetGap       = 1000
)

// Direction selects before_seq vs after_seq.
type Direction int

const (
	Before Direction = iota
	After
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
}

// Handle authorizes VIEW+READ then pages on uq_messages_channel_seq.
func (h *Handler) Handle(ctx context.Context, in Input) (ports.HistoryPage, error) {
	if in.ChannelID == uuid.Nil || in.Cursor < 0 {
		return ports.HistoryPage{}, apperrors.ErrInvalidInput
	}
	userID, _, err := h.Users.Resolve(ctx, in.Issuer, in.Subject)
	if err != nil {
		return ports.HistoryPage{}, mapResolveErr(err)
	}
	az, err := h.Authz.Check(ctx, userID, in.ChannelID, []string{"VIEW_CHANNEL", "READ_HISTORY"})
	if err != nil {
		return ports.HistoryPage{}, mapAuthzErr(err)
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
		raw, err := h.Repo.ListBefore(ctx, in.ChannelID, in.Cursor, limit)
		if err != nil {
			return ports.HistoryPage{}, err
		}
		msgs, err = h.Repo.Enrich(ctx, userID, raw)
		if err != nil {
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
	default:
		return ports.HistoryPage{}, apperrors.ErrInvalidInput
	}
	if msgs == nil {
		msgs = []ports.MessageDTO{}
	}
	return ports.HistoryPage{Items: msgs, Reset: reset}, nil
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

func mapAuthzErr(err error) error {
	if errors.Is(err, communityclient.ErrUnavailable) {
		return apperrors.ErrUnavailable
	}
	return err
}
