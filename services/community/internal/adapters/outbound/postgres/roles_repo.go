package postgres

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/devcldkai229/glitch/services/community/internal/application/apperrors"
	"github.com/devcldkai229/glitch/services/community/internal/ports"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// ListRoles returns all roles ordered by priority DESC, id (≤250).
func (r *CommunityRepo) ListRoles(ctx context.Context, communityID uuid.UUID) ([]ports.RoleRow, int64, error) {
	var policyVersion int64
	err := r.pool.QueryRow(ctx, `
		SELECT policy_version FROM community.communities
		WHERE id = $1 AND deleted_at IS NULL`, communityID,
	).Scan(&policyVersion)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, 0, ErrNotFound
		}
		return nil, 0, err
	}
	rows, err := r.pool.Query(ctx, `
		SELECT id, name, priority, allow_bits, deny_bits, is_default, is_managed, color_hex, version
		FROM community.community_roles
		WHERE community_id = $1
		ORDER BY priority DESC, id
		LIMIT $2`, communityID, apperrors.MaxRolesPerCommunity)
	if err != nil {
		return nil, 0, fmt.Errorf("postgres: list roles: %w", err)
	}
	defer rows.Close()
	out := make([]ports.RoleRow, 0, 16)
	for rows.Next() {
		var row ports.RoleRow
		if err := rows.Scan(
			&row.ID, &row.Name, &row.Priority, &row.AllowBits, &row.DenyBits,
			&row.IsDefault, &row.IsManaged, &row.ColorHex, &row.Version,
		); err != nil {
			return nil, 0, err
		}
		out = append(out, row)
	}
	return out, policyVersion, rows.Err()
}

// GetRole loads one role by id within a community.
func (r *CommunityRepo) GetRole(ctx context.Context, communityID, roleID uuid.UUID) (ports.RoleRow, error) {
	var row ports.RoleRow
	err := r.pool.QueryRow(ctx, `
		SELECT id, name, priority, allow_bits, deny_bits, is_default, is_managed, color_hex, version
		FROM community.community_roles
		WHERE id = $1 AND community_id = $2`, roleID, communityID,
	).Scan(
		&row.ID, &row.Name, &row.Priority, &row.AllowBits, &row.DenyBits,
		&row.IsDefault, &row.IsManaged, &row.ColorHex, &row.Version,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return ports.RoleRow{}, ErrNotFound
		}
		return ports.RoleRow{}, err
	}
	return row, nil
}

