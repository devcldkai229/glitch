package listchannels

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/devcldkai229/glitch/services/community/internal/adapters/outbound/identityclient"
	"github.com/devcldkai229/glitch/services/community/internal/application/apperrors"
	"github.com/devcldkai229/glitch/services/community/internal/domain/role"
	"github.com/devcldkai229/glitch/services/community/internal/ports"
	"github.com/google/uuid"
)

// Input for GET /v1/communities/{id}/channels (#33).
type Input struct {
	Issuer      string
	Subject     string
	CommunityID uuid.UUID
	IfNoneMatch string
}

// Result is the filtered member channel tree.
type Result struct {
	Categories  []ports.CategoryRow
	Channels    []ports.ChannelRow
	ETag        string
	NotModified bool
}

// Handler lists the member channel tree.
type Handler struct {
	Users ports.UserResolver
	Repo  ports.CommunityRepository
}

// Handle requires ACTIVE member or owner; strangers get 404.
func (h *Handler) Handle(ctx context.Context, in Input) (Result, error) {
	if in.CommunityID == uuid.Nil {
		return Result{}, apperrors.ErrInvalidInput
	}
	userID, _, err := h.Users.Resolve(ctx, in.Issuer, in.Subject)
	if err != nil {
		return Result{}, mapResolveErr(err)
	}
	tree, err := h.Repo.LoadChannelTree(ctx, in.CommunityID, userID)
	if err != nil {
		return Result{}, err
	}
	if !tree.Found {
		return Result{}, apperrors.ErrNotFound
	}
	isOwner := tree.OwnerUserID == userID
	isMember := tree.MemberStatus == "ACTIVE"
	if !isOwner && !isMember {
		return Result{}, apperrors.ErrNotFound
	}

	etag := fmt.Sprintf("%d:%d", tree.PolicyVersion, tree.RolesVersion)
	if in.IfNoneMatch != "" && (in.IfNoneMatch == etag || in.IfNoneMatch == `"`+etag+`"`) {
		return Result{ETag: etag, NotModified: true}, nil
	}

	now := time.Now().UTC()
	overridesByCh := map[uuid.UUID][]role.ChannelOverride{}
	for _, o := range tree.Overrides {
		overridesByCh[o.ChannelID] = append(overridesByCh[o.ChannelID], role.ChannelOverride{
			PrincipalType: o.PrincipalType,
			PrincipalID:   o.PrincipalID,
			Allow:         o.Allow,
			Deny:          o.Deny,
		})
	}

	cats := tree.Categories
	if len(cats) > apperrors.MaxCategoriesPerCommunity {
		cats = cats[:apperrors.MaxCategoriesPerCommunity]
	}
	channels := make([]ports.ChannelRow, 0, len(tree.Channels))
	for _, ch := range tree.Channels {
		if len(channels) >= apperrors.MaxChannelsPerCommunity {
			break
		}
		chEval := &role.ChannelEval{
			ID: ch.ID, CommunityID: in.CommunityID, Visibility: ch.Visibility,
			State: ch.State, ChannelType: ch.ChannelType, PermissionVersion: ch.PermissionVersion,
		}
		_, ok := role.EvaluateEffective(role.EffectiveInput{
			OwnerUserID: tree.OwnerUserID, UserID: userID, MembershipID: tree.MembershipID,
			MemberStatus: tree.MemberStatus, BannedUntil: tree.BannedUntil, MutedUntil: tree.MutedUntil,
			CommunityID: in.CommunityID, CommunityState: tree.CommunityState,
			Roles: tree.Roles, Channel: chEval, Overrides: overridesByCh[ch.ID], Now: now,
		})
		if !ok {
			continue
		}
		channels = append(channels, ch)
	}
	return Result{Categories: cats, Channels: channels, ETag: etag}, nil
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
