package redeeminvite

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/devcldkai229/glitch/services/community/internal/adapters/outbound/identityclient"
	"github.com/devcldkai229/glitch/services/community/internal/adapters/outbound/postgres"
	"github.com/devcldkai229/glitch/services/community/internal/application/apperrors"
	"github.com/devcldkai229/glitch/services/community/internal/domain/invite"
	"github.com/devcldkai229/glitch/services/community/internal/ports"
	"github.com/google/uuid"
)

// Input for POST /v1/invites/{code}/redeem (#50).
type Input struct {
	Issuer         string
	Subject        string
	Code           string
	IdempotencyKey uuid.UUID
}

// Result is membership after redeem.
type Result struct {
	MembershipID uuid.UUID
	CommunityID  uuid.UUID
	Status       string
	MemberCount  int
	Created      bool
}

// Handler redeems an invite (§5.5).
type Handler struct {
	Users ports.UserResolver
	Repo  ports.CommunityRepository
}

// Handle resolves actor, looks up invite outside TX, short-circuits ACTIVE members.
func (h *Handler) Handle(ctx context.Context, in Input) (Result, error) {
	code := strings.TrimSpace(in.Code)
	if code == "" || in.IdempotencyKey == uuid.Nil {
		return Result{}, apperrors.ErrInvalidInput
	}
	userID, _, err := h.Users.Resolve(ctx, in.Issuer, in.Subject)
	if err != nil {
		return Result{}, mapResolveErr(err)
	}

	hash := invite.HashCode(code)
	inv, err := h.Repo.GetInviteByCodeHash(ctx, hash)
	if err != nil {
		return Result{}, mapInviteErr(err)
	}
	if inv.State != "ACTIVE" {
		return Result{}, apperrors.ErrInviteInvalid
	}
	now := time.Now().UTC()
	if inv.ExpiresAt != nil && !inv.ExpiresAt.After(now) {
		return Result{}, apperrors.ErrInviteInvalid
	}
	if inv.MaxUses != nil && inv.UsedCount >= *inv.MaxUses {
		return Result{}, apperrors.ErrInviteExhausted
	}

	header, mem, _, err := h.Repo.GetHeaderBatch(ctx, inv.CommunityID.String(), true, userID)
	if err != nil {
		if errors.Is(err, postgres.ErrNotFound) {
			return Result{}, apperrors.ErrInviteInvalid
		}
		return Result{}, err
	}
	if header.State != "ACTIVE" {
		return Result{}, apperrors.ErrInviteInvalid
	}
	if mem.Found && (mem.Status == "ACTIVE" || mem.Status == "PENDING") {
		return Result{
			MembershipID: mem.ID,
			CommunityID:  inv.CommunityID,
			Status:       mem.Status,
			MemberCount:  header.MemberCount,
			Created:      false,
		}, nil
	}

	target := "ACTIVE"
	if inv.RequireApproval {
		target = "PENDING"
	}

	out, err := h.Repo.RedeemInvite(ctx, ports.RedeemInviteInput{
		InviteID: inv.ID, CommunityID: inv.CommunityID, UserID: userID,
		MembershipID: uuid.Must(uuid.NewV7()), IdempotencyKey: in.IdempotencyKey,
		RedemptionID: uuid.Must(uuid.NewV7()), AuditID: uuid.Must(uuid.NewV7()),
		OutboxID: uuid.Must(uuid.NewV7()), TargetStatus: target, Now: now,
	})
	if err != nil {
		return Result{}, mapInviteErr(err)
	}
	return Result{
		MembershipID: out.MembershipID,
		CommunityID:  inv.CommunityID,
		Status:       out.Status,
		MemberCount:  out.MemberCount,
		Created:      out.Created,
	}, nil
}

func mapInviteErr(err error) error {
	switch {
	case errors.Is(err, postgres.ErrInviteInvalid):
		return apperrors.ErrInviteInvalid
	case errors.Is(err, postgres.ErrInviteExhausted):
		return apperrors.ErrInviteExhausted
	case errors.Is(err, postgres.ErrBanned):
		return apperrors.ErrBanned
	case errors.Is(err, postgres.ErrCommunityFull):
		return apperrors.ErrCommunityFull
	case errors.Is(err, postgres.ErrInvalidState):
		return apperrors.ErrInvalidState
	default:
		return err
	}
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