// CreateRole inserts a custom role and bumps policy_version.
func (r *CommunityRepo) CreateRole(ctx context.Context, in ports.CreateRoleInput) (ports.RoleRow, error) {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return ports.RoleRow{}, err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	now := in.Now
	if now.IsZero() {
		now = time.Now().UTC()
	}

	var n int
	err = tx.QueryRow(ctx, `
		SELECT count(*)::int FROM community.community_roles WHERE community_id = $1`, in.CommunityID,
	).Scan(&n)
	if err != nil {
		return ports.RoleRow{}, err
	}
	if n >= apperrors.MaxRolesPerCommunity {
		return ports.RoleRow{}, ErrQuotaExceeded
	}

	// P9: lock community before insert for policy_version bump.
	var pv int64
	err = tx.QueryRow(ctx, `
		SELECT policy_version FROM community.communities
		WHERE id = $1 AND deleted_at IS NULL
		FOR UPDATE`, in.CommunityID,
	).Scan(&pv)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return ports.RoleRow{}, ErrNotFound
		}
		return ports.RoleRow{}, err
	}

	roleID := in.RoleID
	if roleID == uuid.Nil {
		roleID = uuid.Must(uuid.NewV7())
	}
	_, err = tx.Exec(ctx, `
		INSERT INTO community.community_roles (
			id, community_id, name, priority, allow_bits, deny_bits,
			is_default, is_managed, color_hex, created_at, updated_at, version
		) VALUES (
			$1,$2,$3,$4,$5::bit(128),$6::bit(128),false,false,$7,$8,$8,1
		)`,
		roleID, in.CommunityID, in.Name, in.Priority,
		in.AllowBits.BitString(), in.DenyBits.BitString(), in.ColorHex, now,
	)
	if err != nil {
		if isUniqueViolation(err) {
			return ports.RoleRow{}, ErrRoleNameTaken
		}
		return ports.RoleRow{}, fmt.Errorf("postgres: create role: %w", err)
	}

	err = tx.QueryRow(ctx, `
		UPDATE community.communities
		   SET policy_version = policy_version + 1, updated_at = $2
		 WHERE id = $1
		 RETURNING policy_version`, in.CommunityID, now,
	).Scan(&pv)
	if err != nil {
		return ports.RoleRow{}, fmt.Errorf("postgres: create role policy: %w", err)
	}

	_, err = tx.Exec(ctx, `
		INSERT INTO community.access_policy_audit (
			id, community_id, resource_type, resource_id, actor_user_id, action, policy_version, created_at
		) VALUES ($1, $2, 'ROLE', $3, $4, 'role.created', $5, $6)`,
		in.AuditID, in.CommunityID, roleID, in.ActorUserID, pv, now,
	)
	if err != nil {
		return ports.RoleRow{}, fmt.Errorf("postgres: create role audit: %w", err)
	}
	payload, _ := json.Marshal(map[string]any{
		"community_id": in.CommunityID.String(), "role_id": roleID.String(),
		"policy_version": pv,
	})
	_, err = tx.Exec(ctx, `
		INSERT INTO community.outbox_events (
			event_id, aggregate_type, aggregate_id, aggregate_version, event_type,
			schema_version, occurred_at, created_at, payload, next_attempt_at, traceparent
		) VALUES ($1, 'role', $2, 1, 'role.created', 1, $3, $3, $4::jsonb, $3, $5)`,
		in.OutboxID, roleID, now, string(payload), traceOf(ctx),
	)
	if err != nil {
		return ports.RoleRow{}, fmt.Errorf("postgres: create role outbox: %w", err)
	}
	if err := tx.Commit(ctx); err != nil {
		return ports.RoleRow{}, err
	}
	return ports.RoleRow{
		ID: roleID, Name: in.Name, Priority: in.Priority,
		AllowBits: in.AllowBits, DenyBits: in.DenyBits,
		ColorHex: in.ColorHex, Version: 1,
	}, nil
}

