// Package revisions serves #8: the edit history of a message (FR-032).
package revisions

import (
	"context"
	"math"

	"github.com/devcldkai229/glitch/services/messaging/internal/application/access"
	"github.com/devcldkai229/glitch/services/messaging/internal/application/apperrors"
	"github.com/devcldkai229/glitch/services/messaging/internal/ports"
	"github.com/google/uuid"
)

const (
	defaultLimit = 20
	maxLimit     = 50
)

// Input for GET /v1/channels/{cid}/messages/{mid}/revisions.
type Input struct {
	Issuer    string
	Subject   string
	ChannelID uuid.UUID
	MessageID uuid.UUID
	// Before is the exclusive keyset cursor (0 = newest first page).
	Before int32
	Limit  int
}

// Page is newest-first; NextBefore is nil on the last page.
type Page struct {
	Items      []ports.Revision
	NextBefore *int32
}

// Handler lists revisions to moderators only (MANAGE_MESSAGES): edit history can
// hold text the author has since removed.
type Handler struct {
	Users ports.UserResolver
	Authz ports.AuthzChecker
	Repo  ports.RevisionRepository
}

// Handle authorizes then reads one keyset page.
func (h *Handler) Handle(ctx context.Context, in Input) (Page, error) {
	if in.ChannelID == uuid.Nil || in.MessageID == uuid.Nil || in.Before < 0 {
		return Page{}, apperrors.ErrInvalidInput
	}
	limit := in.Limit
	if limit <= 0 {
		limit = defaultLimit
	}
	if limit > maxLimit {
		limit = maxLimit
	}
	before := in.Before
	if before == 0 {
		before = math.MaxInt32
	}
	userID, err := access.Actor(ctx, h.Users, in.Issuer, in.Subject)
	if err != nil {
		return Page{}, err
	}
	if _, err := access.Channel(ctx, h.Authz, userID, in.ChannelID, "VIEW_CHANNEL", "MANAGE_MESSAGES"); err != nil {
		return Page{}, err
	}
	found, revs, err := h.Repo.ListRevisions(ctx, in.ChannelID, in.MessageID, before, limit+1)
	if err != nil {
		return Page{}, err
	}
	if !found {
		return Page{}, apperrors.ErrNotFound
	}
	page := Page{Items: revs}
	if len(revs) > limit {
		page.Items = revs[:limit]
		next := page.Items[limit-1].Revision
		page.NextBefore = &next
	}
	return page, nil
}
