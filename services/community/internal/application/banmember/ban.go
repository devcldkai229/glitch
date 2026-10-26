package banmember

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/devcldkai229/glitch/services/community/internal/adapters/outbound/identityclient"
	"github.com/devcldkai229/glitch/services/community/internal/adapters/outbound/postgres"
	"github.com/devcldkai229/glitch/services/community/internal/application/apperrors"
	"github.com/devcldkai229/glitch/services/community/internal/domain/role"
	"github.com/devcldkai229/glitch/services/community/internal/ports"
	"github.com/google/uuid"
)

// Input for PUT /v1/communities/{id}/bans/{userId}.
type Input struct {
	Issuer          string
	Subject         string
	CommunityID     uuid.UUID
	TargetUserID    uuid.UUID
	Reason          *string
	DurationSeconds *int64 // nil = permanent
}

// Handler bans a user (§5.7).
type Handler struct {
	Users ports.UserResolver
	Repo  ports.CommunityRepository
}

// Handle requires BAN_MEMBERS + hierarchy; cannot ban self/owner.
func (h *Handler) Handle(ctx context.Context, in Input) (ports.BanRecordRow, error) {
	if in.CommunityID == uuid.Nil || in.TargetUserID == uuid.Nil {
		return ports.BanRecordRow{}, apperrors.ErrInvalidInput
	}
	if in.DurationSeconds != nil && *in.DurationSeconds <= 0 {
		return ports.BanRecordRow{}, apperrors.ErrInvalidInput
	}

	userID, _, err := h.Users.Resolve(ctx, in.Issuer, in.Subject)
	if err != nil {
		return ports.BanRecordRow{}, mapResolveErr(err)
	}
	if userID == in.TargetUserID {
		return ports.BanRecordRow{}, apperrors.ErrForbidden
	}

	header, mem, roles, err := h.Repo.GetHeaderBatch(ctx, in.CommunityID.String(), true, userID)
	if err != nil {
		if errors.Is(err, postgres.ErrNotFound) {
			return ports.BanRecordRow{}, apperrors.ErrNotFound
		}
		return ports.BanRecordRow{}, err
	}
	isOwner := header.OwnerUserID == userID
	isMember := mem.Found && mem.Status == "ACTIVE"
	if !isOwner && !isMember {
		return ports.BanRecordRow{}, apperrors.ErrNotMember
	}
	perms := role.EvaluateBase(header.OwnerUserID, userID, roles)
	if !isOwner && !perms.Has(role.BitBanMembers) {
		return ports.BanRecordRow{}, apperrors.ErrForbidden
	}

	targetIsOwner := header.OwnerUserID == in.TargetUserID
	actorTop, _, err := h.Repo.LoadMemberPriorities(ctx, in.CommunityID, userID)
	if err != nil {
		return ports.BanRecordRow{}, err
	}
	targetTop, _, err := h.Repo.LoadMemberPriorities(ctx, in.CommunityID, in.TargetUserID)
	if err != nil {
		return ports.BanRecordRow{}, err
	}
	// never-joined / non-ACTIVE → targetTop=0, found=false; still hierarchy-check vs owner
	if !role.CanModerate(isOwner, actorTop, targetTop, targetIsOwner) {
		return ports.BanRecordRow{}, apperrors.ErrHierarchyViolation
	}

	var reason *string
	if in.Reason != nil {
		trimmed := strings.TrimSpace(*in.Reason)
		if trimmed != "" {
			if len(trimmed) > 500 {
				return ports.BanRecordRow{}, apperrors.ErrInvalidInput
			}
			reason = &trimmed
		}
	}
	now := time.Now().UTC()
	var endsAt *time.Time
	if in.DurationSeconds != nil {
		t := now.Add(time.Duration(*in.DurationSeconds) * time.Second)
		endsAt = &t
	}

	out, err := h.Repo.BanMember(ctx, ports.BanMemberInput{
		CommunityID: in.CommunityID, UserID: in.TargetUserID, ActorUserID: userID,
		Reason: reason, EndsAt: endsAt,
		BanRecordID: uuid.Must(uuid.NewV7()), MembershipID: uuid.Must(uuid.NewV7()),
		AuditID: uuid.Must(uuid.NewV7()), OutboxID: uuid.Must(uuid.NewV7()), Now: now,
	})
	if err != nil {
		return ports.BanRecordRow{}, mapBanErr(err)
	}
	return out, nil
}

func mapBanErr(err error) error {
	switch {
	case errors.Is(err, postgres.ErrAlreadyBanned):
		return apperrors.ErrAlreadyBanned
	case errors.Is(err, postgres.ErrInvalidState):
		return apperrors.ErrInvalidState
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
