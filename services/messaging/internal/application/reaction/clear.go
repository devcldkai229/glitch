package reaction

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/devcldkai229/glitch/services/messaging/internal/application/access"
	"github.com/devcldkai229/glitch/services/messaging/internal/application/apperrors"
	domain "github.com/devcldkai229/glitch/services/messaging/internal/domain/reaction"
	"github.com/devcldkai229/glitch/services/messaging/internal/ports"
	"github.com/google/uuid"
)

// ReactionClearer is the #12 store.
type ReactionClearer interface {
	ClearReaction(ctx context.Context, in ports.ClearReactionInput) (found bool, cleared int64, err error)
}

// Clear serves #12 DELETE /v1/channels/{cid}/messages/{mid}/reactions/{key}:
// a moderator removes every reaction of one key. Idempotent (nothing left → 204).
type Clear struct {
	Users ports.UserResolver
	Authz ports.AuthzChecker
	Repo  ReactionClearer
	Now   func() time.Time
}

// ClearResult reports the canonical key and how many reactions were removed.
type ClearResult struct {
	Key     string
	Cleared int64
}

// Handle requires MANAGE_MESSAGES on the channel.
func (h *Clear) Handle(ctx context.Context, in Input) (ClearResult, error) {
	if in.ChannelID == uuid.Nil || in.MessageID == uuid.Nil {
		return ClearResult{}, apperrors.ErrInvalidInput
	}
	key, err := domain.Parse(in.Key)
	switch {
	case errors.Is(err, domain.ErrUnsupported):
		return ClearResult{}, apperrors.ErrUnsupported
	case err != nil:
		return ClearResult{}, apperrors.ErrInvalidInput
	}
	userID, err := access.Actor(ctx, h.Users, in.Issuer, in.Subject)
	if err != nil {
		return ClearResult{}, err
	}
	if _, err := access.Channel(ctx, h.Authz, userID, in.ChannelID, "VIEW_CHANNEL", "MANAGE_MESSAGES"); err != nil {
		return ClearResult{}, err
	}
	at := time.Now().UTC()
	if h.Now != nil {
		at = h.Now().UTC()
	}
	found, cleared, err := h.Repo.ClearReaction(ctx, ports.ClearReactionInput{
		OutboxEventID: uuid.Must(uuid.NewV7()), ChannelID: in.ChannelID, MessageID: in.MessageID,
		ActorID: userID, Key: key.String(), Now: at,
	})
	if err != nil {
		return ClearResult{}, fmt.Errorf("reaction: clear: %w", err)
	}
	if !found {
		return ClearResult{}, apperrors.ErrNotFound
	}
	return ClearResult{Key: key.String(), Cleared: cleared}, nil
}
