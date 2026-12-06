package createcategory

import (
	"context"
	"errors"
	"time"

	"github.com/devcldkai229/glitch/services/community/internal/adapters/outbound/postgres"
	"github.com/devcldkai229/glitch/services/community/internal/application/apperrors"
	"github.com/devcldkai229/glitch/services/community/internal/domain/role"
	"github.com/devcldkai229/glitch/services/community/internal/ports"
	"github.com/google/uuid"
)

// RequireChannelAccess checks the caller's effective permissions on one
// channel (roles plus that channel's overrides, plan §5.2), as Discord does
// for channel management (security review 2026-12-06). A caller who cannot
// see the channel gets ErrNotFound, so its existence stays hidden; one who
// sees it without bit gets ErrForbidden. Owner and ADMINISTRATOR pass inside
// EvaluateEffective. Callers still run their community-level checks
// (hierarchy, F-014) afterwards.
func RequireChannelAccess(ctx context.Context, users ports.UserResolver, repo ports.CommunityRepository,
	issuer, subject string, communityID, channelID uuid.UUID, bit int) error {
	userID, _, err := users.Resolve(ctx, issuer, subject)
	if err != nil {
		return mapResolveErr(err)
	}
	snap, err := repo.LoadAuthzSnapshot(ctx, communityID, userID, &channelID)
	if err != nil {
		if errors.Is(err, postgres.ErrNotFound) {
			return apperrors.ErrNotFound
		}
		return err
	}
	if !snap.Found {
		return apperrors.ErrNotFound
	}
	bits, ok := role.EvaluateEffective(role.EffectiveInput{
		OwnerUserID: snap.OwnerUserID, UserID: userID, MembershipID: snap.MembershipID,
		MemberStatus: snap.MemberStatus, BannedUntil: snap.BannedUntil, MutedUntil: snap.MutedUntil,
		CommunityID: communityID, CommunityState: snap.CommunityState,
		Roles: snap.Roles, Channel: snap.Channel, Overrides: snap.Overrides, Now: time.Now().UTC(),
	})
	if !ok || !bits.Has(role.BitViewChannel) {
		return apperrors.ErrNotFound
	}
	if !bits.Has(bit) {
		return apperrors.ErrForbidden
	}
	return nil
}

// RequireMemberOverrideHierarchy applies the moderation hierarchy to a
// MEMBER override (security review 2026-12-06): a manager may not hide, mute
// or unrestrict a member ranked at or above itself, nor the owner. An
// override on the actor itself stays allowed (F-014 still bounds the bits).
func RequireMemberOverrideHierarchy(ctx context.Context, repo ports.CommunityRepository, actor ManageRolesActor,
	communityID, membershipID uuid.UUID) error {
	target, err := repo.MembershipUser(ctx, communityID, membershipID)
	if err != nil {
		return MapRepoErr(err)
	}
	if target == actor.UserID {
		return nil
	}
	header, _, _, err := repo.GetHeaderBatch(ctx, communityID.String(), true, actor.UserID)
	if err != nil {
		return MapRepoErr(err)
	}
	targetTop, _, err := repo.LoadMemberPriorities(ctx, communityID, target)
	if err != nil {
		return err
	}
	if !role.CanModerate(actor.IsOwner, actor.ActorTop, targetTop, target == header.OwnerUserID) {
		return apperrors.ErrHierarchyViolation
	}
	return nil
}
