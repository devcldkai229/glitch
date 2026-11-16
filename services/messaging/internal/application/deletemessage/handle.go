package deletemessage

import (
	"context"
	"errors"
	"time"

	"github.com/devcldkai229/glitch/services/messaging/internal/adapters/outbound/communityclient"
	"github.com/devcldkai229/glitch/services/messaging/internal/adapters/outbound/identityclient"
	"github.com/devcldkai229/glitch/services/messaging/internal/adapters/outbound/postgres"
	"github.com/devcldkai229/glitch/services/messaging/internal/application/apperrors"
	"github.com/devcldkai229/glitch/services/messaging/internal/domain/message"
	"github.com/devcldkai229/glitch/services/messaging/internal/ports"
	"github.com/google/uuid"
)

// Input for DELETE /v1/channels/{cid}/messages/{mid}.
type Input struct {
	Issuer    string
	Subject   string
	ChannelID uuid.UUID
	MessageID uuid.UUID
}

// Handler tombstones a message (author or MANAGE_MESSAGES).
type Handler struct {
	Users ports.UserResolver
	Authz ports.AuthzChecker
	Repo  ports.MessageRepository
}

// Handle deletes as author, or as moderator when MANAGE_MESSAGES is held.
func (h *Handler) Handle(ctx context.Context, in Input) (ports.MessageDTO, error) {
	if in.ChannelID == uuid.Nil || in.MessageID == uuid.Nil {
		return ports.MessageDTO{}, apperrors.ErrInvalidInput
	}
	userID, _, err := h.Users.Resolve(ctx, in.Issuer, in.Subject)
	if err != nil {
		return ports.MessageDTO{}, mapResolveErr(err)
	}

	// Probe manage first; author path does not require MANAGE_MESSAGES.
	manage, err := h.Authz.Check(ctx, userID, in.ChannelID, []string{"MANAGE_MESSAGES"})
	if err != nil {
		return ports.MessageDTO{}, mapAuthzErr(err)
	}
	asMod := manage.Allowed

	if !asMod {
		view, err := h.Authz.Check(ctx, userID, in.ChannelID, []string{"VIEW_CHANNEL"})
		if err != nil {
			return ports.MessageDTO{}, mapAuthzErr(err)
		}
		if !view.Allowed {
			return ports.MessageDTO{}, apperrors.ErrNotFound
		}
	}

	now := time.Now().UTC()
	deleted, err := h.Repo.Delete(ctx, in.ChannelID, in.MessageID, userID, asMod, uuid.Must(uuid.NewV7()), now)
	if err != nil {
		if errors.Is(err, postgres.ErrNotFound) {
			return ports.MessageDTO{}, apperrors.ErrNotFound
		}
		return ports.MessageDTO{}, err
	}
	dtos, err := h.Repo.Enrich(ctx, userID, []message.Message{deleted})
	if err != nil {
		return ports.MessageDTO{}, err
	}
	return dtos[0], nil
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
