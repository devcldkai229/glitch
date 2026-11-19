// Package reaction implements #9 PUT and #10 DELETE
// /v1/channels/{cid}/messages/{mid}/reactions/{key}/@me (plan §5.5).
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

const (
	// MaxDistinct is the distinct-key cap per message (plan §2).
	MaxDistinct = 20
	rateLimit   = 30
	rateWindow  = 10 * time.Second
)

// Input identifies the caller's reaction; Key is raw (bare emoji or "<kind>:<value>").
type Input struct {
	Issuer    string
	Subject   string
	ChannelID uuid.UUID
	MessageID uuid.UUID
	Key       string
}

// Result is the canonical key and, when it changed, the new tally.
type Result struct {
	Key     string
	Changed bool
	Count   int64
}

// Handler serves add and remove; both are idempotent.
type Handler struct {
	Users   ports.UserResolver
	Authz   ports.AuthzChecker
	Limiter ports.RateLimiter
	Repo    ports.ReactionRepository
	Now     func() time.Time
}

// Add requires ADD_REACTIONS (stripped by Community for muted members and archived channels).
func (h *Handler) Add(ctx context.Context, in Input) (Result, error) {
	return h.toggle(ctx, in, "ADD_REACTIONS", h.Repo.AddReaction)
}

// Remove requires only VIEW_CHANNEL: anyone who can see a message may take back their reaction.
func (h *Handler) Remove(ctx context.Context, in Input) (Result, error) {
	return h.toggle(ctx, in, "VIEW_CHANNEL", h.Repo.RemoveReaction)
}

func (h *Handler) toggle(ctx context.Context, in Input, need string,
	write func(context.Context, ports.ReactionInput) (ports.ReactionOutcome, error),
) (Result, error) {
	if in.ChannelID == uuid.Nil || in.MessageID == uuid.Nil {
		return Result{}, apperrors.ErrInvalidInput
	}
	key, err := domain.Parse(in.Key)
	switch {
	case errors.Is(err, domain.ErrUnsupported):
		return Result{}, apperrors.ErrUnsupported
	case err != nil:
		return Result{}, apperrors.ErrInvalidInput
	}
	userID, err := access.Actor(ctx, h.Users, in.Issuer, in.Subject)
	if err != nil {
		return Result{}, err
	}
	if _, err := access.Channel(ctx, h.Authz, userID, in.ChannelID, need); err != nil {
		return Result{}, err
	}
	if h.Limiter != nil {
		if err := h.Limiter.Allow(ctx, "rl:react:"+userID.String(), rateLimit, rateWindow); err != nil {
			return Result{}, err
		}
	}
	at := time.Now().UTC()
	if h.Now != nil {
		at = h.Now().UTC()
	}
	out, err := write(ctx, ports.ReactionInput{
		ReactionID: uuid.Must(uuid.NewV7()), CountID: uuid.Must(uuid.NewV7()), OutboxEventID: uuid.Must(uuid.NewV7()),
		ChannelID: in.ChannelID, MessageID: in.MessageID, UserID: userID, Key: key.String(),
		MaxDistinct: MaxDistinct, Now: at,
	})
	if err != nil {
		return Result{}, fmt.Errorf("reaction: write: %w", err)
	}
	switch {
	case !out.MessageFound:
		return Result{}, apperrors.ErrNotFound
	case out.LimitReached:
		return Result{}, apperrors.ErrReactionLimit
	}
	return Result{Key: key.String(), Changed: out.Changed, Count: out.Count}, nil
}
