package postgres

import (
	"context"
	"errors"

	"github.com/devcldkai229/glitch/services/community/internal/domain/role"
	"github.com/devcldkai229/glitch/services/community/internal/ports"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// Many-users authorization loads (#64 check-users, #65 community-check) and the
// role member list (#63). One community, up to MaxAuthzUsers users, one pgx.Batch.
//
// Access paths:
//   - community:     PK(id)
//   - memberships:   uq_community_memberships_community_user (community_id, user_id), user_id = ANY
//   - default roles: uq_community_roles_default (community_id) WHERE is_default
//   - grants:        uq_membership_role_grants_membership_role (membership_id, role_id) prefix per membership
//   - overrides:     uq_channel_permission_overrides_channel_principal (channel_id, …) prefix
//   - role members:  idx_membership_role_grants_role_membership (role_id, membership_id), memberships by PK
const (
	MembersAuthzCommunitySQL = `
		SELECT owner_user_id, state, policy_version
		FROM community.communities WHERE id = $1 AND deleted_at IS NULL`

	MembersAuthzMembershipsSQL = `
		SELECT user_id, id, status, banned_until, muted_until, roles_version
		FROM community.community_memberships
		WHERE community_id = $1 AND user_id = ANY($2)`

	MembersAuthzDefaultRolesSQL = `
		SELECT id, allow_bits, deny_bits, is_default, priority
		FROM community.community_roles WHERE community_id = $1 AND is_default`

	MembersAuthzGrantedRolesSQL = `
		SELECT m.user_id, r.id, r.allow_bits, r.deny_bits, r.is_default, r.priority
		FROM community.community_memberships m
		JOIN community.membership_role_grants g ON g.membership_id = m.id
		JOIN community.community_roles r ON r.id = g.role_id
		WHERE m.community_id = $1 AND m.user_id = ANY($2) AND m.status = 'ACTIVE'
		  AND (g.expires_at IS NULL OR g.expires_at > now())`

	ChannelOverridesSQL = `
		SELECT c.id, c.community_id, c.visibility, c.state, c.channel_type, c.permission_version, c.slowmode_seconds,
		       o.principal_type, o.principal_id, o.allow_bits, o.deny_bits
		FROM community.channels c
		LEFT JOIN community.channel_permission_overrides o ON o.channel_id = c.id
		WHERE c.id = $1 AND c.state <> 'DELETED'`

	// RoleMembersSQL returns ACTIVE members holding the role, at most $3 rows
	// (the caller asks for cap+1 to detect "too large"). The role must belong to
	// the community, so a role id from another tenant returns nothing.
	RoleMembersSQL = `
		SELECT m.user_id
		FROM community.membership_role_grants g
		JOIN community.community_memberships m ON m.id = g.membership_id
		WHERE g.role_id = $2 AND g.community_id = $1
		  AND m.status = 'ACTIVE' AND (g.expires_at IS NULL OR g.expires_at > now())
		ORDER BY g.membership_id
		LIMIT $3`
)

// LoadMembersAuthz loads one community and the given users' memberships and roles.
// ErrNotFound when the community does not exist or is deleted.
func (r *CommunityRepo) LoadMembersAuthz(ctx context.Context, communityID uuid.UUID, userIDs []uuid.UUID) (ports.MembersAuthz, error) {
	out := ports.MembersAuthz{Members: make(map[uuid.UUID]*ports.MemberAuthz, len(userIDs))}
	batch := &pgx.Batch{}
	batch.Queue(MembersAuthzCommunitySQL, communityID)
	batch.Queue(MembersAuthzMembershipsSQL, communityID, userIDs)
	batch.Queue(MembersAuthzDefaultRolesSQL, communityID)
	batch.Queue(MembersAuthzGrantedRolesSQL, communityID, userIDs)
	br := r.pool.SendBatch(ctx, batch)
	defer br.Close()

	err := br.QueryRow().Scan(&out.OwnerUserID, &out.CommunityState, &out.PolicyVersion)
	if errors.Is(err, pgx.ErrNoRows) {
		return ports.MembersAuthz{}, ErrNotFound
	}
	if err != nil {
		return ports.MembersAuthz{}, err
	}
	out.CommunityID = communityID

	rows, err := br.Query()
	if err != nil {
		return ports.MembersAuthz{}, err
	}
	for rows.Next() {
		var uid uuid.UUID
		m := &ports.MemberAuthz{}
		if err := rows.Scan(&uid, &m.MembershipID, &m.Status, &m.BannedUntil, &m.MutedUntil, &m.RolesVersion); err != nil {
			rows.Close()
			return ports.MembersAuthz{}, err
		}
		out.Members[uid] = m
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return ports.MembersAuthz{}, err
	}

	rows, err = br.Query()
	if err != nil {
		return ports.MembersAuthz{}, err
	}
	for rows.Next() {
		var er role.EvalRole
		if err := rows.Scan(&er.ID, &er.Allow, &er.Deny, &er.IsDefault, &er.Priority); err != nil {
			rows.Close()
			return ports.MembersAuthz{}, err
		}
		out.DefaultRoles = append(out.DefaultRoles, er)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return ports.MembersAuthz{}, err
	}

	rows, err = br.Query()
	if err != nil {
		return ports.MembersAuthz{}, err
	}
	defer rows.Close()
	for rows.Next() {
		var uid uuid.UUID
		var er role.EvalRole
		if err := rows.Scan(&uid, &er.ID, &er.Allow, &er.Deny, &er.IsDefault, &er.Priority); err != nil {
			return ports.MembersAuthz{}, err
		}
		if m := out.Members[uid]; m != nil {
			m.Roles = append(m.Roles, er)
		}
	}
	return out, rows.Err()
}

// LoadChannelOverrides loads a (non-deleted) channel and every override on it.
func (r *CommunityRepo) LoadChannelOverrides(ctx context.Context, channelID uuid.UUID) (role.ChannelEval, []role.ChannelOverride, error) {
	rows, err := r.pool.Query(ctx, ChannelOverridesSQL, channelID)
	if err != nil {
		return role.ChannelEval{}, nil, err
	}
	defer rows.Close()
	var ch role.ChannelEval
	var overrides []role.ChannelOverride
	found := false
	for rows.Next() {
		var pt *string
		var pid *uuid.UUID
		var allow, deny *role.PermissionSet
		if err := rows.Scan(&ch.ID, &ch.CommunityID, &ch.Visibility, &ch.State, &ch.ChannelType,
			&ch.PermissionVersion, &ch.SlowmodeSeconds, &pt, &pid, &allow, &deny); err != nil {
			return role.ChannelEval{}, nil, err
		}
		found = true
		if pt != nil && pid != nil && allow != nil && deny != nil {
			overrides = append(overrides, role.ChannelOverride{PrincipalType: *pt, PrincipalID: *pid, Allow: *allow, Deny: *deny})
		}
	}
	if err := rows.Err(); err != nil {
		return role.ChannelEval{}, nil, err
	}
	if !found {
		return role.ChannelEval{}, nil, ErrNotFound
	}
	return ch, overrides, nil
}

// ListActiveRoleMemberIDs returns up to limit ACTIVE member user ids of a role
// (#63, Notification @role fan-out; the paged UI list is ListRoleMembers).
func (r *CommunityRepo) ListActiveRoleMemberIDs(ctx context.Context, communityID, roleID uuid.UUID, limit int) ([]uuid.UUID, error) {
	rows, err := r.pool.Query(ctx, RoleMembersSQL, communityID, roleID, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]uuid.UUID, 0)
	for rows.Next() {
		var id uuid.UUID
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		out = append(out, id)
	}
	return out, rows.Err()
}
