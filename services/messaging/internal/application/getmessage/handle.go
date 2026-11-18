package getmessage

import (
	"context"
	"errors"

	"github.com/devcldkai229/glitch/services/messaging/internal/adapters/outbound/postgres"
	"github.com/devcldkai229/glitch/services/messaging/internal/application/access"
	"github.com/devcldkai229/glitch/services/messaging/internal/application/apperrors"
	"github.com/devcldkai229/glitch/services/messaging/internal/domain/message"
	"github.com/devcldkai229/glitch/services/messaging/internal/ports"
	"github.com/google/uuid"
)

// Input for GET /v1/channels/{cid}/messages/{mid}.
type Input struct {
	Issuer    string
	Subject   string
	ChannelID uuid.UUID
	MessageID uuid.UUID
}

// Handler loads one message with IDOR guard.
type Handler struct {
	Users ports.UserResolver
	Authz ports.AuthzChecker
	Repo  ports.MessageRepository
}

// Handle returns a single message DTO.
func (h *Handler) Handle(ctx context.Context, in Input) (ports.MessageDTO, error) {
	if in.ChannelID == uuid.Nil || in.MessageID == uuid.Nil {
		return ports.MessageDTO{}, apperrors.ErrInvalidInput
	}
	userID, _, err := h.Users.Resolve(ctx, in.Issuer, in.Subject)
	if err != nil {
		return ports.MessageDTO{}, access.MapResolveErr(err)
	}
	az, err := h.Authz.Check(ctx, userID, in.ChannelID, []string{"VIEW_CHANNEL", "READ_HISTORY"})
	if err != nil {
		return ports.MessageDTO{}, access.MapAuthzErr(err)
	}
	if !az.Allowed {
		return ports.MessageDTO{}, apperrors.ErrNotFound
	}
	m, err := h.Repo.GetByIDInChannel(ctx, in.ChannelID, in.MessageID)
	if err != nil {
		if errors.Is(err, postgres.ErrNotFound) {
			return ports.MessageDTO{}, apperrors.ErrNotFound
		}
		return ports.MessageDTO{}, err
	}
	dtos, err := h.Repo.Enrich(ctx, userID, []message.Message{m})
	if err != nil {
		return ports.MessageDTO{}, err
	}
	access.RedactModerated(ctx, h.Authz, userID, dtos)
	return dtos[0], nil
}
