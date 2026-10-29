package listjoinrequests

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"time"

	"github.com/devcldkai229/glitch/services/community/internal/adapters/outbound/identityclient"
	"github.com/devcldkai229/glitch/services/community/internal/adapters/outbound/postgres"
	"github.com/devcldkai229/glitch/services/community/internal/application/apperrors"
	"github.com/devcldkai229/glitch/services/community/internal/domain/role"
	"github.com/devcldkai229/glitch/services/community/internal/ports"
	"github.com/google/uuid"
)

// Input for GET /v1/communities/{id}/join-requests.
type Input struct {
	Issuer      string
	Subject     string
	CommunityID uuid.UUID
	Cursor      string
	Limit       int
}

// Item is one pending join request.
type Item struct {
	UserID    uuid.UUID
	CreatedAt time.Time
}

// Result is a keyset page.
type Result struct {
	Items      []Item
	NextCursor string
}

// Handler lists PENDING join requests.
type Handler struct {
	Users ports.UserResolver
	Repo  ports.CommunityRepository
}

// Handle requires MANAGE_MEMBERS.
func (h *Handler) Handle(ctx context.Context, in Input) (Result, error) {
	if in.CommunityID == uuid.Nil {
		return Result{}, apperrors.ErrInvalidInput
	}
	userID, _, err := h.Users.Resolve(ctx, in.Issuer, in.Subject)
	if err != nil {
		return Result{}, mapResolveErr(err)
	}
	header, mem, roles, err := h.Repo.GetHeaderBatch(ctx, in.CommunityID.String(), true, userID)
	if err != nil {
		if errors.Is(err, postgres.ErrNotFound) {
			return Result{}, apperrors.ErrNotFound
		}
		return Result{}, err
	}
	isOwner := header.OwnerUserID == userID
	isMember := mem.Found && mem.Status == "ACTIVE"
	if !isOwner && !isMember {
		return Result{}, apperrors.ErrNotFound
	}
	perms := role.EvaluateBase(header.OwnerUserID, userID, roles)
	if !isOwner && !perms.Has(role.BitManageMembers) {
		return Result{}, apperrors.ErrForbidden
	}

	var cursor *ports.JoinRequestCursor
	if in.Cursor != "" {
		c, err := decodeCursor(in.Cursor)
		if err != nil {
			return Result{}, apperrors.ErrInvalidInput
		}
		cursor = &c
	}
	limit := in.Limit
	if limit <= 0 {
		limit = 50
	}
	rows, err := h.Repo.ListJoinRequests(ctx, in.CommunityID, cursor, limit)
	if err != nil {
		return Result{}, err
	}
	items := make([]Item, 0, len(rows))
	for _, r := range rows {
		items = append(items, Item{UserID: r.UserID, CreatedAt: r.CreatedAt})
	}
	var next string
	if len(rows) == limit && limit > 0 {
		last := rows[len(rows)-1]
		next, _ = encodeCursor(ports.JoinRequestCursor{CreatedAt: last.CreatedAt, ID: last.ID})
	}
	return Result{Items: items, NextCursor: next}, nil
}

type cursorPayload struct {
	CreatedAt time.Time `json:"c"`
	ID        string    `json:"i"`
}

func encodeCursor(c ports.JoinRequestCursor) (string, error) {
	raw, err := json.Marshal(cursorPayload{CreatedAt: c.CreatedAt.UTC(), ID: c.ID.String()})
	if err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(raw), nil
}

func decodeCursor(s string) (ports.JoinRequestCursor, error) {
	raw, err := base64.RawURLEncoding.DecodeString(s)
	if err != nil {
		return ports.JoinRequestCursor{}, err
	}
	var p cursorPayload
	if err := json.Unmarshal(raw, &p); err != nil {
		return ports.JoinRequestCursor{}, err
	}
	id, err := uuid.Parse(p.ID)
	if err != nil {
		return ports.JoinRequestCursor{}, err
	}
	return ports.JoinRequestCursor{CreatedAt: p.CreatedAt, ID: id}, nil
}

func mapResolveErr(err error) error {
	switch {
	case errors.Is(err, identityclient.ErrNotFound), errors.Is(err, identityclient.ErrInactive):
		return apperrors.ErrInactive
	case errors.Is(err, identityclient.ErrUnavailable):
		return apperrors.ErrUnavailable
	default:
		return err
	}
}
