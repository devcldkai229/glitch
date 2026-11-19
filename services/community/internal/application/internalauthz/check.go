package internalauthz

import (
	"context"
	"time"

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
	ChannelID         uuid.UUID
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

// Handler evaluates one channel (#57). It shares the 1-RTT batch loader with #58.
type Handler struct {
	Repo ports.CommunityRepository
	Now  func() time.Time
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
	batch, err := h.Repo.LoadAuthzBatch(ctx, in.UserID, []uuid.UUID{in.ChannelID})
	if err != nil {
		return Result{}, err
	}
	return evaluate(batch, in.UserID, in.ChannelID, in.Need, needBits, now(h.Now)), nil
}

// evaluate turns one channel of a loaded batch into a decision. Unknown,
// deleted, or non-member channels are indistinguishable (allowed=false, zero bits).
func evaluate(b ports.AuthzBatch, userID, channelID uuid.UUID, need []string, needBits role.PermissionSet, at time.Time) Result {
	ch, ok := b.Channels[channelID]
	if !ok {
		return deniedEmpty(channelID)
	}
	ca := b.Communities[ch.CommunityID]
	if ca == nil {
		return deniedEmpty(channelID)
	}
	res := Result{
		ChannelID: channelID, CommunityID: ch.CommunityID,
		ChannelType: ch.ChannelType, ChannelState: ch.State, SlowmodeSeconds: ch.SlowmodeSeconds,
		MutedUntil: ca.MutedUntil, PolicyVersion: ca.PolicyVersion, PermissionVersion: ch.PermissionVersion,
		RolesVersion: ca.RolesVersion, TTLMS: defaultTTLMS,
	}
	chEval := ch
	bits, ok := role.EvaluateEffective(role.EffectiveInput{
		OwnerUserID: ca.OwnerUserID, UserID: userID, MembershipID: ca.MembershipID,
		MemberStatus: ca.MemberStatus, BannedUntil: ca.BannedUntil, MutedUntil: ca.MutedUntil,
		CommunityID: ch.CommunityID, CommunityState: ca.CommunityState,
		Roles: ca.Roles, Channel: &chEval, Overrides: b.Overrides[channelID],
		Now: at,
	})
	if !ok {
		bits = role.PermissionSet{}
	}
	res.Allowed = ok && bits.Covers(needBits)
	res.Bits = bits.HexString()
	res.Missing = role.MissingNames(bits, need)
	return res
}

func deniedEmpty(channelID uuid.UUID) Result {
	return Result{
		ChannelID: channelID,
		Allowed:   false,
		Bits:      role.PermissionSet{}.HexString(),
		TTLMS:     defaultTTLMS,
	}
}

func now(f func() time.Time) time.Time {
	if f != nil {
		return f().UTC()
	}
	return time.Now().UTC()
}
