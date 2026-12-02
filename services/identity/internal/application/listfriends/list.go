// Package listfriends serves GET /me/friends?status=accepted|incoming|outgoing
// with keyset pages and the other user's public profile on each row.
package listfriends

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/devcldkai229/glitch/services/identity/internal/adapters/outbound/postgres"
	"github.com/devcldkai229/glitch/services/identity/internal/domain/friendship"
	"github.com/devcldkai229/glitch/services/identity/internal/domain/userprofile"
	"github.com/devcldkai229/glitch/services/identity/internal/ports"
	"github.com/google/uuid"
)

var (
	ErrInvalidInput = errors.New("listfriends: invalid input")
	ErrNotFound     = errors.New("listfriends: not found")
	ErrForbidden    = errors.New("listfriends: forbidden")
)

const (
	defaultLimit = 50
	maxLimit     = 100
)

// Input selects one list.
type Input struct {
	Issuer, Subject string
	Status          string // accepted (default) | incoming | outgoing
	Limit           int
	Cursor          string
}

// Item is one row seen from the caller.
type Item struct {
	Friendship friendship.Friendship
	Relation   friendship.Relation
	OtherID    uuid.UUID
	User       userprofile.Profile // zero ID when the profile is gone
}

// Result is one page.
type Result struct {
	Items      []Item
	NextCursor string
}

type cursorPayload struct {
	UpdatedAt time.Time `json:"u"`
	ID        uuid.UUID `json:"i"`
}

// Handler lists.
type Handler struct {
	Profiles ports.ProfileRepository
	Friends  ports.FriendshipRepository
}

// Handle returns one page (2 index ranges + 1 batched profile read).
func (h *Handler) Handle(ctx context.Context, in Input) (Result, error) {
	if in.Issuer == "" || in.Subject == "" {
		return Result{}, ErrInvalidInput
	}
	filter := ports.FriendFilter(in.Status)
	if in.Status == "" {
		filter = ports.FriendsAccepted
	}
	if filter != ports.FriendsAccepted && filter != ports.FriendsIncoming && filter != ports.FriendsOutgoing {
		return Result{}, ErrInvalidInput
	}
	limit := in.Limit
	if limit == 0 {
		limit = defaultLimit
	}
	if limit < 1 || limit > maxLimit {
		return Result{}, ErrInvalidInput
	}
	var cursor *ports.FriendCursor
	if in.Cursor != "" {
		raw, err := base64.RawURLEncoding.DecodeString(in.Cursor)
		var c cursorPayload
		if err != nil || json.Unmarshal(raw, &c) != nil || c.ID == uuid.Nil || c.UpdatedAt.IsZero() {
			return Result{}, ErrInvalidInput
		}
		cursor = &ports.FriendCursor{UpdatedAt: c.UpdatedAt, ID: c.ID}
	}
	actor, err := h.Profiles.FindByOIDCProjected(ctx, in.Issuer, in.Subject)
	if errors.Is(err, postgres.ErrNotFound) {
		return Result{}, ErrNotFound
	}
	if err != nil {
		return Result{}, fmt.Errorf("listfriends: actor: %w", err)
	}
	if actor.Status != userprofile.UserStatusActive {
		return Result{}, ErrForbidden
	}
	rows, err := h.Friends.List(ctx, actor.ID, filter, cursor, limit)
	if err != nil {
		return Result{}, fmt.Errorf("listfriends: %w", err)
	}
	ids := make([]uuid.UUID, len(rows))
	for i, f := range rows {
		ids[i] = f.Other(actor.ID)
	}
	profiles, err := h.Profiles.FindByIDsProjected(ctx, ids)
	if err != nil {
		return Result{}, fmt.Errorf("listfriends: profiles: %w", err)
	}
	byID := make(map[uuid.UUID]userprofile.Profile, len(profiles))
	for _, p := range profiles {
		byID[p.ID] = p
	}
	out := Result{Items: make([]Item, 0, len(rows))}
	for i, f := range rows {
		out.Items = append(out.Items, Item{Friendship: f, Relation: f.RelationFor(actor.ID), OtherID: ids[i], User: byID[ids[i]]})
	}
	if len(rows) == limit {
		last := rows[len(rows)-1]
		raw, _ := json.Marshal(cursorPayload{UpdatedAt: last.UpdatedAt, ID: last.ID})
		out.NextCursor = base64.RawURLEncoding.EncodeToString(raw)
	}
	return out, nil
}

// FriendIDs is the internal read (GET /internal/users/{id}/friends): accepted
// friends of an ACTIVE user, ids only, keyset pages. Callers are services
// (Notification fans "went live" out to friends), never browsers.
func (h *Handler) FriendIDs(ctx context.Context, userID uuid.UUID, cursor string, limit int) ([]uuid.UUID, string, error) {
	if userID == uuid.Nil {
		return nil, "", ErrInvalidInput
	}
	if limit == 0 {
		limit = maxLimit
	}
	if limit < 1 || limit > maxLimit {
		return nil, "", ErrInvalidInput
	}
	var c *ports.FriendCursor
	if cursor != "" {
		raw, err := base64.RawURLEncoding.DecodeString(cursor)
		var p cursorPayload
		if err != nil || json.Unmarshal(raw, &p) != nil || p.ID == uuid.Nil || p.UpdatedAt.IsZero() {
			return nil, "", ErrInvalidInput
		}
		c = &ports.FriendCursor{UpdatedAt: p.UpdatedAt, ID: p.ID}
	}
	rows, err := h.Friends.List(ctx, userID, ports.FriendsAccepted, c, limit)
	if err != nil {
		return nil, "", fmt.Errorf("listfriends: %w", err)
	}
	ids := make([]uuid.UUID, len(rows))
	for i, f := range rows {
		ids[i] = f.Other(userID)
	}
	next := ""
	if len(rows) == limit {
		last := rows[len(rows)-1]
		raw, _ := json.Marshal(cursorPayload{UpdatedAt: last.UpdatedAt, ID: last.ID})
		next = base64.RawURLEncoding.EncodeToString(raw)
	}
	return ids, next, nil
}
