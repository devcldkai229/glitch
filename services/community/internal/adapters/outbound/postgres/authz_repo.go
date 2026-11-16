package postgres

import (
	"context"

	"github.com/devcldkai229/glitch/services/community/internal/domain/role"
	"github.com/devcldkai229/glitch/services/community/internal/ports"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// Every statement below resolves "the communities of these channels" through the
// same PK probe on community.channels, so the four queries can run as one
// pipelined pgx.Batch (1 RTT) without depending on each other's results.
//
// Access paths (00003/00004/00007):
//   - channels:     PK(id) via id = ANY($1)
//   - memberships:  uq_community_memberships_community_user (community_id, user_id)
//   - default role: uq_community_roles_default (community_id) WHERE is_default
//   - grants:       uq_membership_role_grants_membership_role (membership_id, role_id)
//   - overrides:    uq_channel_permission_overrides_channel_principal (channel_id, …) prefix,
//     then PK probes on memberships/roles and idx_membership_role_grants_role_membership
//     to keep only rows that target the caller (≤ MaxOverridesPerChannel per channel).
//
// Exported so integration tests EXPLAIN the exact statements that run.
const (
	AuthzBatchChannelsSQL = `
		SELECT id, community_id, visibility, state, channel_type, permission_version, slowmode_seconds
		FROM community.channels
		WHERE id = ANY($1) AND state <> 'DELETED'`

	AuthzBatchMembershipsSQL = `
		SELECT m.community_id, m.id, m.status, m.banned_until, m.muted_until, m.roles_version,
		       c.owner_user_id, c.state, c.policy_version
		FROM community.community_memberships m
		JOIN community.communities c ON c.id = m.community_id
		WHERE m.user_id = $2 AND c.deleted_at IS NULL
		  AND m.community_id IN (
		      SELECT ch.community_id FROM community.channels ch
		      WHERE ch.id = ANY($1) AND ch.state <> 'DELETED')`

	AuthzBatchRolesSQL = `
		WITH comm AS (
		    SELECT DISTINCT ch.community_id FROM community.channels ch
		    WHERE ch.id = ANY($1) AND ch.state <> 'DELETED')
		SELECT r.community_id, r.id, r.allow_bits, r.deny_bits, r.is_default, r.priority
		FROM community.community_roles r
		JOIN comm ON comm.community_id = r.community_id
		WHERE r.is_default
		UNION ALL
		SELECT r.community_id, r.id, r.allow_bits, r.deny_bits, r.is_default, r.priority
		FROM comm
		JOIN community.community_memberships m ON m.community_id = comm.community_id AND m.user_id = $2
		JOIN community.membership_role_grants g ON g.membership_id = m.id
		JOIN community.community_roles r ON r.id = g.role_id
		WHERE g.expires_at IS NULL OR g.expires_at > now()`

	AuthzBatchOverridesSQL = `
		SELECT o.channel_id, o.principal_type, o.principal_id, o.allow_bits, o.deny_bits
		FROM community.channel_permission_overrides o
		WHERE o.channel_id = ANY($1) AND (
		    (o.principal_type = 'MEMBER' AND EXISTS (
		        SELECT 1 FROM community.community_memberships m
		        WHERE m.id = o.principal_id AND m.user_id = $2))
		    OR (o.principal_type = 'ROLE' AND (
		        EXISTS (
		            SELECT 1 FROM community.community_roles r
		            WHERE r.id = o.principal_id AND r.is_default)
		        OR EXISTS (
		            SELECT 1 FROM community.membership_role_grants g
		            JOIN community.community_memberships m ON m.id = g.membership_id
		            WHERE g.role_id = o.principal_id AND m.user_id = $2
		              AND (g.expires_at IS NULL OR g.expires_at > now())))))`
)

// LoadAuthzBatch implements ports.CommunityRepository (#57/#58).
func (r *CommunityRepo) LoadAuthzBatch(ctx context.Context, userID uuid.UUID, channelIDs []uuid.UUID) (ports.AuthzBatch, error) {
	out := ports.AuthzBatch{
		Channels:    make(map[uuid.UUID]role.ChannelEval, len(channelIDs)),
		Communities: make(map[uuid.UUID]*ports.CommunityAuthz, 1),
		Overrides:   make(map[uuid.UUID][]role.ChannelOverride),
	}
	if len(channelIDs) == 0 {
		return out, nil
	}

	batch := &pgx.Batch{}
	batch.Queue(AuthzBatchChannelsSQL, channelIDs)
	batch.Queue(AuthzBatchMembershipsSQL, channelIDs, userID)
	batch.Queue(AuthzBatchRolesSQL, channelIDs, userID)
	batch.Queue(AuthzBatchOverridesSQL, channelIDs, userID)

	br := r.pool.SendBatch(ctx, batch)
	defer br.Close()

	if err := scanAuthzChannels(br, out.Channels); err != nil {
		return ports.AuthzBatch{}, err
	}
	if err := scanAuthzMemberships(br, out.Communities); err != nil {
		return ports.AuthzBatch{}, err
	}
	if err := scanAuthzRoles(br, out.Communities); err != nil {
		return ports.AuthzBatch{}, err
	}
	if err := scanAuthzOverrides(br, out.Overrides); err != nil {
		return ports.AuthzBatch{}, err
	}
	return out, nil
}

func scanAuthzChannels(br pgx.BatchResults, dst map[uuid.UUID]role.ChannelEval) error {
	rows, err := br.Query()
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var ch role.ChannelEval
		if err := rows.Scan(&ch.ID, &ch.CommunityID, &ch.Visibility, &ch.State, &ch.ChannelType,
			&ch.PermissionVersion, &ch.SlowmodeSeconds); err != nil {
			return err
		}
		dst[ch.ID] = ch
	}
	return rows.Err()
}

