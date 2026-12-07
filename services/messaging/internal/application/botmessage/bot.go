// Package botmessage posts and retracts GLITCH Assistant replies (AI-3 Q&A).
//
// Only the QA service calls it, over an internal route with its own key. A bot
// message always replies to an existing, visible message of a community
// channel: the community comes from that message, never from the caller, and a
// DM can never receive one. The author is message.AssistantUserID, so the
// usual dedup on (channel, author, client_message_id) makes a retried post a
// replay, and a retract can only ever tombstone the assistant's own messages.
package botmessage

import (
	"context"
	"errors"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/devcldkai229/glitch/services/messaging/internal/application/apperrors"
	"github.com/devcldkai229/glitch/services/messaging/internal/domain/message"
	"github.com/devcldkai229/glitch/services/messaging/internal/ports"
	"github.com/google/uuid"
)

// MaxBodyRunes bounds an assistant reply (same cap as a user message).
const MaxBodyRunes = 4000

// PostInput is POST /internal/v1/bot-messages.
type PostInput struct {
	ChannelID       uuid.UUID
	ReplyToID       uuid.UUID
	ClientMessageID uuid.UUID
	Body            string
}

// Result is the stored message and whether the call was a replay.
type Result struct {
	Message  message.Message
	Replayed bool
}

// Handler posts and retracts assistant messages.
type Handler struct {
	Repo ports.MessageRepository
	Now  func() time.Time
}

func (h *Handler) now() time.Time {
	if h.Now != nil {
		return h.Now()
	}
	return time.Now().UTC()
}

// Post stores the reply (idempotent on ClientMessageID).
func (h *Handler) Post(ctx context.Context, in PostInput) (Result, error) {
	body := strings.TrimSpace(in.Body)
	if in.ChannelID == uuid.Nil || in.ReplyToID == uuid.Nil || in.ClientMessageID == uuid.Nil ||
		body == "" || utf8.RuneCountInString(body) > MaxBodyRunes {
		return Result{}, apperrors.ErrInvalidInput
	}
	bot := message.AssistantUserID
	if existing, err := h.Repo.FindByClientDedup(ctx, in.ChannelID, bot, in.ClientMessageID); err == nil {
		if existing.BodyText == nil || *existing.BodyText != body {
			return Result{}, apperrors.ErrIdempotencyMismatch
		}
		return Result{Message: existing, Replayed: true}, nil
	} else if !errors.Is(err, ports.ErrNotFound) {
		return Result{}, err
	}

	target, err := h.Repo.GetByIDInChannel(ctx, in.ChannelID, in.ReplyToID)
	if errors.Is(err, ports.ErrNotFound) {
		return Result{}, apperrors.ErrNotFound
	}
	if err != nil {
		return Result{}, err
	}
	// Community channels only, and only under a live, visible message.
	if target.CommunityID == uuid.Nil || target.Status != message.StatusActive ||
		target.ModerationState != message.ModerationVisible {
		return Result{}, apperrors.ErrNotFound
	}

	replyTo := in.ReplyToID
	sent, err := h.Repo.Send(ctx, ports.SendInput{
		MessageID: uuid.Must(uuid.NewV7()), OutboxEventID: uuid.Must(uuid.NewV7()),
		CommunityID: target.CommunityID, ChannelID: in.ChannelID, AuthorUserID: bot,
		ClientMessageID: in.ClientMessageID, BodyText: body, BodyFormat: message.BodyFormatMarkdown,
		ReplyToID: &replyTo, Kind: message.KindBot, Now: h.now(),
	})
	if err != nil {
		if errors.Is(err, ports.ErrDedupConflict) {
			existing, err2 := h.Repo.FindByClientDedup(ctx, in.ChannelID, bot, in.ClientMessageID)
			if err2 != nil {
				return Result{}, err2
			}
			return Result{Message: existing, Replayed: true}, nil
		}
		if errors.Is(err, ports.ErrReplyInvalid) {
			return Result{}, apperrors.ErrNotFound
		}
		return Result{}, err
	}
	return Result{Message: sent}, nil
}

// Retract tombstones an assistant message. Messages of anyone else are
// invisible to this path (the repository matches the author).
func (h *Handler) Retract(ctx context.Context, channelID, messageID uuid.UUID) (message.Message, error) {
	if channelID == uuid.Nil || messageID == uuid.Nil {
		return message.Message{}, apperrors.ErrInvalidInput
	}
	m, err := h.Repo.Delete(ctx, channelID, messageID, message.AssistantUserID, false, uuid.Must(uuid.NewV7()), h.now())
	if errors.Is(err, ports.ErrNotFound) {
		return message.Message{}, apperrors.ErrNotFound
	}
	if err != nil {
		return message.Message{}, err
	}
	if m.Kind != message.KindBot {
		return message.Message{}, apperrors.ErrNotFound
	}
	return m, nil
}
