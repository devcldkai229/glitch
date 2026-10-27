package createinvite

import (
	"context"
	"errors"
	"time"

	"github.com/devcldkai229/glitch/services/community/internal/adapters/outbound/identityclient"
	"github.com/devcldkai229/glitch/services/community/internal/adapters/outbound/postgres"
	"github.com/devcldkai229/glitch/services/community/internal/application/apperrors"
	"github.com/devcldkai229/glitch/services/community/internal/domain/invite"
	"github.com/devcldkai229/glitch/services/community/internal/domain/role"
	"github.com/devcldkai229/glitch/services/community/internal/ports"
	"github.com/google/uuid"
)

// Input for POST /v1/communities/{id}/invites (#46).
type Input struct {
	Issuer          string
	Subject         string
	CommunityID     uuid.UUID
	MaxUses         *int
	ExpiresInSec    *int64
	ChannelID       *uuid.UUID
	RequireApproval bool
}

// Result includes raw code once (never stored).
type Result struct {
	Invite ports.InviteRow
	Code   string
}

// Handler creates a hashed invite.
type Handler struct {
	Users ports.UserResolver
	Repo  ports.CommunityRepository
}

// Handle requires CREATE_INVITE; enforces D9 cap of 25 active invites.
func (h *Handler) Handle(ctx context.Context, in Input) (Result, error) {
	if in.CommunityID == uuid.Nil {
		return Result{}, apperrors.ErrInvalidInput
	}
	if in.MaxUses != nil && *in.MaxUses <= 0 {
		return Result{}, apperrors.ErrInvalidInput
	}
	if in.ExpiresInSec != nil && *in.ExpiresInSec <= 0 {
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
	if header.State != "ACTIVE" {
		return Result{}, apperrors.ErrNotFound
	}
	isOwner := header.OwnerUserID == userID
	isMember := mem.Found && mem.Status == "ACTIVE"
	if !isOwner && !isMember {
		return Result{}, apperrors.ErrNotMember
	}
	perms := role.EvaluateBase(header.OwnerUserID, userID, roles)
	if !isOwner && !perms.Has(role.BitCreateInvite) {
		return Result{}, apperrors.ErrForbidden
	}

	if in.ChannelID != nil {
		ch, err := h.Repo.GetChannelDetail(ctx, *in.ChannelID)
		if err != nil {
			if errors.Is(err, postgres.ErrNotFound) {
				return Result{}, apperrors.ErrInvalidInput
			}
			return Result{}, err
		}
		if ch.CommunityID != in.CommunityID || ch.State == "DELETED" {
			return Result{}, apperrors.ErrInvalidInput
		}
	}

	n, err := h.Repo.CountActiveInvites(ctx, in.CommunityID)
	if err != nil {
		return Result{}, err
	}
	if n >= apperrors.MaxActiveInvitesPerCommunity {
		return Result{}, apperrors.ErrQuotaExceeded
	}

	raw, hash, prefix, err := invite.GenerateCode()
	if err != nil {
		return Result{}, err
	}
	now := time.Now().UTC()
	var expiresAt *time.Time
	if in.ExpiresInSec != nil {
		t := now.Add(time.Duration(*in.ExpiresInSec) * time.Second)
		expiresAt = &t
	}

	row, err := h.Repo.CreateInvite(ctx, ports.CreateInviteInput{
		ID: uuid.Must(uuid.NewV7()), CommunityID: in.CommunityID,
		CodeHash: hash, CodePrefix: prefix, CreatedByUserID: userID,
		ChannelID: in.ChannelID, ExpiresAt: expiresAt, MaxUses: in.MaxUses,
		RequireApproval: in.RequireApproval, Now: now,
	})
	if err != nil {
		return Result{}, err
	}
	return Result{Invite: row, Code: raw}, nil
}

func mapResolveErr(err error) error {
	switch {
	case errors.Is(err, identityclient.ErrInactive):
		return apperrors.ErrInactive
	case errors.Is(err, identityclient.ErrUnavailable):
		return apperrors.ErrUnavailable
	default:
		return err
	}
}
