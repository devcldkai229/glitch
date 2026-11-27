package editmessage

import (
	"context"
	"errors"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/devcldkai229/glitch/services/messaging/internal/adapters/outbound/postgres"
	"github.com/devcldkai229/glitch/services/messaging/internal/application/access"
	"github.com/devcldkai229/glitch/services/messaging/internal/application/apperrors"
	"github.com/devcldkai229/glitch/services/messaging/internal/domain/message"
	"github.com/devcldkai229/glitch/services/messaging/internal/ports"
	"github.com/google/uuid"
)

const maxBodyRunes = 4000

// Input for PATCH /v1/channels/{cid}/messages/{mid}.
type Input struct {
	Issuer          string
	Subject         string
	ChannelID       uuid.UUID
	MessageID       uuid.UUID
	Body            string
	ExpectedVersion int64
}

// Handler edits own message with If-Match (plan §5.4).
type Handler struct {
	Users ports.UserResolver
	Authz ports.AuthzChecker
	Repo  ports.MessageRepository
}

// Handle authorizes SEND_MESSAGES then OCC-edits.
func (h *Handler) Handle(ctx context.Context, in Input) (ports.MessageDTO, error) {
	if in.ChannelID == uuid.Nil || in.MessageID == uuid.Nil || in.ExpectedVersion < 1 {
		return ports.MessageDTO{}, apperrors.ErrInvalidInput
	}
	body := strings.TrimSpace(in.Body)
	if body == "" || utf8.RuneCountInString(body) > maxBodyRunes {
		return ports.MessageDTO{}, apperrors.ErrInvalidInput
	}
	userID, _, err := h.Users.Resolve(ctx, in.Issuer, in.Subject)
	if err != nil {
		return ports.MessageDTO{}, access.MapResolveErr(err)
	}
	az, err := h.Authz.Check(ctx, userID, in.ChannelID, []string{"SEND_MESSAGES"})
	if err != nil {
		return ports.MessageDTO{}, access.MapAuthzErr(err)
	}
	if !az.Allowed {
		return ports.MessageDTO{}, apperrors.ErrNotFound
	}
	// Sticker messages have no text to edit (the SQL guard enforces it too).
	if cur, err := h.Repo.GetByIDInChannel(ctx, in.ChannelID, in.MessageID); err == nil && cur.StickerID != nil {
		return ports.MessageDTO{}, apperrors.ErrNotEditable
	}
	now := time.Now().UTC()
	edited, err := h.Repo.Edit(ctx, in.ChannelID, in.MessageID, userID, body, in.ExpectedVersion,
		uuid.Must(uuid.NewV7()), uuid.Must(uuid.NewV7()), now)
	if err != nil {
		switch {
		case errors.Is(err, postgres.ErrNotFound):
			return ports.MessageDTO{}, apperrors.ErrNotFound
		case errors.Is(err, postgres.ErrVersionConflict):
			return ports.MessageDTO{}, apperrors.ErrVersionConflict
		default:
			return ports.MessageDTO{}, err
		}
	}
	dtos, err := h.Repo.Enrich(ctx, userID, []message.Message{edited})
	if err != nil {
		return ports.MessageDTO{}, err
	}
	return dtos[0], nil
}
