package postgres

import (
	"context"
	"fmt"
	"time"

	"github.com/devcldkai229/glitch/services/community/internal/domain/role"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// maxJoinApprovers bounds the fan-out of one join request notification.
const maxJoinApprovers = 25

// joinApprovers lists who may resolve a PENDING join request: the owner, then
// ACTIVE members whose base permissions (same EvaluateBase as
// resolvejoinrequest) include MANAGE_MEMBERS. It runs inside the join/redeem
// transaction, so the list matches the state the event describes.
func joinApprovers(ctx context.Context, tx pgx.Tx, communityID uuid.UUID, now time.Time) ([]string, error) {
	var owner uuid.UUID
	if err := tx.QueryRow(ctx, `SELECT owner_user_id FROM community.communities WHERE id = $1`, communityID).Scan(&owner); err != nil {
		return nil, fmt.Errorf("postgres: approvers owner: %w", err)
	}
	// Candidates hold at least one live role grant; @everyone alone cannot
	// approve unless the default role itself grants MANAGE_MEMBERS (checked below).
	rows, err := tx.Query(ctx, `
		SELECT m.user_id, r.allow_bits, r.deny_bits
		FROM community.community_memberships m
		JOIN community.community_roles r ON r.community_id = m.community_id
		LEFT JOIN community.membership_role_grants g
		       ON g.membership_id = m.id AND g.role_id = r.id
		      AND (g.expires_at IS NULL OR g.expires_at > $2)
		WHERE m.community_id = $1 AND m.status = 'ACTIVE' AND m.user_id <> $3
		  AND (r.is_default OR g.id IS NOT NULL)
		  AND EXISTS (
		        SELECT 1 FROM community.membership_role_grants g2
		        WHERE g2.membership_id = m.id AND (g2.expires_at IS NULL OR g2.expires_at > $2))
		ORDER BY m.user_id`, communityID, now, owner)
	if err != nil {
		return nil, fmt.Errorf("postgres: approvers roles: %w", err)
	}
	defer rows.Close()
	byUser := map[uuid.UUID][]role.RoleBits{}
	var order []uuid.UUID
	for rows.Next() {
		var uid uuid.UUID
		var allow, deny role.PermissionSet
		if err := rows.Scan(&uid, &allow, &deny); err != nil {
			return nil, err
		}
		if _, seen := byUser[uid]; !seen {
			order = append(order, uid)
		}
		byUser[uid] = append(byUser[uid], role.RoleBits{Allow: allow, Deny: deny})
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	out := []string{owner.String()}
	for _, uid := range order {
		if len(out) >= maxJoinApprovers {
			break
		}
		if role.EvaluateBase(owner, uid, byUser[uid]).Has(role.BitManageMembers) {
			out = append(out, uid.String())
		}
	}
	return out, nil
}