func scanAuthzMemberships(br pgx.BatchResults, dst map[uuid.UUID]*ports.CommunityAuthz) error {
	rows, err := br.Query()
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var communityID uuid.UUID
		ca := &ports.CommunityAuthz{}
		if err := rows.Scan(&communityID, &ca.MembershipID, &ca.MemberStatus, &ca.BannedUntil, &ca.MutedUntil,
			&ca.RolesVersion, &ca.OwnerUserID, &ca.CommunityState, &ca.PolicyVersion); err != nil {
			return err
		}
		dst[communityID] = ca
	}
	return rows.Err()
}

// scanAuthzRoles attaches roles to memberships already loaded; roles of
// communities where the caller is not a member are dropped (never evaluated).
func scanAuthzRoles(br pgx.BatchResults, dst map[uuid.UUID]*ports.CommunityAuthz) error {
	rows, err := br.Query()
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var communityID uuid.UUID
		var er role.EvalRole
		if err := rows.Scan(&communityID, &er.ID, &er.Allow, &er.Deny, &er.IsDefault, &er.Priority); err != nil {
			return err
		}
		if ca := dst[communityID]; ca != nil {
			ca.Roles = append(ca.Roles, er)
		}
	}
	return rows.Err()
}

func scanAuthzOverrides(br pgx.BatchResults, dst map[uuid.UUID][]role.ChannelOverride) error {
	rows, err := br.Query()
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var channelID uuid.UUID
		var o role.ChannelOverride
		if err := rows.Scan(&channelID, &o.PrincipalType, &o.PrincipalID, &o.Allow, &o.Deny); err != nil {
			return err
		}
		dst[channelID] = append(dst[channelID], o)
	}
	return rows.Err()
}

// ListActiveCommunityIDs implements ports.CommunityRepository (#60).
// Access path: idx_community_memberships_user_status_joined (user_id, status, joined_at DESC)
// already yields joined_at order (no Sort node); communities by PK.
func (r *CommunityRepo) ListActiveCommunityIDs(ctx context.Context, userID uuid.UUID) ([]uuid.UUID, error) {
	rows, err := r.pool.Query(ctx, `
		SELECT m.community_id
		FROM community.community_memberships m
		JOIN community.communities c ON c.id = m.community_id
		WHERE m.user_id = $1 AND m.status = 'ACTIVE' AND c.deleted_at IS NULL
		ORDER BY m.joined_at DESC
		LIMIT 200`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]uuid.UUID, 0, 16)
	for rows.Next() {
		var id uuid.UUID
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		out = append(out, id)
	}
	return out, rows.Err()
}
