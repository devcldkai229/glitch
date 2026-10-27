package listrolemembers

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

// Input for GET /v1/communities/{id}/roles/{roleId}/members.
type Input struct {
	Issuer      string
	Subject     string
	CommunityID uuid.UUID
	RoleID      uuid.UUID
	Cursor      string
	Limit       int
}

// Item is one role holder.
type Item struct {
	UserID       uuid.UUID
	MembershipID uuid.UUID
	GrantedAt    time.Time
	ExpiresAt    *time.Time
}

// Result is a keyset page.
type Result struct {
	Items      []Item
	NextCursor string
}

// Handler lists members holding a role (#32).
type Handler struct {
	Users ports.UserResolver
	Repo  ports.CommunityRepository
}

// Handle requires MANAGE_ROLES.
func (h *Handler) Handle(ctx context.Context, in Input) (Result, error) {
	if in.CommunityID == uuid.Nil || in.RoleID == uuid.Nil {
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
	if !isOwner && !perms.Has(role.BitManageRoles) {
		return Result{}, apperrors.ErrForbidden
	}

	if _, err := h.Repo.GetRole(ctx, in.CommunityID, in.RoleID); err != nil {
		if errors.Is(err, postgres.ErrNotFound) {
			return Result{}, apperrors.ErrNotFound
		}
		return Result{}, err
	}

	var cursorMID *uuid.UUID
	if in.Cursor != "" {
		mid, err := decodeCursor(in.Cursor)
		if err != nil {
			return Result{}, apperrors.ErrInvalidInput
		}
		cursorMID = &mid
	}
	limit := in.Limit
	if limit <= 0 {
		limit = 50
	}
	rows, err := h.Repo.ListRoleMembers(ctx, in.CommunityID, in.RoleID, cursorMID, limit)
	if err != nil {
		return Result{}, err
	}
	items := make([]Item, 0, len(rows))
	for _, r := range rows {
		items = append(items, Item{
			UserID: r.UserID, MembershipID: r.MembershipID,
			GrantedAt: r.GrantedAt, ExpiresAt: r.ExpiresAt,
		})
	}
	var next string
	if len(rows) == limit && limit > 0 {
		next, _ = encodeCursor(rows[len(rows)-1].MembershipID)
	}
	return Result{Items: items, NextCursor: next}, nil
}

func encodeCursor(mid uuid.UUID) (string, error) {
	raw, err := json.Marshal(map[string]string{"m": mid.String()})
	if err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(raw), nil
}

func decodeCursor(s string) (uuid.UUID, error) {
	raw, err := base64.RawURLEncoding.DecodeString(s)
	if err != nil {
		return uuid.Nil, err
	}
	var p map[string]string
	if err := json.Unmarshal(raw, &p); err != nil {
		return uuid.Nil, err
	}
	return uuid.Parse(p["m"])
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
