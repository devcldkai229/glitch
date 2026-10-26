package resolvejoinrequest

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

// Input for approve/reject join request.
type Input struct {
	Issuer       string
	Subject      string
	CommunityID  uuid.UUID
	TargetUserID uuid.UUID
	Action       ports.ResolveJoinAction
}

// Result mirrors repo resolve result.
type Result struct {
	MembershipID uuid.UUID
	Status       string
	MemberCount  int
	Idempotent   bool
}

// Handler approves or rejects PENDING join requests.
type Handler struct {
	Users ports.UserResolver
	Repo  ports.CommunityRepository
}

// Handle requires MANAGE_MEMBERS.
func (h *Handler) Handle(ctx context.Context, in Input) (Result, error) {
	if in.CommunityID == uuid.Nil || in.TargetUserID == uuid.Nil {
		return Result{}, apperrors.ErrInvalidInput
	}
	if in.Action != ports.ResolveJoinApprove && in.Action != ports.ResolveJoinReject {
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

	out, err := h.Repo.ResolveJoinRequest(ctx, ports.ResolveJoinInput{
		CommunityID: in.CommunityID, UserID: in.TargetUserID, Action: in.Action,
		ActorUserID: userID, AuditID: uuid.Must(uuid.NewV7()), OutboxID: uuid.Must(uuid.NewV7()),
		Now: time.Now().UTC(),
	})
	if err != nil {
		return Result{}, mapRepoErr(err)
	}
	return Result{
		MembershipID: out.MembershipID, Status: out.Status,
		MemberCount: out.MemberCount, Idempotent: out.Idempotent,
	}, nil
}

func mapRepoErr(err error) error {
	switch {
	case errors.Is(err, postgres.ErrNotFound):
		return apperrors.ErrNotFound
	case errors.Is(err, postgres.ErrCommunityFull):
		return apperrors.ErrCommunityFull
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
