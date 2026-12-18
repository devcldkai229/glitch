package listblocks

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"time"

	"github.com/devcldkai229/glitch/services/identity/internal/adapters/outbound/postgres"
	"github.com/devcldkai229/glitch/services/identity/internal/domain/userprofile"
	"github.com/devcldkai229/glitch/services/identity/internal/ports"
	"github.com/google/uuid"
)

var (
	ErrNotFound     = errors.New("listblocks: not found")
	ErrForbidden    = errors.New("listblocks: forbidden")
	ErrInvalidInput = errors.New("listblocks: invalid input")
)

const (
	defaultLimit = 20
	maxLimit     = 50
)

// Input lists the caller's active blocks with keyset pagination.
type Input struct {
	Issuer  string
	Subject string
	Limit   int
	Cursor  string // opaque base64 JSON of {created_at, id}
}

// Item is one list row with optional public profile fields.
type Item struct {
	Block       userprofile.Block
	Handle      string
	DisplayName string
	// Avatar as the profile has it (kind empty: no profile row).
	AvatarKind      userprofile.AvatarKind
	AvatarSeed      *string
	AvatarObjectKey *string
}

// Result is a page of blocks.
type Result struct {
	Items      []Item
	NextCursor string
}

type cursorPayload struct {
	CreatedAt time.Time `json:"created_at"`
	ID        uuid.UUID `json:"id"`
}

// Handler lists blocks for the authenticated principal.
type Handler struct {
	Profiles ports.ProfileRepository
	Blocks   ports.BlockRepository
}

// Handle returns active blocks for the caller.
func (h *Handler) Handle(ctx context.Context, in Input) (Result, error) {
	if in.Issuer == "" || in.Subject == "" {
		return Result{}, ErrInvalidInput
	}
	limit := in.Limit
	if limit <= 0 {
		limit = defaultLimit
	}
	if limit > maxLimit {
		return Result{}, ErrInvalidInput
	}

	caller, err := h.Profiles.FindByOIDCProjected(ctx, in.Issuer, in.Subject)
	if err != nil {
		if errors.Is(err, postgres.ErrNotFound) {
			return Result{}, ErrNotFound
		}
		return Result{}, err
	}
	if caller.Status != userprofile.UserStatusActive {
		return Result{}, ErrForbidden
	}

	var cursor *ports.BlockListCursor
	if in.Cursor != "" {
		raw, err := base64.RawURLEncoding.DecodeString(in.Cursor)
		if err != nil {
			return Result{}, ErrInvalidInput
		}
		var c cursorPayload
		if err := json.Unmarshal(raw, &c); err != nil || c.ID == uuid.Nil || c.CreatedAt.IsZero() {
			return Result{}, ErrInvalidInput
		}
		cursor = &ports.BlockListCursor{CreatedAt: c.CreatedAt.UTC(), ID: c.ID}
	}

	blocks, err := h.Blocks.ListByBlocker(ctx, caller.ID, cursor, limit)
	if err != nil {
		return Result{}, err
	}

	ids := make([]uuid.UUID, 0, len(blocks))
	for _, b := range blocks {
		ids = append(ids, b.BlockedUserID)
	}
	profiles, err := h.Profiles.FindByIDsProjected(ctx, ids)
	if err != nil {
		return Result{}, err
	}
	byID := make(map[uuid.UUID]userprofile.Profile, len(profiles))
	for _, p := range profiles {
		byID[p.ID] = p
	}

	items := make([]Item, 0, len(blocks))
	for _, b := range blocks {
		it := Item{Block: b}
		if p, ok := byID[b.BlockedUserID]; ok {
			it.Handle = p.Handle
			it.DisplayName = p.DisplayName
			it.AvatarKind, it.AvatarSeed, it.AvatarObjectKey = p.AvatarKind, p.AvatarSeed, p.AvatarObjectKey
		}
		items = append(items, it)
	}

	var next string
	if len(blocks) == limit {
		last := blocks[len(blocks)-1]
		raw, err := json.Marshal(cursorPayload{CreatedAt: last.CreatedAt.UTC(), ID: last.ID})
		if err != nil {
			return Result{}, err
		}
		next = base64.RawURLEncoding.EncodeToString(raw)
	}
	return Result{Items: items, NextCursor: next}, nil
}