// PatchRole updates mutable role fields with OCC and bumps policy_version.
// Lock order P9: role then community.
func (r *CommunityRepo) PatchRole(ctx context.Context, in ports.PatchRoleInput) (ports.RoleRow, error) {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return ports.RoleRow{}, err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	now := in.Now
	if now.IsZero() {
		now = time.Now().UTC()
	}

	var row ports.RoleRow
	err = tx.QueryRow(ctx, `
		SELECT id, name, priority, allow_bits, deny_bits, is_default, is_managed, color_hex, version
		FROM community.community_roles
		WHERE id = $1 AND community_id = $2
		FOR UPDATE`, in.RoleID, in.CommunityID,
	).Scan(
		&row.ID, &row.Name, &row.Priority, &row.AllowBits, &row.DenyBits,
		&row.IsDefault, &row.IsManaged, &row.ColorHex, &row.Version,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return ports.RoleRow{}, ErrNotFound
		}
		return ports.RoleRow{}, err
	}
	if row.Version != in.ExpectedVersion {
		return ports.RoleRow{}, ErrVersionConflict
	}
	// is_default / is_managed flags are immutable (never written). Default role:
	// name stays @everyone; priority stays 0; bits/color may change.
	if row.IsDefault {
		if in.SetName && in.Name != "@everyone" {
			return ports.RoleRow{}, ErrInvalidState
		}
		if in.SetPriority && in.Priority != 0 {
			return ports.RoleRow{}, ErrInvalidState
		}
	}

	if in.SetName {
		row.Name = in.Name
	}
	if in.SetPriority {
		row.Priority = in.Priority
	}
	if in.SetColor {
		row.ColorHex = in.ColorHex
	}
	if in.SetAllow {
		row.AllowBits = in.AllowBits
	}
	if in.SetDeny {
		row.DenyBits = in.DenyBits
	}

	tag, err := tx.Exec(ctx, `
		UPDATE community.community_roles
		   SET name = $3, priority = $4, allow_bits = $5::bit(128), deny_bits = $6::bit(128),
		       color_hex = $7, version = version + 1, updated_at = $8
		 WHERE id = $1 AND community_id = $2 AND version = $9`,
		in.RoleID, in.CommunityID, row.Name, row.Priority,
		row.AllowBits.BitString(), row.DenyBits.BitString(), row.ColorHex, now, in.ExpectedVersion,
	)
	if err != nil {
		if isUniqueViolation(err) {
			return ports.RoleRow{}, ErrRoleNameTaken
		}
		return ports.RoleRow{}, fmt.Errorf("postgres: patch role: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return ports.RoleRow{}, ErrVersionConflict
	}
	row.Version = in.ExpectedVersion + 1

	var pv int64
	err = tx.QueryRow(ctx, `
		UPDATE community.communities
		   SET policy_version = policy_version + 1, updated_at = $2
		 WHERE id = $1
		 RETURNING policy_version`, in.CommunityID, now,
	).Scan(&pv)
	if err != nil {
		return ports.RoleRow{}, fmt.Errorf("postgres: patch role policy: %w", err)
	}

	_, err = tx.Exec(ctx, `
		INSERT INTO community.access_policy_audit (
			id, community_id, resource_type, resource_id, actor_user_id, action, policy_version, created_at
		) VALUES ($1, $2, 'ROLE', $3, $4, 'role.updated', $5, $6)`,
		in.AuditID, in.CommunityID, in.RoleID, in.ActorUserID, pv, now,
	)
	if err != nil {
		return ports.RoleRow{}, fmt.Errorf("postgres: patch role audit: %w", err)
	}
	payload, _ := json.Marshal(map[string]any{
		"community_id": in.CommunityID.String(), "role_id": in.RoleID.String(),
		"policy_version": pv,
	})
	_, err = tx.Exec(ctx, `
		INSERT INTO community.outbox_events (
			event_id, aggregate_type, aggregate_id, aggregate_version, event_type,
			schema_version, occurred_at, created_at, payload, next_attempt_at, traceparent
		) VALUES ($1, 'role', $2, 1, 'role.updated', 1, $3, $3, $4::jsonb, $3, $5)`,
		in.OutboxID, in.RoleID, now, string(payload), traceOf(ctx),
	)
	if err != nil {
		return ports.RoleRow{}, fmt.Errorf("postgres: patch role outbox: %w", err)
	}
	if err := tx.Commit(ctx); err != nil {
		return ports.RoleRow{}, err
	}
	return row, nil
}

