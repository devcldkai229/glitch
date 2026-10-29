package patchmember

import (
	"context"
	"errors"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/devcldkai229/glitch/services/community/internal/adapters/outbound/identityclient"
	"github.com/devcldkai229/glitch/services/community/internal/adapters/outbound/postgres"
	"github.com/devcldkai229/glitch/services/community/internal/application/apperrors"
	"github.com/devcldkai229/glitch/services/community/internal/domain/role"
	"github.com/devcldkai229/glitch/services/community/internal/ports"
	"github.com/google/uuid"
)

// Input for PATCH /v1/communities/{id}/members/{userId}.
type Input struct {
	Issuer          string
	Subject         string
	CommunityID     uuid.UUID
	TargetUserID    uuid.UUID
	ExpectedVersion int64
	SetNickname     bool
	Nickname        *string
	SetMute         bool
	MutedUntil      *time.Time
}

// Handler moderates another member's nickname / timeout.
type Handler struct {
	Users ports.UserResolver
	Repo  ports.CommunityRepository
}

// Handle enforces MANAGE_NICKNAMES / MODERATE_MEMBERS + hierarchy.
func (h *Handler) Handle(ctx context.Context, in Input) (ports.MemberCard, error) {
	if in.CommunityID == uuid.Nil || in.TargetUserID == uuid.Nil || in.ExpectedVersion < 1 {
		return ports.MemberCard{}, apperrors.ErrInvalidInput
	}
	if !in.SetNickname && !in.SetMute {
		return ports.MemberCard{}, apperrors.ErrInvalidInput
	}

	var nick *string
	if in.SetNickname {
		if in.Nickname != nil {
			trimmed := strings.TrimSpace(*in.Nickname)
			if trimmed == "" {
				nick = nil
			} else {
				if utf8.RuneCountInString(trimmed) > 100 {
					return ports.MemberCard{}, apperrors.ErrInvalidInput
				}
				nick = &trimmed
			}
		}
	}

	userID, _, err := h.Users.Resolve(ctx, in.Issuer, in.Subject)
	if err != nil {
		return ports.MemberCard{}, mapResolveErr(err)
	}
	if userID == in.TargetUserID {
		return ports.MemberCard{}, apperrors.ErrForbidden
	}

	header, mem, roles, err := h.Repo.GetHeaderBatch(ctx, in.CommunityID.String(), true, userID)
	if err != nil {
		if errors.Is(err, postgres.ErrNotFound) {
			return ports.MemberCard{}, apperrors.ErrNotFound
		}
		return ports.MemberCard{}, err
	}
	isOwner := header.OwnerUserID == userID
	isMember := mem.Found && mem.Status == "ACTIVE"
	if !isOwner && !isMember {
		return ports.MemberCard{}, apperrors.ErrNotMember
	}
	perms := role.EvaluateBase(header.OwnerUserID, userID, roles)
	if in.SetNickname && !isOwner && !perms.Has(role.BitManageNicknames) {
		return ports.MemberCard{}, apperrors.ErrForbidden
	}
	if in.SetMute && !isOwner && !perms.Has(role.BitModerateMembers) {
		return ports.MemberCard{}, apperrors.ErrForbidden
	}

	targetIsOwner := header.OwnerUserID == in.TargetUserID
	actorTop, _, err := h.Repo.LoadMemberPriorities(ctx, in.CommunityID, userID)
	if err != nil {
		return ports.MemberCard{}, err
	}
	targetTop, targetFound, err := h.Repo.LoadMemberPriorities(ctx, in.CommunityID, in.TargetUserID)
	if err != nil {
		return ports.MemberCard{}, err
	}
	if !targetFound {
		return ports.MemberCard{}, apperrors.ErrNotFound
	}
	if !role.CanModerate(isOwner, actorTop, targetTop, targetIsOwner) {
		return ports.MemberCard{}, apperrors.ErrHierarchyViolation
	}

	card, err := h.Repo.PatchMembership(ctx, ports.PatchMembershipInput{
		CommunityID: in.CommunityID, UserID: in.TargetUserID, ExpectedVersion: in.ExpectedVersion,
		Nickname: nick, SetNickname: in.SetNickname,
		MutedUntil: in.MutedUntil, SetMute: in.SetMute,
		ActorUserID: userID, AuditID: uuid.Must(uuid.NewV7()), OutboxID: uuid.Must(uuid.NewV7()),
		EmitTimedOut: in.SetMute, Now: time.Now().UTC(),
	})
	if err != nil {
		return ports.MemberCard{}, mapPatchErr(err)
	}
	return card, nil
}

func mapPatchErr(err error) error {
	switch {
	case errors.Is(err, postgres.ErrVersionConflict):
		return apperrors.ErrVersionConflict
	case errors.Is(err, postgres.ErrNotFound):
		return apperrors.ErrNotFound
	default:
		return err
	}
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
