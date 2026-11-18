// Package inbox serves the in-app inbox (#1–#7). The actor is always the
// verified principal's Identity user; a notification of another user is
// ErrNotFound, never 403 (its existence stays hidden).
package inbox

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/devcldkai229/glitch/services/notification/internal/ports"
	"github.com/google/uuid"
)

// Use-case errors mapped to HTTP by the adapter.
var (
	ErrInvalidInput = errors.New("inbox: invalid input")
	ErrNotFound     = errors.New("inbox: not found")
	ErrInactive     = errors.New("inbox: account not active")
	ErrUnavailable  = errors.New("inbox: dependency unavailable")
)

// Limits.
const (
	DefaultLimit   = 30
	MaxLimit       = 50
	UnreadCountCap = 100 // the badge shows "99+"
	MaxBadgeScope  = 200 // community ids per badge request
)

// Handler holds the inbox ports.
type Handler struct {
	Users     ports.UserResolver
	Store     ports.Store
	Community ports.CommunityAuthz
	Now       func() time.Time
}

func (h *Handler) now() time.Time {
	if h.Now != nil {
		return h.Now().UTC()
	}
	return time.Now().UTC()
}

// Actor resolves the caller and requires an ACTIVE account.
func Actor(ctx context.Context, users ports.UserResolver, issuer, subject string) (uuid.UUID, error) {
	id, status, err := users.Resolve(ctx, issuer, subject)
	if err != nil {
		if errors.Is(err, ports.ErrNotFound) || errors.Is(err, ports.ErrInactive) {
			return uuid.Nil, ErrInactive
		}
		return uuid.Nil, fmt.Errorf("%w: identity: %v", ErrUnavailable, err)
	}
	if status != "ACTIVE" {
		return uuid.Nil, ErrInactive
	}
	return id, nil
}

// Who is the verified caller.
type Who struct{ Issuer, Subject string }

// ListInput is #1.
type ListInput struct {
	Who
	UnreadOnly bool
	After      *ports.Cursor
	Limit      int
}

// Page is one inbox page; Next is nil on the last page.
type Page struct {
	Items []ports.Item
	Next  *ports.Cursor
}

// List is #1.
func (h *Handler) List(ctx context.Context, in ListInput) (Page, error) {
	me, err := Actor(ctx, h.Users, in.Issuer, in.Subject)
	if err != nil {
		return Page{}, err
	}
	limit := in.Limit
	if limit <= 0 {
		limit = DefaultLimit
	}
	if limit > MaxLimit {
		limit = MaxLimit
	}
	items, err := h.Store.List(ctx, me, in.UnreadOnly, in.After, limit+1)
	if err != nil {
		return Page{}, err
	}
	var next *ports.Cursor
	if len(items) > limit {
		items = items[:limit]
		last := items[limit-1]
		next = &ports.Cursor{CreatedAt: last.CreatedAt, ID: last.ID}
	}
	return Page{Items: items, Next: next}, nil
}

// UnreadCount is #2: at most UnreadCountCap.
func (h *Handler) UnreadCount(ctx context.Context, who Who) (int, error) {
	me, err := Actor(ctx, h.Users, who.Issuer, who.Subject)
	if err != nil {
		return 0, err
	}
	return h.Store.UnreadCount(ctx, me, UnreadCountCap)
}

// Badges is #3.
func (h *Handler) Badges(ctx context.Context, who Who, communityIDs []uuid.UUID) ([]ports.Badge, error) {
	if len(communityIDs) > MaxBadgeScope {
		return nil, ErrInvalidInput
	}
	me, err := Actor(ctx, h.Users, who.Issuer, who.Subject)
	if err != nil {
		return nil, err
	}
	return h.Store.Badges(ctx, me, communityIDs)
}

// MarkRead is #4.
func (h *Handler) MarkRead(ctx context.Context, who Who, id uuid.UUID) (ports.Item, error) {
	me, err := Actor(ctx, h.Users, who.Issuer, who.Subject)
	if err != nil {
		return ports.Item{}, err
	}
	it, _, err := h.Store.MarkRead(ctx, me, id, h.now())
	if errors.Is(err, ports.ErrNotFound) {
		return ports.Item{}, ErrNotFound
	}
	return it, err
}

// MarkReadMany is #5.
func (h *Handler) MarkReadMany(ctx context.Context, who Who, f ports.ReadFilter) (int64, error) {
	if f.ChannelID != nil && f.CommunityID == nil {
		return 0, ErrInvalidInput // channel ids are only unique within a community
	}
	me, err := Actor(ctx, h.Users, who.Issuer, who.Subject)
	if err != nil {
		return 0, err
	}
	return h.Store.MarkReadMany(ctx, me, f, h.now())
}

// Hide is #6.
func (h *Handler) Hide(ctx context.Context, who Who, id uuid.UUID) error {
	me, err := Actor(ctx, h.Users, who.Issuer, who.Subject)
	if err != nil {
		return err
	}
	if err := h.Store.Hide(ctx, me, id, h.now()); errors.Is(err, ports.ErrNotFound) {
		return ErrNotFound
	} else if err != nil {
		return err
	}
	return nil
}

// Target is #7's click-through destination.
type Target struct {
	CommunityID *uuid.UUID
	ChannelID   *uuid.UUID
	MessageID   *uuid.UUID
	Seq         *int64
	ThreadID    *uuid.UUID
}

// Target is #7: the ACL is rechecked now (N5); a user who lost access gets
// ErrNotFound even for an old notification.
func (h *Handler) Target(ctx context.Context, who Who, id uuid.UUID) (Target, error) {
	me, err := Actor(ctx, h.Users, who.Issuer, who.Subject)
	if err != nil {
		return Target{}, err
	}
	it, err := h.Store.Get(ctx, me, id)
	if errors.Is(err, ports.ErrNotFound) {
		return Target{}, ErrNotFound
	}
	if err != nil {
		return Target{}, err
	}
	t := Target{CommunityID: it.CommunityID}
	if it.ObjectType == nil || *it.ObjectType != "message" || it.ChannelID == nil {
		return t, nil
	}
	allowed, err := h.Community.CheckUsers(ctx, *it.ChannelID, []uuid.UUID{me}, []string{"VIEW_CHANNEL", "READ_HISTORY"})
	if err != nil {
		return Target{}, ErrUnavailable
	}
	if !allowed[me] {
		return Target{}, ErrNotFound
	}
	t.ChannelID, t.MessageID, t.Seq, t.ThreadID = it.ChannelID, it.ObjectID, it.ObjectSeq, it.ThreadID
	return t, nil
}