// DeleteRole implements §5.8 sync delete of role + grants + ROLE overrides.
// Lock order P9: role then community.
func (r *CommunityRepo) DeleteRole(ctx context.Context, in ports.DeleteRoleInput) error {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	now := in.Now
	if now.IsZero() {
		now = time.Now().UTC()
	}

	var priority int
	var isManaged, isDefault bool
	err = tx.QueryRow(ctx, `
		SELECT priority, is_managed, is_default FROM community.community_roles
		WHERE id = $1 AND community_id = $2
		FOR UPDATE`, in.RoleID, in.CommunityID,
	).Scan(&priority, &isManaged, &isDefault)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		}
		return err
	}
	if isDefault || isManaged {
		return ErrInvalidState
	}
	_ = priority // hierarchy checked in use case before TX

	_, err = tx.Exec(ctx, `
		DELETE FROM community.channel_permission_overrides
		WHERE community_id = $1 AND principal_type = 'ROLE' AND principal_id = $2`,
		in.CommunityID, in.RoleID,
	)
	if err != nil {
		return fmt.Errorf("postgres: delete role overrides: %w", err)
	}
	_, err = tx.Exec(ctx, `
		DELETE FROM community.membership_role_grants WHERE role_id = $1`, in.RoleID,
	)
	if err != nil {
		return fmt.Errorf("postgres: delete role grants: %w", err)
	}
	tag, err := tx.Exec(ctx, `
		DELETE FROM community.community_roles WHERE id = $1 AND community_id = $2`,
		in.RoleID, in.CommunityID,
	)
	if err != nil {
		return fmt.Errorf("postgres: delete role: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}

	var pv int64
	err = tx.QueryRow(ctx, `
		UPDATE community.communities
		   SET policy_version = policy_version + 1, updated_at = $2
		 WHERE id = $1
		 RETURNING policy_version`, in.CommunityID, now,
	).Scan(&pv)
	if err != nil {
		return fmt.Errorf("postgres: delete role policy: %w", err)
	}

	_, err = tx.Exec(ctx, `
		INSERT INTO community.access_policy_audit (
			id, community_id, resource_type, resource_id, actor_user_id, action, policy_version, created_at
		) VALUES ($1, $2, 'ROLE', $3, $4, 'role.deleted', $5, $6)`,
		in.AuditID, in.CommunityID, in.RoleID, in.ActorUserID, pv, now,
	)
	if err != nil {
		return fmt.Errorf("postgres: delete role audit: %w", err)
	}
	payload, _ := json.Marshal(map[string]any{
		"community_id": in.CommunityID.String(), "role_id": in.RoleID.String(),
		"policy_version": pv,
	})
	_, err = tx.Exec(ctx, `
		INSERT INTO community.outbox_events (
			event_id, aggregate_type, aggregate_id, aggregate_version, event_type,
			schema_version, occurred_at, created_at, payload, next_attempt_at, traceparent
		) VALUES ($1, 'role', $2, 1, 'role.deleted', 1, $3, $3, $4::jsonb, $3, $5)`,
		in.OutboxID, in.RoleID, now, string(payload), traceOf(ctx),
	)
	if err != nil {
		return fmt.Errorf("postgres: delete role outbox: %w", err)
	}
	return tx.Commit(ctx)
}

// ReorderRoles bulk-updates priorities with per-row OCC in one TX.
func (r *CommunityRepo) ReorderRoles(ctx context.Context, in ports.ReorderRolesInput) error {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	now := in.Now
	if now.IsZero() {
		now = time.Now().UTC()
	}

	for _, item := range in.Items {
		var isDefault bool
		var curPriority int
		err = tx.QueryRow(ctx, `
			SELECT is_default, priority FROM community.community_roles
			WHERE id = $1 AND community_id = $2
			FOR UPDATE`, item.RoleID, in.CommunityID,
		).Scan(&isDefault, &curPriority)
		if err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return ErrNotFound
			}
			return err
		}
		if isDefault && item.Priority != 0 {
			return ErrInvalidState
		}
		if !in.ActorIsOwner && (curPriority >= in.ActorTop || item.Priority >= in.ActorTop) {
			return ErrHierarchy
		}
		tag, err := tx.Exec(ctx, `
			UPDATE community.community_roles
			   SET priority = $3, version = version + 1, updated_at = $4
			 WHERE id = $1 AND community_id = $2 AND version = $5`,
			item.RoleID, in.CommunityID, item.Priority, now, item.ExpectedVersion,
		)
		if err != nil {
			return fmt.Errorf("postgres: reorder role: %w", err)
		}
		if tag.RowsAffected() == 0 {
			return ErrVersionConflict
		}
	}

	var pv int64
	err = tx.QueryRow(ctx, `
		UPDATE community.communities
		   SET policy_version = policy_version + 1, updated_at = $2
		 WHERE id = $1
		 RETURNING policy_version`, in.CommunityID, now,
	).Scan(&pv)
	if err != nil {
		return fmt.Errorf("postgres: reorder policy: %w", err)
	}

	_, err = tx.Exec(ctx, `
		INSERT INTO community.access_policy_audit (
			id, community_id, resource_type, resource_id, actor_user_id, action, policy_version, created_at
		) VALUES ($1, $2, 'COMMUNITY', $2, $3, 'role.reordered', $4, $5)`,
		in.AuditID, in.CommunityID, in.ActorUserID, pv, now,
	)
	if err != nil {
		return fmt.Errorf("postgres: reorder audit: %w", err)
	}
	payload, _ := json.Marshal(map[string]any{
		"community_id": in.CommunityID.String(), "policy_version": pv, "count": len(in.Items),
	})
	_, err = tx.Exec(ctx, `
		INSERT INTO community.outbox_events (
			event_id, aggregate_type, aggregate_id, aggregate_version, event_type,
			schema_version, occurred_at, created_at, payload, next_attempt_at, traceparent
		) VALUES ($1, 'community', $2, 1, 'role.reordered', 1, $3, $3, $4::jsonb, $3, $5)`,
		in.OutboxID, in.CommunityID, now, string(payload), traceOf(ctx),
	)
	if err != nil {
		return fmt.Errorf("postgres: reorder outbox: %w", err)
	}
	return tx.Commit(ctx)
}

