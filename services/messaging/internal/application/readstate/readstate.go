// Package readstate implements #21 PUT /v1/channels/{cid}/read and
// #22 POST /v1/read-states/query (plan §5.6).
package readstate

import (
	"context"
	"time"

	"github.com/devcldkai229/glitch/services/messaging/internal/application/access"
	"github.com/devcldkai229/glitch/services/messaging/internal/application/apperrors"
	"github.com/devcldkai229/glitch/services/messaging/internal/ports"
	"github.com/google/uuid"
)

// MaxQueryChannels caps #22 (sidebar + workspace badges).
const MaxQueryChannels = 500

var viewNeed = []string{"VIEW_CHANNEL"}

// AdvanceInput moves the caller's cursor forward to Seq.
type AdvanceInput struct {
	Issuer    string
	Subject   string
	ChannelID uuid.UUID
	Seq       int64
}

// AdvanceResult reports whether the cursor moved (an event was emitted).
type AdvanceResult struct {
	Advanced    bool
	LastReadSeq int64
}

// Advance handles #21. The client debounces (≥1s); a stale or repeated seq is a no-op.
type Advance struct {
	Users ports.UserResolver
	Authz ports.AuthzChecker
	Repo  ports.ReadStateRepository
	Now   func() time.Time
}

// Handle checks VIEW_CHANNEL, then advances in one DB statement.
func (h *Advance) Handle(ctx context.Context, in AdvanceInput) (AdvanceResult, error) {
	if in.ChannelID == uuid.Nil || in.Seq < 1 {
		return AdvanceResult{}, apperrors.ErrInvalidInput
	}
	userID, err := access.Actor(ctx, h.Users, in.Issuer, in.Subject)
	if err != nil {
		return AdvanceResult{}, err
	}
	if _, err := access.Channel(ctx, h.Authz, userID, in.ChannelID, viewNeed...); err != nil {
		return AdvanceResult{}, err
	}
	advanced, last, err := h.Repo.AdvanceReadCursor(ctx, ports.AdvanceCursorInput{
		CursorID: uuid.Must(uuid.NewV7()), OutboxEventID: uuid.Must(uuid.NewV7()),
		UserID: userID, ChannelID: in.ChannelID, Seq: in.Seq, Now: now(h.Now),
	})
	if err != nil {
		return AdvanceResult{}, err
	}
	return AdvanceResult{Advanced: advanced, LastReadSeq: last}, nil
}

// QueryInput lists channels whose badge the caller wants.
type QueryInput struct {
	Issuer     string
	Subject    string
	ChannelIDs []uuid.UUID
}

// Item is one badge row; Unread is approximate (counts thread replies and tombstones).
type Item struct {
	ChannelID      uuid.UUID
	LastSeq        int64
	LastReadSeq    int64
	Unread         int64
	LastActivityAt *time.Time
}

// Query handles #22. Channel ids come from the client, so Messaging filters them
// with Community #58: channels the caller cannot view are silently omitted
// (no last_seq / activity leak for private channels).
type Query struct {
	Users ports.UserResolver
	Authz ports.AuthzBatchChecker
	Repo  ports.ReadStateRepository
}

// Handle returns items in input order for allowed channels only.
func (h *Query) Handle(ctx context.Context, in QueryInput) ([]Item, error) {
	if len(in.ChannelIDs) == 0 || len(in.ChannelIDs) > MaxQueryChannels {
		return nil, apperrors.ErrInvalidInput
	}
	ids := make([]uuid.UUID, 0, len(in.ChannelIDs))
	seen := make(map[uuid.UUID]struct{}, len(in.ChannelIDs))
	for _, id := range in.ChannelIDs {
		if id == uuid.Nil {
			return nil, apperrors.ErrInvalidInput
		}
		if _, dup := seen[id]; !dup {
			seen[id] = struct{}{}
			ids = append(ids, id)
		}
	}
	userID, err := access.Actor(ctx, h.Users, in.Issuer, in.Subject)
	if err != nil {
		return nil, err
	}
	allowed, err := h.Authz.CheckBatch(ctx, userID, ids, viewNeed)
	if err != nil {
		return nil, access.MapAuthzErr(err)
	}
	visible := ids[:0]
	for _, id := range ids {
		if allowed[id] {
			visible = append(visible, id)
		}
	}
	states, err := h.Repo.QueryReadStates(ctx, userID, visible)
	if err != nil {
		return nil, err
	}
	out := make([]Item, len(states))
	for i, s := range states {
		out[i] = Item{
			ChannelID: s.ChannelID, LastSeq: s.LastSeq, LastReadSeq: s.LastReadSeq,
			Unread: max(0, s.LastSeq-s.LastReadSeq), LastActivityAt: s.LastActivityAt,
		}
	}
	return out, nil
}

func now(f func() time.Time) time.Time {
	if f != nil {
		return f().UTC()
	}
	return time.Now().UTC()
}
