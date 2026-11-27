package sendmessage

import (
	"bytes"
	"context"
	"errors"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/devcldkai229/glitch/services/messaging/internal/adapters/outbound/postgres"
	"github.com/devcldkai229/glitch/services/messaging/internal/application/access"
	"github.com/devcldkai229/glitch/services/messaging/internal/application/apperrors"
	"github.com/devcldkai229/glitch/services/messaging/internal/application/mentions"
	"github.com/devcldkai229/glitch/services/messaging/internal/domain/asset"
	"github.com/devcldkai229/glitch/services/messaging/internal/domain/message"
	"github.com/devcldkai229/glitch/services/messaging/internal/ports"
	"github.com/google/uuid"
)

const maxBodyRunes = 4000

// Input for POST /v1/channels/{cid}/messages (#1) and POST /v1/threads/{tid}/messages (#16).
// Exactly one of ChannelID and ThreadID is set; a thread reply takes its
// channel from the thread, never from the client.
type Input struct {
	Issuer          string
	Subject         string
	ChannelID       uuid.UUID
	ThreadID        *uuid.UUID
	ClientMessageID uuid.UUID
	Body            string
	Format          string
	ReplyToID       *uuid.UUID
	AttachmentIDs   []uuid.UUID
	// StickerID sends a sticker instead of (or with) text; never with attachments.
	StickerID *uuid.UUID
}

// Result wraps the DTO and whether this was an idempotent replay.
type Result struct {
	DTO      ports.MessageDTO
	Created  bool
	Replayed bool
}

// Handler sends a durable message (plan §5.1).
type Handler struct {
	Users   ports.UserResolver
	Authz   ports.AuthzChecker
	Limiter ports.SendLimiter
	Repo    ports.MessageRepository
	// Threads is required for thread replies only.
	Threads ports.ThreadGetter
}

