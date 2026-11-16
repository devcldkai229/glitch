package sendmessage

import (
	"context"
	"errors"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/devcldkai229/glitch/services/messaging/internal/adapters/outbound/communityclient"
	"github.com/devcldkai229/glitch/services/messaging/internal/adapters/outbound/identityclient"
	"github.com/devcldkai229/glitch/services/messaging/internal/adapters/outbound/postgres"
	"github.com/devcldkai229/glitch/services/messaging/internal/application/apperrors"
	"github.com/devcldkai229/glitch/services/messaging/internal/application/mentions"
	"github.com/devcldkai229/glitch/services/messaging/internal/domain/message"
	"github.com/devcldkai229/glitch/services/messaging/internal/ports"
	"github.com/google/uuid"
)

const maxBodyRunes = 4000

// Input for POST /v1/channels/{cid}/messages.
type Input struct {
	Issuer          string
	Subject         string
	ChannelID       uuid.UUID
	ClientMessageID uuid.UUID
	Body            string
	Format          string
	ReplyToID       *uuid.UUID
	AttachmentIDs   []uuid.UUID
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
}

// Handle validates, authorizes, dedups, then commits seq+message+outbox.
func (h *Handler) Handle(ctx context.Context, in Input) (Result, error) {
	if in.ChannelID == uuid.Nil || in.ClientMessageID == uuid.Nil {
		return Result{}, apperrors.ErrInvalidInput
	}
	body := strings.TrimSpace(in.Body)
	if body == "" || utf8.RuneCountInString(body) > maxBodyRunes {
		return Result{}, apperrors.ErrInvalidInput
	}
	format := message.BodyFormat(strings.ToUpper(strings.TrimSpace(in.Format)))
	if format == "" {
		format = message.BodyFormatPlain
	}
	if !format.Valid() {
		return Result{}, apperrors.ErrInvalidInput
	}
	if len(in.AttachmentIDs) > 0 {
		return Result{}, apperrors.ErrAttachmentsUnsupported
	}

	userID, _, err := h.Users.Resolve(ctx, in.Issuer, in.Subject)
	if err != nil {
		return Result{}, mapResolveErr(err)
	}

	parsed := mentions.Parse(body)
	need := []string{"SEND_MESSAGES"}
	if mentions.NeedsEveryone(parsed) {
		need = append(need, "MENTION_EVERYONE")
	}
	az, err := h.Authz.Check(ctx, userID, in.ChannelID, need)
	if err != nil {
		return Result{}, mapAuthzErr(err)
	}
	if !az.Allowed || az.CommunityID == uuid.Nil {
		return Result{}, apperrors.ErrNotFound
	}

	existing, err := h.Repo.FindByClientDedup(ctx, in.ChannelID, userID, in.ClientMessageID)
	if err == nil {
		existingBody := ""
		if existing.BodyText != nil {
			existingBody = *existing.BodyText
		}
		if existingBody != body {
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
	sent, err := h.Repo.Send(ctx, ports.SendInput{
		MessageID: msgID, OutboxEventID: outboxID, CommunityID: az.CommunityID,
		ChannelID: in.ChannelID, AuthorUserID: userID, ClientMessageID: in.ClientMessageID,
		BodyText: body, BodyFormat: format, ReplyToID: in.ReplyToID, Mentions: parsed, Now: now,
	})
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
		return Result{}, err
	}
	dtos, err := h.Repo.Enrich(ctx, userID, []message.Message{sent})
	if err != nil {
		return Result{}, err
	}
	return Result{DTO: dtos[0], Created: true}, nil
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
