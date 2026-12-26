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

// MaxUsers caps #64 check-users (Notification role fan-out cap, plan N3).
const MaxUsers = 500

// MembersLoader is the store behind #63–#65.
type MembersLoader interface {
	LoadMembersAuthz(ctx context.Context, communityID uuid.UUID, userIDs []uuid.UUID) (ports.MembersAuthz, error)
	LoadChannelOverrides(ctx context.Context, channelID uuid.UUID) (role.ChannelEval, []role.ChannelOverride, error)
	ListActiveRoleMemberIDs(ctx context.Context, communityID, roleID uuid.UUID, limit int) ([]uuid.UUID, error)
}

// evalMember runs §5.2 for one user of a MembersAuthz load. ch == nil gives
// community-level bits. Overrides are filtered to the ones that target this
// user's principals (their membership, the default roles, their granted roles).
func evalMember(ma ports.MembersAuthz, userID uuid.UUID, ch *role.ChannelEval, overrides []role.ChannelOverride, at time.Time) (role.PermissionSet, bool) {
	m := ma.Members[userID]
	if m == nil {
		return role.PermissionSet{}, false
	}
	roles := make([]role.EvalRole, 0, len(ma.DefaultRoles)+len(m.Roles))
	roles = append(roles, ma.DefaultRoles...)
	roles = append(roles, m.Roles...)
	var mine []role.ChannelOverride
	if len(overrides) > 0 {
		roleIDs := make(map[uuid.UUID]struct{}, len(roles))
		for _, r := range roles {
			roleIDs[r.ID] = struct{}{}
		}
		for _, o := range overrides {
			switch o.PrincipalType {
			case "MEMBER":
				if o.PrincipalID == m.MembershipID {
					mine = append(mine, o)
				}
			case "ROLE":
				if _, ok := roleIDs[o.PrincipalID]; ok {
					mine = append(mine, o)
				}
			}
		}
	}
	return role.EvaluateEffective(role.EffectiveInput{
		OwnerUserID: ma.OwnerUserID, UserID: userID, MembershipID: m.MembershipID,
		MemberStatus: m.Status, BannedUntil: m.BannedUntil, MutedUntil: m.MutedUntil,
		CommunityID: ma.CommunityID, CommunityState: ma.CommunityState,
		Roles: roles, Channel: ch, Overrides: mine, Now: at,
	})
}

// UsersInput is #64 POST /internal/v1/authz/check-users.
type UsersInput struct {
	ChannelID uuid.UUID
	UserIDs   []uuid.UUID
	Need      []string
}

// UserDecision is one #64 item.
type UserDecision struct {
	UserID  uuid.UUID
	Allowed bool
}

// UsersResult keeps the order of the (de-duplicated) input user ids.
type UsersResult struct {
	CommunityID uuid.UUID
	Items       []UserDecision
	TTLMS       int
}

// UsersHandler answers "which of these users may <need> on this channel"
// (Notification recipient filter, FR-051 / notification plan §4.1).
type UsersHandler struct {
	Repo MembersLoader
	Now  func() time.Time
}

// Handle evaluates up to MaxUsers users with two round trips.
func (h *UsersHandler) Handle(ctx context.Context, in UsersInput) (UsersResult, error) {
	if in.ChannelID == uuid.Nil || len(in.UserIDs) == 0 || len(in.UserIDs) > MaxUsers {
		return UsersResult{}, apperrors.ErrInvalidInput
	}
	needBits, ok := role.ParsePermissionNames(in.Need)
	if !ok || len(in.Need) == 0 {
		return UsersResult{}, apperrors.ErrInvalidInput
	}
	users, err := uniqueIDs(in.UserIDs)
	if err != nil {
		return UsersResult{}, err
	}
	ch, overrides, err := h.Repo.LoadChannelOverrides(ctx, in.ChannelID)
	if errors.Is(err, postgres.ErrNotFound) {
		return UsersResult{}, apperrors.ErrNotFound
	}
	if err != nil {
		return UsersResult{}, err
	}
	ma, err := h.Repo.LoadMembersAuthz(ctx, ch.CommunityID, users)
	if errors.Is(err, postgres.ErrNotFound) {
		return UsersResult{}, apperrors.ErrNotFound
	}
	if err != nil {
		return UsersResult{}, err
	}
	at := now(h.Now)
	out := UsersResult{CommunityID: ch.CommunityID, Items: make([]UserDecision, len(users)), TTLMS: defaultTTLMS}
	for i, uid := range users {
		bits, ok := evalMember(ma, uid, &ch, overrides, at)
		out.Items[i] = UserDecision{UserID: uid, Allowed: ok && bits.Covers(needBits)}
	}
	return out, nil
}

// CommunityInput is #65 POST /internal/v1/authz/community-check.
type CommunityInput struct {
	UserID      uuid.UUID
	CommunityID uuid.UUID
	Need        []string
	// TargetUserID (optional) asks whether UserID outranks this user in the
	// role hierarchy (CanModerate), for moderation done outside Community
	// such as voice mute/disconnect in Media.
	TargetUserID uuid.UUID
}

