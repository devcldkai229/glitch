package mypermissions

import (
	"context"
	"errors"
	"time"

	"github.com/devcldkai229/glitch/services/community/internal/adapters/outbound/identityclient"
	"github.com/devcldkai229/glitch/services/community/internal/adapters/outbound/postgres"
	"github.com/devcldkai229/glitch/services/community/internal/application/apperrors"
	"github.com/devcldkai229/glitch/services/community/internal/domain/role"
	"github.com/devcldkai229/glitch/services/community/internal/ports"
	"github.com/google/uuid"
)

// Input for GET /v1/communities/{id}/me/permissions.
type Input struct {
	Issuer      string
	Subject     string
	CommunityID uuid.UUID
	ChannelID   *uuid.UUID
}

// Result is effective permissions for UI gating.
type Result struct {
	Permissions       string
	PolicyVersion     int64
	RolesVersion      int64
	ChannelID         *uuid.UUID
	PermissionVersion *int64
}

// Handler evaluates §5.2 effective permissions.
type Handler struct {
	Users ports.UserResolver
	Repo  ports.CommunityRepository
}

// Handle loads authz snapshot and evaluates; deny → NotFound concealment.
func (h *Handler) Handle(ctx context.Context, in Input) (Result, error) {
	if in.CommunityID == uuid.Nil {
		return Result{}, apperrors.ErrInvalidInput
	}
	userID, _, err := h.Users.Resolve(ctx, in.Issuer, in.Subject)
	if err != nil {
		return Result{}, mapResolveErr(err)
	}

	snap, err := h.Repo.LoadAuthzSnapshot(ctx, in.CommunityID, userID, in.ChannelID)
	if err != nil {
		if errors.Is(err, postgres.ErrNotFound) {
			return Result{}, apperrors.ErrNotFound
		}
		return Result{}, err
	}
	if !snap.Found {
		return Result{}, apperrors.ErrNotFound
	}

	bits, ok := role.EvaluateEffective(role.EffectiveInput{
		OwnerUserID: snap.OwnerUserID, UserID: userID, MembershipID: snap.MembershipID,
		MemberStatus: snap.MemberStatus, BannedUntil: snap.BannedUntil, MutedUntil: snap.MutedUntil,
		CommunityID: in.CommunityID, CommunityState: snap.CommunityState,
		Roles: snap.Roles, Channel: snap.Channel, Overrides: snap.Overrides,
		Now: time.Now().UTC(),
	})
	if !ok {
		return Result{}, apperrors.ErrNotFound
	}

	out := Result{
		Permissions:   bits.BitString(),
		PolicyVersion: snap.PolicyVersion,
		RolesVersion:  snap.RolesVersion,
	}
	if snap.Channel != nil {
		cid := snap.Channel.ID
		pv := snap.Channel.PermissionVersion
		out.ChannelID = &cid
		out.PermissionVersion = &pv
	}
	return out, nil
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
