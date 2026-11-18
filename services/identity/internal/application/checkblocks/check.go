// Package checkblocks serves POST /internal/users/blocks/check: which of a set
// of users have blocked an actor, and which the actor has blocked. Callers
// (Notification mention fan-out) drop recipients by the directional rule in
// BLOCKS.md: a blocker is never notified about the blocked user.
package checkblocks

import (
	"context"
	"errors"
	"fmt"

	"github.com/google/uuid"
)

var ErrInvalidInput = errors.New("checkblocks: invalid input")

// MaxUsers matches Community #64 (Notification fan-out cap).
const MaxUsers = 500

// Relations is the store (identity.user_blocks).
type Relations interface {
	BlockRelations(ctx context.Context, actor uuid.UUID, others []uuid.UUID) (blockedBy, blocking []uuid.UUID, err error)
}

// Result lists ids from the input set only.
type Result struct {
	BlockedBy []uuid.UUID // have an active block on the actor
	Blocking  []uuid.UUID // the actor has an active block on them
}

// Handler answers the check.
type Handler struct {
	Blocks Relations
}

// Handle validates and queries; the actor itself is ignored in UserIDs.
func (h *Handler) Handle(ctx context.Context, actor uuid.UUID, userIDs []uuid.UUID) (Result, error) {
	if actor == uuid.Nil || len(userIDs) == 0 || len(userIDs) > MaxUsers {
		return Result{}, ErrInvalidInput
	}
	seen := make(map[uuid.UUID]struct{}, len(userIDs))
	others := make([]uuid.UUID, 0, len(userIDs))
	for _, id := range userIDs {
		if id == uuid.Nil {
			return Result{}, ErrInvalidInput
		}
		if _, dup := seen[id]; dup || id == actor {
			continue
		}
		seen[id] = struct{}{}
		others = append(others, id)
	}
	by, blocking, err := h.Blocks.BlockRelations(ctx, actor, others)
	if err != nil {
		return Result{}, fmt.Errorf("checkblocks: %w", err)
	}
	if by == nil {
		by = []uuid.UUID{}
	}
	if blocking == nil {
		blocking = []uuid.UUID{}
	}
	return Result{BlockedBy: by, Blocking: blocking}, nil
}
