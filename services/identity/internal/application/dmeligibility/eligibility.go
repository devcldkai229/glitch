// Package dmeligibility serves POST /internal/users/dm-eligibility: Messaging
// asks whether sender may write a DM to recipient (GL-ADR-031). Identity owns
// every input (account status, blocks, allow_dm, friendships), so the rule
// lives here and Messaging never caches a stale piece of it.
package dmeligibility

import (
	"context"
	"errors"
	"fmt"

	"github.com/devcldkai229/glitch/services/identity/internal/domain/friendship"
	"github.com/devcldkai229/glitch/services/identity/internal/ports"
	"github.com/google/uuid"
)

var ErrInvalidInput = errors.New("dmeligibility: invalid input")

// Handler evaluates the rule.
type Handler struct {
	Friends ports.FriendshipRepository
}

// Result carries the decision and the friendship flag (the DM header shows it).
type Result struct {
	Reason  friendship.DMReason
	Friends bool
}

// Handle reads the facts in one round trip and applies friendship.DMRule.
func (h *Handler) Handle(ctx context.Context, sender, recipient uuid.UUID) (Result, error) {
	if sender == uuid.Nil || recipient == uuid.Nil || sender == recipient {
		return Result{}, ErrInvalidInput
	}
	facts, err := h.Friends.DMFacts(ctx, sender, recipient)
	if err != nil {
		return Result{}, fmt.Errorf("dmeligibility: %w", err)
	}
	return Result{Reason: friendship.DMRule(facts), Friends: facts.Friends}, nil
}
