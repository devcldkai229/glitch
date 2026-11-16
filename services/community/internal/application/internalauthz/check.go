package internalauthz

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

const defaultTTLMS = 5000

// Input for POST /internal/v1/authz/check (#57).
type Input struct {
	UserID    uuid.UUID
	ChannelID uuid.UUID
	Need      []string
}

// Result is the authz decision for Messaging/Realtime consumers.
type Result struct {
	Allowed           bool
	Bits              string
	Missing           []string
	CommunityID       uuid.UUID
	ChannelType       string
	ChannelState      string
	SlowmodeSeconds   *int
	MutedUntil        *time.Time
	PolicyVersion     int64
	PermissionVersion int64
	RolesVersion      int64
	TTLMS             int
}

// Handler evaluates channel effective permissions for an internal caller.
type Handler struct {
	Repo ports.CommunityRepository
}

// Handle loads the channel, evaluates §5.2, and reports whether need bits are covered.
func (h *Handler) Handle(ctx context.Context, in Input) (Result, error) {
	if in.UserID == uuid.Nil || in.ChannelID == uuid.Nil {
		return Result{}, apperrors.ErrInvalidInput
	}
	needBits, ok := role.ParsePermissionNames(in.Need)
	if !ok {
		return Result{}, apperrors.ErrInvalidInput
	}

	detail, err := h.Repo.GetChannelDetail(ctx, in.ChannelID)
	if err != nil {
		if errors.Is(err, postgres.ErrNotFound) {
			return deniedEmpty(), nil
		}
		return Result{}, err
	}

	snap, err := h.Repo.LoadAuthzSnapshot(ctx, detail.CommunityID, in.UserID, &in.ChannelID)
	if err != nil {
		if errors.Is(err, postgres.ErrNotFound) {
			return deniedEmpty(), nil
		}
		return Result{}, err
	}
	if !snap.Found {
		return deniedEmpty(), nil
	}

	bits, ok := role.EvaluateEffective(role.EffectiveInput{
		OwnerUserID: snap.OwnerUserID, UserID: in.UserID, MembershipID: snap.MembershipID,
		MemberStatus: snap.MemberStatus, BannedUntil: snap.BannedUntil, MutedUntil: snap.MutedUntil,
		CommunityID: detail.CommunityID, CommunityState: snap.CommunityState,
		Roles: snap.Roles, Channel: snap.Channel, Overrides: snap.Overrides,
		Now: time.Now().UTC(),
	})
	if !ok {
		return Result{
			Allowed: false, Bits: role.PermissionSet{}.HexString(), Missing: role.MissingNames(role.PermissionSet{}, in.Need),
			CommunityID: detail.CommunityID, ChannelType: detail.ChannelType, ChannelState: detail.State,
			SlowmodeSeconds: detail.SlowmodeSeconds, MutedUntil: snap.MutedUntil,
			PolicyVersion: snap.PolicyVersion, PermissionVersion: detail.PermissionVersion,
			RolesVersion: snap.RolesVersion, TTLMS: defaultTTLMS,
		}, nil
	}

	allowed := bits.Covers(needBits)
	slow := detail.SlowmodeSeconds
	if snap.Channel != nil && snap.Channel.SlowmodeSeconds != nil {
		slow = snap.Channel.SlowmodeSeconds
	}
	return Result{
		Allowed: allowed, Bits: bits.HexString(), Missing: role.MissingNames(bits, in.Need),
		CommunityID: detail.CommunityID, ChannelType: detail.ChannelType, ChannelState: detail.State,
		SlowmodeSeconds: slow, MutedUntil: snap.MutedUntil,
		PolicyVersion: snap.PolicyVersion, PermissionVersion: detail.PermissionVersion,
		RolesVersion: snap.RolesVersion, TTLMS: defaultTTLMS,
	}, nil
}

func deniedEmpty() Result {
	return Result{
		Allowed: false,
		Bits:    role.PermissionSet{}.HexString(),
		TTLMS:   defaultTTLMS,
	}
}