// GrantRole assigns a role to an ACTIVE member (idempotent ON CONFLICT DO NOTHING).
func (r *CommunityRepo) GrantRole(ctx context.Context, in ports.GrantRoleInput) (bool, error) {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return false, err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	now := in.Now
	if now.IsZero() {
		now = time.Now().UTC()
	}

	var mid uuid.UUID
	var status string
	err = tx.QueryRow(ctx, `
		SELECT id, status FROM community.community_memberships
		WHERE community_id = $1 AND user_id = $2
		FOR UPDATE`, in.CommunityID, in.UserID,
	).Scan(&mid, &status)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return false, ErrNotMember
		}
		return false, err
	}
	if status != "ACTIVE" {
		return false, ErrNotMember
	}

	var isDefault bool
	err = tx.QueryRow(ctx, `
		SELECT is_default FROM community.community_roles
		WHERE id = $1 AND community_id = $2`, in.RoleID, in.CommunityID,
	).Scan(&isDefault)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return false, ErrNotFound
		}
		return false, err
	}
	if isDefault {
		return false, ErrInvalidState
	}

	grantID := in.GrantID
	if grantID == uuid.Nil {
		grantID = uuid.Must(uuid.NewV7())
	}
	tag, err := tx.Exec(ctx, `
		INSERT INTO community.membership_role_grants (
			id, community_id, membership_id, role_id, granted_by_user_id,
			granted_at, expires_at, created_at, updated_at, version
		) VALUES ($1,$2,$3,$4,$5,$6,$7,$6,$6,1)
		ON CONFLICT (membership_id, role_id) DO NOTHING`,
		grantID, in.CommunityID, mid, in.RoleID, in.ActorUserID, now, in.ExpiresAt,
	)
	if err != nil {
		return false, fmt.Errorf("postgres: grant role: %w", err)
	}
	created := tag.RowsAffected() > 0
	if created {
		_, err = tx.Exec(ctx, `
			UPDATE community.community_memberships
			   SET roles_version = roles_version + 1, updated_at = $2
			 WHERE id = $1`, mid, now,
		)
		if err != nil {
			return false, fmt.Errorf("postgres: grant roles_version: %w", err)
		}
		_, err = tx.Exec(ctx, `
			INSERT INTO community.access_policy_audit (
				id, community_id, resource_type, resource_id, actor_user_id, action, policy_version, created_at
			) VALUES ($1, $2, 'MEMBERSHIP', $3, $4, 'member.roles_changed', 0, $5)`,
			in.AuditID, in.CommunityID, mid, in.ActorUserID, now,
		)
		if err != nil {
			return false, fmt.Errorf("postgres: grant audit: %w", err)
		}
		payload, _ := json.Marshal(map[string]any{
			"community_id": in.CommunityID.String(), "user_id": in.UserID.String(),
			"membership_id": mid.String(), "role_id": in.RoleID.String(), "action": "granted",
		})
		_, err = tx.Exec(ctx, `
			INSERT INTO community.outbox_events (
				event_id, aggregate_type, aggregate_id, aggregate_version, event_type,
				schema_version, occurred_at, created_at, payload, next_attempt_at, traceparent
			) VALUES ($1, 'membership', $2, 1, 'member.roles_changed', 1, $3, $3, $4::jsonb, $3, $5)`,
			in.OutboxID, mid, now, string(payload), traceOf(ctx),
		)
		if err != nil {
			return false, fmt.Errorf("postgres: grant outbox: %w", err)
		}
	}
	if err := tx.Commit(ctx); err != nil {
		return false, err
	}
	return created, nil
}

