package reaction

import (
	"context"
	"encoding/base64"
	"errors"

	"github.com/devcldkai229/glitch/services/messaging/internal/application/access"
	"github.com/devcldkai229/glitch/services/messaging/internal/application/apperrors"
	domain "github.com/devcldkai229/glitch/services/messaging/internal/domain/reaction"
	"github.com/devcldkai229/glitch/services/messaging/internal/ports"
	"github.com/google/uuid"
)

const (
	defaultReactorLimit = 50
	maxReactorLimit     = 100
)

// ReactorsInput is #11 GET …/reactions/{key}?cursor=&limit=.
type ReactorsInput struct {
	Issuer    string
	Subject   string
	ChannelID uuid.UUID
	MessageID uuid.UUID
	Key       string
	Cursor    string // opaque; from ReactorsPage.NextCursor
	Limit     int
}

// ReactorsPage lists user ids (profiles are resolved by the BFF) ordered by id.
type ReactorsPage struct {
	Key        string
	UserIDs    []uuid.UUID
	NextCursor string
}

// Reactors lists who reacted with one key. Anyone who can read the channel
// history may see it; the key is canonicalized exactly like add/remove.
type Reactors struct {
	Users ports.UserResolver
	Authz ports.AuthzChecker
	Repo  ports.ReactorReader
}

// Handle authorizes then reads one keyset page.
func (h *Reactors) Handle(ctx context.Context, in ReactorsInput) (ReactorsPage, error) {
	if in.ChannelID == uuid.Nil || in.MessageID == uuid.Nil {
		return ReactorsPage{}, apperrors.ErrInvalidInput
	}
	key, err := domain.Parse(in.Key)
	switch {
	case errors.Is(err, domain.ErrUnsupported):
		return ReactorsPage{}, apperrors.ErrUnsupported
	case err != nil:
		return ReactorsPage{}, apperrors.ErrInvalidInput
	}
	after, err := decodeReactorCursor(in.Cursor)
	if err != nil {
		return ReactorsPage{}, apperrors.ErrInvalidInput
	}
	limit := in.Limit
	if limit <= 0 {
		limit = defaultReactorLimit
	}
	if limit > maxReactorLimit {
		limit = maxReactorLimit
	}
	userID, err := access.Actor(ctx, h.Users, in.Issuer, in.Subject)
	if err != nil {
		return ReactorsPage{}, err
	}
	if _, err := access.Channel(ctx, h.Authz, userID, in.ChannelID, "VIEW_CHANNEL", "READ_HISTORY"); err != nil {
		return ReactorsPage{}, err
	}
	found, users, err := h.Repo.ListReactors(ctx, in.ChannelID, in.MessageID, key.String(), after, limit+1)
	if err != nil {
		return ReactorsPage{}, err
	}
	if !found {
		return ReactorsPage{}, apperrors.ErrNotFound
	}
	page := ReactorsPage{Key: key.String(), UserIDs: users}
	if len(users) > limit {
		page.UserIDs = users[:limit]
		last := page.UserIDs[limit-1]
		page.NextCursor = base64.RawURLEncoding.EncodeToString(last[:])
	}
	return page, nil
}

func decodeReactorCursor(s string) (uuid.UUID, error) {
	if s == "" {
		return uuid.Nil, nil
	}
	b, err := base64.RawURLEncoding.DecodeString(s)
	if err != nil {
		return uuid.Nil, err
	}
	return uuid.FromBytes(b)
}
