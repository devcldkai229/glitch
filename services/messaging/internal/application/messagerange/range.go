// Package messagerange serves POST /internal/v1/messages/range: one keyset
// page of a channel in seq order, for Search indexing and backfill
// (GL-ADR-029). Like batch-get it does no ACL check; the caller keeps the rows
// as a projection and re-checks permissions before showing content.
package messagerange

import (
	"context"

	"github.com/devcldkai229/glitch/services/messaging/internal/application/apperrors"
	"github.com/devcldkai229/glitch/services/messaging/internal/domain/message"
	"github.com/google/uuid"
)

const (
	// DefaultLimit and MaxLimit bound one page.
	DefaultLimit = 200
	MaxLimit     = 500
)

// Reader loads rows with afterSeq < seq (< beforeSeq when set), ascending.
type Reader interface {
	Range(ctx context.Context, channelID uuid.UUID, afterSeq int64, beforeSeq *int64, limit int) ([]message.Message, error)
	// ReactionTotals sums reactions per message; messages without any are absent.
	ReactionTotals(ctx context.Context, messageIDs []uuid.UUID) (map[uuid.UUID]int64, error)
}

// Input is one page request.
type Input struct {
	ChannelID uuid.UUID
	AfterSeq  int64
	BeforeSeq *int64
	Limit     int
	// WithReactions fills Page.Reactions (Catch-up ranks by it; Search does
	// not need it and does not pay for it).
	WithReactions bool
}

// Page is the rows plus the cursor for the next call (nil = no more rows).
type Page struct {
	Items        []message.Message
	NextAfterSeq *int64
	Reactions    map[uuid.UUID]int64
}

// Handler answers the range route.
type Handler struct {
	Repo Reader
}

// Handle validates bounds and reads one page (limit+1 rows to detect more).
func (h *Handler) Handle(ctx context.Context, in Input) (Page, error) {
	if in.ChannelID == uuid.Nil || in.AfterSeq < 0 || in.Limit < 0 || in.Limit > MaxLimit {
		return Page{}, apperrors.ErrInvalidInput
	}
	if in.BeforeSeq != nil && *in.BeforeSeq <= in.AfterSeq {
		return Page{}, apperrors.ErrInvalidInput
	}
	limit := in.Limit
	if limit == 0 {
		limit = DefaultLimit
	}
	rows, err := h.Repo.Range(ctx, in.ChannelID, in.AfterSeq, in.BeforeSeq, limit+1)
	if err != nil {
		return Page{}, err
	}
	out := Page{Items: rows}
	if len(rows) > limit {
		out.Items = rows[:limit]
		next := out.Items[limit-1].ChannelSeq
		out.NextAfterSeq = &next
	}
	if in.WithReactions && len(out.Items) > 0 {
		ids := make([]uuid.UUID, len(out.Items))
		for i, m := range out.Items {
			ids[i] = m.ID
		}
		if out.Reactions, err = h.Repo.ReactionTotals(ctx, ids); err != nil {
			return Page{}, err
		}
	}
	return out, nil
}
