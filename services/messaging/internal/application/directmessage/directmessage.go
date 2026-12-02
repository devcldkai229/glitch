// Package directmessage serves the DM inbox (GL-ADR-031):
// POST /v1/dms (open), GET /v1/dms (inbox), GET /v1/dms/unread,
// GET /v1/dms/{id}, DELETE /v1/dms/{id} (close/hide). Messages of a
// conversation use the channel endpoints with the conversation id as channel.
package directmessage

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"time"

	"github.com/devcldkai229/glitch/services/messaging/internal/application/access"
	"github.com/devcldkai229/glitch/services/messaging/internal/application/apperrors"
	"github.com/devcldkai229/glitch/services/messaging/internal/application/dmaccess"
	"github.com/devcldkai229/glitch/services/messaging/internal/ports"
	"github.com/google/uuid"
)

const (
	defaultLimit = 30
	maxLimit     = 50
	unreadCap    = 99
)

// View is one conversation for the caller; CanSend is set by Open and Get.
type View struct {
	ports.InboxItem
	CanSend string // OK | BLOCKING | DM_CLOSED | UNAVAILABLE ("" when not evaluated)
	Created bool
}

// Page is one inbox page.
type Page struct {
	Items      []View
	NextCursor string
}

// Handler holds the DM use cases.
type Handler struct {
	Users  ports.UserResolver
	Repo   ports.DirectRepository
	Access *dmaccess.Checker
	Now    func() time.Time
}

func (h *Handler) now() time.Time {
	if h.Now != nil {
		return h.Now().UTC()
	}
	return time.Now().UTC()
}

// Open returns the conversation with peer, creating it only when the DM rule
// allows a first message (a blocked or friends-only peer cannot be cold-opened).
// An existing conversation always opens (history stays readable); CanSend
// says whether the composer is enabled.
func (h *Handler) Open(ctx context.Context, issuer, subject string, peer uuid.UUID) (View, error) {
	me, err := access.Actor(ctx, h.Users, issuer, subject)
	if err != nil {
		return View{}, err
	}
	if peer == uuid.Nil || peer == me {
		return View{}, apperrors.ErrInvalidInput
	}
	reason, err := h.Access.SendReason(ctx, me, peer)
	if err != nil {
		return View{}, err
	}
	conv, created := ports.Conversation{}, false
	if reason == "OK" {
		conv, created, err = h.Repo.Open(ctx, me, peer, h.now())
	} else {
		// Only an existing pair opens; never create one the rule forbids.
		if conv, err = h.Repo.FindPair(ctx, me, peer); err == nil {
			_, _, err = h.Repo.Open(ctx, me, peer, h.now()) // un-hide for me
		}
	}
	if err != nil {
		if errors.Is(err, ports.ErrConversationNotFound) {
			return View{}, &apperrors.DMDeniedError{Reason: reason}
		}
		return View{}, err
	}
	h.Access.Remember(conv)
	item, err := h.Repo.InboxOne(ctx, me, conv.ID)
	if err != nil {
		return View{}, err
	}
	return View{InboxItem: item, CanSend: reason, Created: created}, nil
}

// Get is one conversation of the caller with CanSend.
func (h *Handler) Get(ctx context.Context, issuer, subject string, id uuid.UUID) (View, error) {
	me, err := access.Actor(ctx, h.Users, issuer, subject)
	if err != nil {
		return View{}, err
	}
	if id == uuid.Nil {
		return View{}, apperrors.ErrInvalidInput
	}
	item, err := h.Repo.InboxOne(ctx, me, id)
	if errors.Is(err, ports.ErrConversationNotFound) {
		return View{}, apperrors.ErrNotFound
	}
	if err != nil {
		return View{}, err
	}
	h.Access.Remember(item.Conversation)
	reason, err := h.Access.SendReason(ctx, me, item.PeerUserID)
	if err != nil {
		return View{}, err
	}
	return View{InboxItem: item, CanSend: reason}, nil
}

type cursorJSON struct {
	At time.Time `json:"a"`
	ID uuid.UUID `json:"i"`
}

// Inbox pages the caller's conversations by latest message.
func (h *Handler) Inbox(ctx context.Context, issuer, subject, cursor string, limit int) (Page, error) {
	if limit == 0 {
		limit = defaultLimit
	}
	if limit < 1 || limit > maxLimit {
		return Page{}, apperrors.ErrInvalidInput
	}
	var cur *ports.InboxCursor
	if cursor != "" {
		raw, err := base64.RawURLEncoding.DecodeString(cursor)
		var c cursorJSON
		if err != nil || json.Unmarshal(raw, &c) != nil || c.ID == uuid.Nil || c.At.IsZero() {
			return Page{}, apperrors.ErrInvalidInput
		}
		cur = &ports.InboxCursor{LastMessageAt: c.At, ID: c.ID}
	}
	me, err := access.Actor(ctx, h.Users, issuer, subject)
	if err != nil {
		return Page{}, err
	}
	items, err := h.Repo.Inbox(ctx, me, cur, limit)
	if err != nil {
		return Page{}, err
	}
	out := Page{Items: make([]View, len(items))}
	for i, it := range items {
		h.Access.Remember(it.Conversation)
		out.Items[i] = View{InboxItem: it}
	}
	if len(items) == limit && items[len(items)-1].LastMessageAt != nil {
		last := items[len(items)-1]
		raw, _ := json.Marshal(cursorJSON{At: *last.LastMessageAt, ID: last.ID})
		out.NextCursor = base64.RawURLEncoding.EncodeToString(raw)
	}
	return out, nil
}

// Hide closes the DM for the caller until the next message.
func (h *Handler) Hide(ctx context.Context, issuer, subject string, id uuid.UUID) error {
	me, err := access.Actor(ctx, h.Users, issuer, subject)
	if err != nil {
		return err
	}
	if err := h.Repo.Hide(ctx, me, id, h.now()); err != nil {
		if errors.Is(err, ports.ErrConversationNotFound) {
			return apperrors.ErrNotFound
		}
		return err
	}
	return nil
}

// Unread counts conversations with unread messages (badge, capped at 99).
func (h *Handler) Unread(ctx context.Context, issuer, subject string) (int, error) {
	me, err := access.Actor(ctx, h.Users, issuer, subject)
	if err != nil {
		return 0, err
	}
	return h.Repo.UnreadTotal(ctx, me, unreadCap)
}
