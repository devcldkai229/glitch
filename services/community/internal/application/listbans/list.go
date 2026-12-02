package listbans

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

// Input for GET /v1/communities/{id}/bans.
type Input struct {
	Issuer      string
	Subject     string
	CommunityID uuid.UUID
	Cursor      string
	Limit       int
}

// Item is one active ban.
type Item struct {
	ID          uuid.UUID
	Status      string
	UserID      uuid.UUID
	ActorUserID uuid.UUID
	Reason      *string
	StartsAt    time.Time
	EndsAt      *time.Time
	Version     int64
}

// Result is a keyset page.
type Result struct {
	Items      []Item
	NextCursor string
}

// Handler lists ACTIVE bans.
type Handler struct {
	Users ports.UserResolver
	Repo  ports.CommunityRepository
}

// Handle requires BAN_MEMBERS.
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
	if !isOwner && !perms.Has(role.BitBanMembers) {
		return Result{}, apperrors.ErrForbidden
	}

	var cursorUID *uuid.UUID
	if in.Cursor != "" {
		uid, err := decodeCursor(in.Cursor)
		if err != nil {
			return Result{}, apperrors.ErrInvalidInput
		}
		cursorUID = &uid
	}
	limit := in.Limit
	if limit <= 0 {
		limit = 50
	}
	rows, err := h.Repo.ListActiveBans(ctx, in.CommunityID, cursorUID, limit)
	if err != nil {
		return Result{}, err
	}
	items := make([]Item, 0, len(rows))
	for _, r := range rows {
		items = append(items, Item{
			ID: r.ID, Status: r.Status, UserID: r.UserID, ActorUserID: r.ActorUserID, Reason: r.Reason,
			StartsAt: r.StartsAt, EndsAt: r.EndsAt, Version: r.Version,
		})
	}
	var next string
	if len(rows) == limit && limit > 0 {
		next, _ = encodeCursor(rows[len(rows)-1].UserID)
	}
	return Result{Items: items, NextCursor: next}, nil
}

func encodeCursor(uid uuid.UUID) (string, error) {
	raw, err := json.Marshal(map[string]string{"u": uid.String()})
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
	return uuid.Parse(p["u"])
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
