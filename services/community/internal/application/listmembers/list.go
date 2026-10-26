package listmembers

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

// Input for GET /v1/communities/{id}/members.
type Input struct {
	Issuer      string
	Subject     string
	CommunityID uuid.UUID
	Cursor      string
	Limit       int
}

// Item is one member list entry.
type Item struct {
	UserID     uuid.UUID
	Nickname   *string
	JoinedAt   time.Time
	MutedUntil *time.Time
	RoleIDs    []uuid.UUID
}

// Result is a keyset page.
type Result struct {
	Items      []Item
	NextCursor string
}

// Handler lists ACTIVE members (IX-1).
type Handler struct {
	Users ports.UserResolver
	Repo  ports.CommunityRepository
}

// Handle requires ACTIVE membership + VIEW_CHANNEL.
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
		if header.Visibility == "PRIVATE" || header.Visibility == "UNLISTED" {
			return Result{}, apperrors.ErrNotFound
		}
		return Result{}, apperrors.ErrNotMember
	}
	perms := role.EvaluateBase(header.OwnerUserID, userID, roles)
	if !isOwner && !perms.Has(role.BitViewChannel) {
		return Result{}, apperrors.ErrForbidden
	}

	var cursor *ports.MemberCursor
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

	rows, err := h.Repo.ListMembers(ctx, in.CommunityID, cursor, limit)
	if err != nil {
		return Result{}, err
	}
	items := make([]Item, 0, len(rows))
	for _, r := range rows {
		items = append(items, Item{
			UserID: r.UserID, Nickname: r.Nickname, JoinedAt: r.JoinedAt,
			MutedUntil: r.MutedUntil, RoleIDs: r.RoleIDs,
		})
	}
	var next string
	if len(rows) == limit && limit > 0 {
		last := rows[len(rows)-1]
		next, _ = encodeCursor(ports.MemberCursor{JoinedAt: last.JoinedAt, ID: last.ID})
	}
	return Result{Items: items, NextCursor: next}, nil
}

type cursorPayload struct {
	JoinedAt time.Time `json:"j"`
	ID       string    `json:"i"`
}

func encodeCursor(c ports.MemberCursor) (string, error) {
	raw, err := json.Marshal(cursorPayload{JoinedAt: c.JoinedAt.UTC(), ID: c.ID.String()})
	if err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(raw), nil
}

func decodeCursor(s string) (ports.MemberCursor, error) {
	raw, err := base64.RawURLEncoding.DecodeString(s)
	if err != nil {
		return ports.MemberCursor{}, err
	}
	var p cursorPayload
	if err := json.Unmarshal(raw, &p); err != nil {
		return ports.MemberCursor{}, err
	}
	id, err := uuid.Parse(p.ID)
	if err != nil {
		return ports.MemberCursor{}, err
	}
	return ports.MemberCursor{JoinedAt: p.JoinedAt, ID: id}, nil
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