// CommunityResult is a community-level decision (no channel overrides).
type CommunityResult struct {
	Allowed       bool
	IsOwner       bool
	MemberStatus  string // "" when not a member
	Bits          string
	Missing       []string
	PolicyVersion int64
	TTLMS         int
	// CanModerate answers TargetUserID: false when the target owns the
	// community or holds a role at or above the actor's top role.
	CanModerate bool
}

// CommunityHandler answers community-scoped checks (Subscription billing,
// e.g. MANAGE_COMMUNITY). An unknown community is a plain denial.
type CommunityHandler struct {
	Repo MembersLoader
	Now  func() time.Time
}

// Handle evaluates one user at community level.
func (h *CommunityHandler) Handle(ctx context.Context, in CommunityInput) (CommunityResult, error) {
	if in.UserID == uuid.Nil || in.CommunityID == uuid.Nil {
		return CommunityResult{}, apperrors.ErrInvalidInput
	}
	needBits, ok := role.ParsePermissionNames(in.Need)
	if !ok {
		return CommunityResult{}, apperrors.ErrInvalidInput
	}
	denied := CommunityResult{Bits: role.PermissionSet{}.HexString(), Missing: role.MissingNames(role.PermissionSet{}, in.Need), TTLMS: defaultTTLMS}
	users := []uuid.UUID{in.UserID}
	if in.TargetUserID != uuid.Nil && in.TargetUserID != in.UserID {
		users = append(users, in.TargetUserID)
	}
	ma, err := h.Repo.LoadMembersAuthz(ctx, in.CommunityID, users)
	if errors.Is(err, postgres.ErrNotFound) {
		return denied, nil
	}
	if err != nil {
		return CommunityResult{}, err
	}
	bits, ok := evalMember(ma, in.UserID, nil, nil, now(h.Now))
	if !ok {
		bits = role.PermissionSet{}
	}
	res := CommunityResult{
		Allowed: ok && bits.Covers(needBits), IsOwner: ma.OwnerUserID == in.UserID,
		Bits: bits.HexString(), Missing: role.MissingNames(bits, in.Need),
		PolicyVersion: ma.PolicyVersion, TTLMS: defaultTTLMS,
	}
	if m := ma.Members[in.UserID]; m != nil {
		res.MemberStatus = m.Status
	}
	if in.TargetUserID != uuid.Nil {
		switch {
		case in.TargetUserID == in.UserID:
			res.CanModerate = ok
		case !ok:
			res.CanModerate = false
		default:
			res.CanModerate = role.CanModerate(res.IsOwner, topPriority(ma.Members[in.UserID]),
				topPriority(ma.Members[in.TargetUserID]), in.TargetUserID == ma.OwnerUserID)
		}
	}
	return res, nil
}

// topPriority is the member's highest granted role priority (0 = only the
// default role, or not a member).
func topPriority(m *ports.MemberAuthz) int {
	top := 0
	if m == nil {
		return top
	}
	for _, r := range m.Roles {
		if r.Priority > top {
			top = r.Priority
		}
	}
	return top
}

// RoleMembersInput is #63 GET /internal/v1/communities/{cid}/roles/{rid}/members.
type RoleMembersInput struct {
	CommunityID uuid.UUID
	RoleID      uuid.UUID
	Limit       int
}

// RoleMembersResult lists member ids; Truncated means the role has more than Limit.
type RoleMembersResult struct {
	UserIDs   []uuid.UUID
	Truncated bool
}

// RoleMembersHandler serves Notification @role fan-out (cap 500, plan N3).
type RoleMembersHandler struct {
	Repo MembersLoader
}

// Handle reads cap+1 rows to report truncation without a COUNT.
func (h *RoleMembersHandler) Handle(ctx context.Context, in RoleMembersInput) (RoleMembersResult, error) {
	if in.CommunityID == uuid.Nil || in.RoleID == uuid.Nil {
		return RoleMembersResult{}, apperrors.ErrInvalidInput
	}
	limit := in.Limit
	if limit == 0 {
		limit = MaxUsers
	}
	if limit < 0 || limit > MaxUsers {
		return RoleMembersResult{}, apperrors.ErrInvalidInput
	}
	ids, err := h.Repo.ListActiveRoleMemberIDs(ctx, in.CommunityID, in.RoleID, limit+1)
	if err != nil {
		return RoleMembersResult{}, err
	}
	res := RoleMembersResult{UserIDs: ids}
	if len(ids) > limit {
		res.UserIDs, res.Truncated = ids[:limit], true
	}
	return res, nil
}

func uniqueIDs(ids []uuid.UUID) ([]uuid.UUID, error) {
	seen := make(map[uuid.UUID]struct{}, len(ids))
	out := make([]uuid.UUID, 0, len(ids))
	for _, id := range ids {
		if id == uuid.Nil {
			return nil, apperrors.ErrInvalidInput
		}
		if _, dup := seen[id]; dup {
			continue
		}
		seen[id] = struct{}{}
		out = append(out, id)
	}
	return out, nil
}
