// Package typing serves POST /v1/channels/{cid}/typing for 1:1 DMs
// (GL-ADR-031). Community channels announce typing over the Realtime socket;
// a DM has no channel subscription there, so the sender calls Messaging, which
// checks the participant and pushes one ephemeral event to the peer's stream.
package typing

import (
	"context"
	"errors"
	"time"

	"github.com/devcldkai229/glitch/services/messaging/internal/application/access"
	"github.com/devcldkai229/glitch/services/messaging/internal/application/apperrors"
	"github.com/devcldkai229/glitch/services/messaging/internal/application/dmaccess"
	"github.com/devcldkai229/glitch/services/messaging/internal/ports"
	"github.com/google/uuid"
)

// Window throttles one sender per conversation (the client sends every ~3s).
const Window = 2 * time.Second

// Publisher pushes the event to the other participant.
type Publisher interface {
	PublishTyping(ctx context.Context, to, from, channelID uuid.UUID) error
}

// Handler announces typing.
type Handler struct {
	Users     ports.UserResolver
	Access    *dmaccess.Checker
	Limiter   ports.RateLimiter
	Publisher Publisher
}

// Handle: participants only (anything else is 404, like an unknown channel);
// a sender who may not write (blocked, friends-only) announces nothing.
func (h *Handler) Handle(ctx context.Context, issuer, subject string, channelID uuid.UUID) error {
	if channelID == uuid.Nil {
		return apperrors.ErrInvalidInput
	}
	me, err := access.Actor(ctx, h.Users, issuer, subject)
	if err != nil {
		return err
	}
	conv, isDM, err := h.Access.Conversation(ctx, channelID)
	if err != nil {
		return err
	}
	if !isDM || !conv.Involves(me) {
		return apperrors.ErrNotFound
	}
	if h.Limiter != nil {
		if err := h.Limiter.Allow(ctx, "typing:"+me.String()+":"+channelID.String(), 1, Window); err != nil {
			if errors.Is(err, apperrors.ErrRateLimited) {
				return nil // throttled: the previous event still shows
			}
			return err
		}
	}
	reason, err := h.Access.SendReason(ctx, me, conv.Peer(me))
	if err != nil || reason != "OK" {
		return nil // best effort: never reveal the rule through typing
	}
	return h.Publisher.PublishTyping(ctx, conv.Peer(me), me, channelID)
}
