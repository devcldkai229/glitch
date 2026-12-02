// Package pin serves #18–#20: pin, unpin and list pinned messages of a channel.
package pin

import (
	"context"
	"time"

	"github.com/devcldkai229/glitch/services/messaging/internal/application/access"
	"github.com/devcldkai229/glitch/services/messaging/internal/application/apperrors"
	"github.com/devcldkai229/glitch/services/messaging/internal/domain/message"
	"github.com/devcldkai229/glitch/services/messaging/internal/ports"
	"github.com/google/uuid"
)

// MaxPerChannel is the pin cap (plan §2), enforced exactly in SQL.
const MaxPerChannel = 50

// Input targets one message of a channel.
type Input struct {
	Issuer    string
	Subject   string
	ChannelID uuid.UUID
	MessageID uuid.UUID
}

// Item is one pinned message for #20.
type Item struct {
	Message  ports.MessageDTO
	PinnedAt time.Time
	PinnedBy uuid.UUID
}

// Handler pins and unpins (MANAGE_MESSAGES) and lists pins (READ_HISTORY).
type Handler struct {
	Users    ports.UserResolver
	Authz    ports.AuthzChecker
	Pins     ports.PinRepository
	Messages ports.MessageRepository
	Now      func() time.Time
}

func (h *Handler) now() time.Time {
	if h.Now != nil {
		return h.Now()
	}
	return time.Now().UTC()
}

// Pin is idempotent: pinning a pinned message is a no-op (changed=false).
func (h *Handler) Pin(ctx context.Context, in Input) (changed bool, err error) {
	pin, err := h.prepare(ctx, in)
	if err != nil {
		return false, err
	}
	out, err := h.Pins.Pin(ctx, pin)
	if err != nil {
		return false, err
	}
	switch {
	case !out.MessageFound:
		return false, apperrors.ErrNotFound
	case out.LimitReached:
		return false, apperrors.ErrPinLimit
	}
	return out.Changed, nil
}

// Unpin is idempotent: unpinning a message that is not pinned succeeds.
func (h *Handler) Unpin(ctx context.Context, in Input) error {
	pin, err := h.prepare(ctx, in)
	if err != nil {
		return err
	}
	_, err = h.Pins.Unpin(ctx, pin)
	return err
}

func (h *Handler) prepare(ctx context.Context, in Input) (ports.PinInput, error) {
	if in.ChannelID == uuid.Nil || in.MessageID == uuid.Nil {
		return ports.PinInput{}, apperrors.ErrInvalidInput
	}
	userID, err := access.Actor(ctx, h.Users, in.Issuer, in.Subject)
	if err != nil {
		return ports.PinInput{}, err
	}
	// In a 1:1 DM both participants may pin (GL-ADR-031); a community channel
	// needs MANAGE_MESSAGES.
	az, err := access.Channel(ctx, h.Authz, userID, in.ChannelID, "VIEW_CHANNEL")
	if err != nil {
		return ports.PinInput{}, err
	}
	if az.DirectConversationID == uuid.Nil {
		if _, err := access.Channel(ctx, h.Authz, userID, in.ChannelID, "VIEW_CHANNEL", "MANAGE_MESSAGES"); err != nil {
			return ports.PinInput{}, err
		}
	}
	return ports.PinInput{
		PinID: uuid.Must(uuid.NewV7()), OutboxEventID: uuid.Must(uuid.NewV7()),
		ChannelID: in.ChannelID, MessageID: in.MessageID, UserID: userID,
		Max: MaxPerChannel, Now: h.now(),
	}, nil
}

// ListInput is #20.
type ListInput struct {
	Issuer    string
	Subject   string
	ChannelID uuid.UUID
}

// List returns every pin of the channel, newest first (≤ 50, no paging).
func (h *Handler) List(ctx context.Context, in ListInput) ([]Item, error) {
	if in.ChannelID == uuid.Nil {
		return nil, apperrors.ErrInvalidInput
	}
	userID, err := access.Actor(ctx, h.Users, in.Issuer, in.Subject)
	if err != nil {
		return nil, err
	}
	if _, err := access.Channel(ctx, h.Authz, userID, in.ChannelID, "VIEW_CHANNEL", "READ_HISTORY"); err != nil {
		return nil, err
	}
	pins, err := h.Pins.ListPins(ctx, in.ChannelID, MaxPerChannel)
	if err != nil {
		return nil, err
	}
	msgs := make([]message.Message, len(pins))
	for i, p := range pins {
		msgs[i] = p.Message
	}
	dtos, err := h.Messages.Enrich(ctx, userID, msgs)
	if err != nil {
		return nil, err
	}
	access.RedactModerated(ctx, h.Authz, userID, dtos)
	out := make([]Item, len(pins))
	for i, p := range pins {
		out[i] = Item{Message: dtos[i], PinnedAt: p.PinnedAt, PinnedBy: p.PinnedBy}
	}
	return out, nil
}
