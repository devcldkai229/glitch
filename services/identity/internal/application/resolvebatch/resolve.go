package resolvebatch

import (
	"context"
	"errors"

	"github.com/devcldkai229/glitch/services/identity/internal/domain/userprofile"
	"github.com/devcldkai229/glitch/services/identity/internal/ports"
	"github.com/google/uuid"
)

var (
	ErrInvalidInput = errors.New("resolvebatch: invalid input")
)

const maxBatch = 100

// Item is one ordered resolve result.
type Item struct {
	ID                uuid.UUID
	Found             bool
	Handle            string
	DisplayName       string
	AvatarKind        string
	AvatarStyle       *string
	AvatarSeed        *string
	AvatarObjectKey   *string
	Status            string
	ProfileVisibility string
}

// Handler resolves a bounded batch of user IDs for internal callers.
type Handler struct {
	Profiles ports.ProfileRepository
}

// Handle returns public projections in first-seen input order.
func (h *Handler) Handle(ctx context.Context, ids []uuid.UUID) ([]Item, error) {
	if len(ids) == 0 {
		return nil, ErrInvalidInput
	}
	if len(ids) > maxBatch {
		return nil, ErrInvalidInput
	}

	order := make([]uuid.UUID, 0, len(ids))
	seen := make(map[uuid.UUID]struct{}, len(ids))
	unique := make([]uuid.UUID, 0, len(ids))
	for _, id := range ids {
		if id == uuid.Nil {
			return nil, ErrInvalidInput
		}
		order = append(order, id)
		if _, ok := seen[id]; ok {
			continue
		}
		seen[id] = struct{}{}
		unique = append(unique, id)
	}

	rows, err := h.Profiles.FindByIDsInternal(ctx, unique)
	if err != nil {
		return nil, err
	}
	byID := make(map[uuid.UUID]userprofile.Profile, len(rows))
	for _, p := range rows {
		byID[p.ID] = p
	}

	out := make([]Item, 0, len(order))
	for _, id := range order {
		p, ok := byID[id]
		if !ok {
			out = append(out, Item{ID: id, Found: false})
			continue
		}
		kind := string(p.AvatarKind)
		if kind == "" {
			kind = string(userprofile.AvatarKindNone)
		}
		out = append(out, Item{
			ID:                p.ID,
			Found:             true,
			Handle:            p.Handle,
			DisplayName:       p.DisplayName,
			AvatarKind:        kind,
			AvatarStyle:       p.AvatarStyle,
			AvatarSeed:        p.AvatarSeed,
			AvatarObjectKey:   p.AvatarObjectKey,
			Status:            string(p.Status),
			ProfileVisibility: string(p.ProfileVisibility),
		})
	}
	return out, nil
}