// Handle validates, authorizes, dedups, then commits seq+message+outbox.
func (h *Handler) Handle(ctx context.Context, in Input) (Result, error) {
	if in.ClientMessageID == uuid.Nil || (in.ChannelID == uuid.Nil) == (in.ThreadID == nil) {
		return Result{}, apperrors.ErrInvalidInput
	}
	if err := validateAttachments(in.AttachmentIDs); err != nil {
		return Result{}, err
	}
	body := strings.TrimSpace(in.Body)
	sticker := in.StickerID != nil && *in.StickerID != uuid.Nil
	if sticker && len(in.AttachmentIDs) > 0 {
		return Result{}, apperrors.ErrStickerInvalid
	}
	// A file-only or sticker-only message has no text; otherwise body is required.
	if (body == "" && len(in.AttachmentIDs) == 0 && !sticker) || utf8.RuneCountInString(body) > maxBodyRunes {
		return Result{}, apperrors.ErrInvalidInput
	}
	if !sticker {
		in.StickerID = nil
	}
	format := message.BodyFormat(strings.ToUpper(strings.TrimSpace(in.Format)))
	if format == "" {
		format = message.BodyFormatPlain
	}
	if !format.Valid() {
		return Result{}, apperrors.ErrInvalidInput
	}
	userID, _, err := h.Users.Resolve(ctx, in.Issuer, in.Subject)
	if err != nil {
		return Result{}, access.MapResolveErr(err)
	}

	var thread *ports.Thread
	need := []string{"SEND_MESSAGES"}
	if in.ThreadID != nil {
		t, err := h.thread(ctx, *in.ThreadID)
		if err != nil {
			return Result{}, err
		}
		thread, in.ChannelID = &t, t.ChannelID
		need = []string{"SEND_IN_THREADS"}
	}

	parsed := mentions.Parse(body)
	if mentions.NeedsEveryone(parsed) {
		need = append(need, "MENTION_EVERYONE")
	}
	if len(in.AttachmentIDs) > 0 {
		need = append(need, "ATTACH_FILES")
	}
	az, err := h.Authz.Check(ctx, userID, in.ChannelID, need)
	if err != nil {
		return Result{}, access.MapAuthzErr(err)
	}
	if az.DenyReason != "" {
		return Result{}, &apperrors.DMDeniedError{Reason: az.DenyReason}
	}
	if !az.Allowed || !az.Scoped() {
		return Result{}, apperrors.ErrNotFound
	}
	var direct *ports.Conversation
	if az.DirectConversationID != uuid.Nil {
		if thread != nil {
			return Result{}, apperrors.ErrNotFound // DMs have no threads
		}
		c := ports.Conversation{ID: az.DirectConversationID}
		c.UserLowID, c.UserHighID = pairOrder(userID, az.PeerUserID)
		direct = &c
		parsed = nil // no mentions in DMs
	}
	if thread != nil {
		if thread.CommunityID != az.CommunityID {
			return Result{}, apperrors.ErrNotFound
		}
		// Fail fast on LOCKED; the send pipeline re-checks atomically. A reply to
		// an ARCHIVED thread is allowed and reopens it (Discord-like).
		if thread.State == "LOCKED" {
			return Result{}, apperrors.ErrThreadClosed
		}
	}

	existing, err := h.Repo.FindByClientDedup(ctx, in.ChannelID, userID, in.ClientMessageID)
	if err == nil {
		existingBody := ""
		if existing.BodyText != nil {
			existingBody = *existing.BodyText
		}
		// The same client_message_id must carry the same content (text and sticker).
		if existingBody != body || !sameSticker(existing.StickerID, in.StickerID) {
			return Result{}, apperrors.ErrIdempotencyMismatch
		}
		dtos, err := h.Repo.Enrich(ctx, userID, []message.Message{existing})
		if err != nil {
			return Result{}, err
		}
		return Result{DTO: dtos[0], Replayed: true}, nil
	}
	if !errors.Is(err, postgres.ErrNotFound) {
		return Result{}, err
	}

	// Limits apply only to new sends (idempotent replays skip). Fail-open inside Limiter.
	if h.Limiter != nil {
		if err := h.Limiter.AllowSend(ctx, in.ChannelID, userID, az.SlowmodeSeconds); err != nil {
			return Result{}, err
		}
	}

	now := time.Now().UTC()
	msgID := uuid.Must(uuid.NewV7())
	outboxID := uuid.Must(uuid.NewV7())
	sendIn := ports.SendInput{
		MessageID: msgID, OutboxEventID: outboxID, CommunityID: az.CommunityID,
		ChannelID: in.ChannelID, AuthorUserID: userID, ClientMessageID: in.ClientMessageID,
		BodyText: body, BodyFormat: format, ReplyToID: in.ReplyToID, Mentions: parsed,
		AttachmentIDs: in.AttachmentIDs, StickerID: in.StickerID, Direct: direct, Now: now,
	}
	if thread != nil {
		tid, root := thread.ID, thread.RootMessageID
		sendIn.ThreadID, sendIn.ThreadRootID = &tid, &root
	}
	sent, err := h.Repo.Send(ctx, sendIn)
	if err != nil {
		if postgres.IsDedupConflict(err) {
			existing, err2 := h.Repo.FindByClientDedup(ctx, in.ChannelID, userID, in.ClientMessageID)
			if err2 != nil {
				return Result{}, err2
			}
			dtos, err2 := h.Repo.Enrich(ctx, userID, []message.Message{existing})
			if err2 != nil {
				return Result{}, err2
			}
			return Result{DTO: dtos[0], Replayed: true}, nil
		}
		switch {
		case errors.Is(err, ports.ErrAttachmentInvalid):
			return Result{}, apperrors.ErrAttachmentInvalid
		case errors.Is(err, ports.ErrThreadClosed):
			return Result{}, apperrors.ErrThreadClosed
		case errors.Is(err, ports.ErrReplyInvalid):
			return Result{}, apperrors.ErrReplyInvalid
		case errors.Is(err, ports.ErrStickerInvalid):
			return Result{}, apperrors.ErrStickerInvalid
		}
		return Result{}, err
	}
	dtos, err := h.Repo.Enrich(ctx, userID, []message.Message{sent})
	if err != nil {
		return Result{}, err
	}
	return Result{DTO: dtos[0], Created: true}, nil
}

// pairOrder orders two ids by bytes, the order PostgreSQL uses for uuid.
func pairOrder(a, b uuid.UUID) (uuid.UUID, uuid.UUID) {
	if bytes.Compare(a[:], b[:]) < 0 {
		return a, b
	}
	return b, a
}

func sameSticker(a, b *uuid.UUID) bool {
	if a == nil || b == nil {
		return a == nil && b == nil
	}
	return *a == *b
}

func (h *Handler) thread(ctx context.Context, id uuid.UUID) (ports.Thread, error) {
	if h.Threads == nil || id == uuid.Nil {
		return ports.Thread{}, apperrors.ErrInvalidInput
	}
	t, err := h.Threads.GetThread(ctx, id)
	if errors.Is(err, ports.ErrNotFound) {
		return ports.Thread{}, apperrors.ErrNotFound
	}
	return t, err
}

// validateAttachments caps and de-duplicates ids before any I/O; ownership,
// state and community are enforced atomically inside the send transaction.
func validateAttachments(ids []uuid.UUID) error {
	if len(ids) > asset.MaxPerMessage {
		return apperrors.ErrInvalidInput
	}
	seen := make(map[uuid.UUID]struct{}, len(ids))
	for _, id := range ids {
		if id == uuid.Nil {
			return apperrors.ErrInvalidInput
		}
		if _, dup := seen[id]; dup {
			return apperrors.ErrInvalidInput
		}
		seen[id] = struct{}{}
	}
	return nil
}