// RevokeRole removes a grant and bumps roles_version.
func (r *CommunityRepo) RevokeRole(ctx context.Context, in ports.RevokeRoleInput) error {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	now := in.Now
	if now.IsZero() {
		now = time.Now().UTC()
	}

	var mid uuid.UUID
	var status string
	err = tx.QueryRow(ctx, `
		SELECT id, status FROM community.community_memberships
		WHERE community_id = $1 AND user_id = $2
		FOR UPDATE`, in.CommunityID, in.UserID,
	).Scan(&mid, &status)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotMember
		}
		return err
	}
	if status != "ACTIVE" {
		return ErrNotMember
	}

	tag, err := tx.Exec(ctx, `
		DELETE FROM community.membership_role_grants
		WHERE membership_id = $1 AND role_id = $2`, mid, in.RoleID,
	)
	if err != nil {
		return fmt.Errorf("postgres: revoke role: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}

	_, err = tx.Exec(ctx, `
		UPDATE community.community_memberships
		   SET roles_version = roles_version + 1, updated_at = $2
		 WHERE id = $1`, mid, now,
	)
	if err != nil {
		return fmt.Errorf("postgres: revoke roles_version: %w", err)
	}
	_, err = tx.Exec(ctx, `
		INSERT INTO community.access_policy_audit (
			id, community_id, resource_type, resource_id, actor_user_id, action, policy_version, created_at
		) VALUES ($1, $2, 'MEMBERSHIP', $3, $4, 'member.roles_changed', 0, $5)`,
		in.AuditID, in.CommunityID, mid, in.ActorUserID, now,
	)
	if err != nil {
		return fmt.Errorf("postgres: revoke audit: %w", err)
	}
	payload, _ := json.Marshal(map[string]any{
		"community_id": in.CommunityID.String(), "user_id": in.UserID.String(),
		"membership_id": mid.String(), "role_id": in.RoleID.String(), "action": "revoked",
	})
	_, err = tx.Exec(ctx, `
		INSERT INTO community.outbox_events (
			event_id, aggregate_type, aggregate_id, aggregate_version, event_type,
			schema_version, occurred_at, created_at, payload, next_attempt_at, traceparent
		) VALUES ($1, 'membership', $2, 1, 'member.roles_changed', 1, $3, $3, $4::jsonb, $3, $5)`,
		in.OutboxID, mid, now, string(payload), traceOf(ctx),
	)
	if err != nil {
		return fmt.Errorf("postgres: revoke outbox: %w", err)
	}
	return tx.Commit(ctx)
}

// ListRoleMembers keysets by membership_id on grants for a role.
func (r *CommunityRepo) ListRoleMembers(ctx context.Context, communityID, roleID uuid.UUID, cursorMembershipID *uuid.UUID, limit int) ([]ports.RoleMemberRow, error) {
	if limit <= 0 {
		limit = 50
	}
	if limit > 100 {
		limit = 100
	}
	var rows pgx.Rows
	var err error
	if cursorMembershipID == nil {
		rows, err = r.pool.Query(ctx, `
			SELECT g.membership_id, m.user_id, g.granted_at, g.expires_at
			FROM community.membership_role_grants g
			JOIN community.community_memberships m ON m.id = g.membership_id
			WHERE g.role_id = $1 AND g.community_id = $2
			  AND (g.expires_at IS NULL OR g.expires_at > now())
			ORDER BY g.membership_id
			LIMIT $3`, roleID, communityID, limit)
	} else {
		rows, err = r.pool.Query(ctx, `
			SELECT g.membership_id, m.user_id, g.granted_at, g.expires_at
			FROM community.membership_role_grants g
			JOIN community.community_memberships m ON m.id = g.membership_id
			WHERE g.role_id = $1 AND g.community_id = $2 AND g.membership_id > $3
			  AND (g.expires_at IS NULL OR g.expires_at > now())
			ORDER BY g.membership_id
			LIMIT $4`, roleID, communityID, *cursorMembershipID, limit)
	}
	if err != nil {
		return nil, fmt.Errorf("postgres: list role members: %w", err)
	}
	defer rows.Close()
	out := make([]ports.RoleMemberRow, 0, 16)
	for rows.Next() {
		var row ports.RoleMemberRow
		if err := rows.Scan(&row.MembershipID, &row.UserID, &row.GrantedAt, &row.ExpiresAt); err != nil {
			return nil, err
		}
		out = append(out, row)
	}
	return out, rows.Err()
}
