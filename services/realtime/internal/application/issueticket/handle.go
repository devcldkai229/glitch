// Package issueticket implements POST /v1/tickets (event-backbone §4).
package issueticket

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/devcldkai229/glitch/services/realtime/internal/domain/ticket"
	"github.com/devcldkai229/glitch/services/realtime/internal/ports"
)

// Input carries the verified principal; there is no client-supplied user id.
type Input struct {
	Issuer   string
	Subject  string
	TokenExp time.Time
}

// Result is returned once; only the hash of Ticket is stored.
type Result struct {
	Ticket    string
	WSURL     string
	ExpiresAt time.Time
}

// Handler resolves the actor and stores a single-use ticket.
type Handler struct {
	Users   ports.UserResolver
	Tickets ports.TicketStore
	TTL     time.Duration
	WSURL   string
	Now     func() time.Time
}

// Handle fails closed: an unreachable Identity or Redis is ErrUnavailable, never a ticket.
func (h *Handler) Handle(ctx context.Context, in Input) (Result, error) {
	now := time.Now().UTC()
	if h.Now != nil {
		now = h.Now().UTC()
	}
	if in.TokenExp.IsZero() || !in.TokenExp.After(now) {
		return Result{}, ports.ErrInactive
	}
	userID, _, err := h.Users.Resolve(ctx, in.Issuer, in.Subject)
	switch {
	case errors.Is(err, ports.ErrInactive):
		return Result{}, ports.ErrInactive
	case err != nil:
		return Result{}, fmt.Errorf("%w: resolve user: %v", ports.ErrUnavailable, err)
	}
	raw, hash, err := ticket.New()
	if err != nil {
		return Result{}, fmt.Errorf("%w: entropy: %v", ports.ErrUnavailable, err)
	}
	ttl := h.TTL
	if ttl <= 0 {
		ttl = 30 * time.Second
	}
	if err := h.Tickets.Issue(ctx, hash, ticket.Ticket{UserID: userID, TokenExp: in.TokenExp.UTC()}, ttl); err != nil {
		return Result{}, fmt.Errorf("%w: store ticket: %v", ports.ErrUnavailable, err)
	}
	return Result{Ticket: raw, WSURL: h.WSURL, ExpiresAt: now.Add(ttl)}, nil
}
