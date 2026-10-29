package postgres

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/devcldkai229/glitch/services/community/internal/application/apperrors"
	"github.com/devcldkai229/glitch/services/community/internal/ports"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// ListChannelOverrides returns overrides for a non-DELETED channel (#43).
func (r *CommunityRepo) ListChannelOverrides(ctx context.Context, channelID uuid.UUID) ([]ports.ChannelOverrideRowDetail, error) {
	var state string
	err := r.pool.QueryRow(ctx, `
		SELECT state FROM community.channels WHERE id = $1`, channelID).Scan(&state)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	if state == "DELETED" {
		return nil, ErrNotFound
	}

	rows, err := r.pool.Query(ctx, `
		SELECT id, channel_id, community_id, principal_type, principal_id,
		       allow_bits, deny_bits, priority, version, updated_at
		FROM community.channel_permission_overrides
		WHERE channel_id = $1
		ORDER BY principal_type, principal_id`, channelID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]ports.ChannelOverrideRowDetail, 0, 8)
	for rows.Next() {
		var row ports.ChannelOverrideRowDetail
		if err := rows.Scan(
			&row.ID, &row.ChannelID, &row.CommunityID, &row.PrincipalType, &row.PrincipalID,
			&row.AllowBits, &row.DenyBits, &row.Priority, &row.Version, &row.UpdatedAt,
		); err != nil {
			return nil, err
		}
		out = append(out, row)
	}
	return out, rows.Err()
}

// UpsertChannelOverride inserts or updates an override (#44).
func (r *CommunityRepo) UpsertChannelOverride(ctx context.Context, in ports.UpsertChannelOverrideInput) (ports.ChannelOverrideRowDetail, error) {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return ports.ChannelOverrideRowDetail{}, err
	}
	defer tx.Rollback(ctx)

	cur, err := lockChannel(ctx, tx, in.ChannelID)
	if err != nil {
		return ports.ChannelOverrideRowDetail{}, err
	}

	switch in.PrincipalType {
	case "ROLE":
		var roleID uuid.UUID
		err = tx.QueryRow(ctx, `
			SELECT id FROM community.community_roles
			WHERE community_id = $1 AND id = $2`, cur.CommunityID, in.PrincipalID).Scan(&roleID)
		if errors.Is(err, pgx.ErrNoRows) {
			return ports.ChannelOverrideRowDetail{}, ErrNotFound
		}
		if err != nil {
			return ports.ChannelOverrideRowDetail{}, err
		}
	case "MEMBER":
		var memID uuid.UUID
		var status string
		err = tx.QueryRow(ctx, `
			SELECT id, status FROM community.community_memberships
			WHERE community_id = $1 AND id = $2`, cur.CommunityID, in.PrincipalID).Scan(&memID, &status)
		if errors.Is(err, pgx.ErrNoRows) || status != "ACTIVE" {
			return ports.ChannelOverrideRowDetail{}, ErrNotFound
		}
		if err != nil {
			return ports.ChannelOverrideRowDetail{}, err
		}
	default:
		return ports.ChannelOverrideRowDetail{}, fmt.Errorf("%w: principal_type", ErrNotFound)
	}

	var existingID uuid.UUID
	err = tx.QueryRow(ctx, `
		SELECT id FROM community.channel_permission_overrides
		WHERE channel_id = $1 AND principal_type = $2 AND principal_id = $3`,
		in.ChannelID, in.PrincipalType, in.PrincipalID,
	).Scan(&existingID)
	isInsert := errors.Is(err, pgx.ErrNoRows)
	if err != nil && !isInsert {
		return ports.ChannelOverrideRowDetail{}, err
	}
	if isInsert {
		var count int
		if err := tx.QueryRow(ctx, `
			SELECT COUNT(*) FROM community.channel_permission_overrides WHERE channel_id = $1`,
			in.ChannelID).Scan(&count); err != nil {
			return ports.ChannelOverrideRowDetail{}, err
		}
		if count >= apperrors.MaxOverridesPerChannel {
			return ports.ChannelOverrideRowDetail{}, ErrQuotaExceeded
		}
	}

	var out ports.ChannelOverrideRowDetail
	if isInsert {
		err = tx.QueryRow(ctx, `
			INSERT INTO community.channel_permission_overrides (
				id, channel_id, community_id, principal_type, principal_id,
				allow_bits, deny_bits, priority, created_at, updated_at, version
			) VALUES ($1,$2,$3,$4,$5,$6,$7,0,$8,$8,1)
			RETURNING id, channel_id, community_id, principal_type, principal_id,
			          allow_bits, deny_bits, priority, version, updated_at`,
			in.OverrideID, in.ChannelID, cur.CommunityID, in.PrincipalType, in.PrincipalID,
			in.AllowBits, in.DenyBits, in.Now,
		).Scan(
			&out.ID, &out.ChannelID, &out.CommunityID, &out.PrincipalType, &out.PrincipalID,
			&out.AllowBits, &out.DenyBits, &out.Priority, &out.Version, &out.UpdatedAt,
		)
	} else {
		err = tx.QueryRow(ctx, `
			UPDATE community.channel_permission_overrides
			SET allow_bits = $1, deny_bits = $2, updated_at = $3, version = version + 1
			WHERE channel_id = $4 AND principal_type = $5 AND principal_id = $6
			RETURNING id, channel_id, community_id, principal_type, principal_id,
			          allow_bits, deny_bits, priority, version, updated_at`,
			in.AllowBits, in.DenyBits, in.Now, in.ChannelID, in.PrincipalType, in.PrincipalID,
		).Scan(
			&out.ID, &out.ChannelID, &out.CommunityID, &out.PrincipalType, &out.PrincipalID,
			&out.AllowBits, &out.DenyBits, &out.Priority, &out.Version, &out.UpdatedAt,
		)
	}
	if err != nil {
		return ports.ChannelOverrideRowDetail{}, err
	}

	permVer := cur.PermissionVersion + 1
	_, err = tx.Exec(ctx, `
		UPDATE community.channels
		SET permission_version = $1, updated_at = $2, version = version + 1
		WHERE id = $3`, permVer, in.Now, in.ChannelID)
	if err != nil {
		return ports.ChannelOverrideRowDetail{}, err
	}

	var pv int64
	if err := bumpPolicyVersion(ctx, tx, cur.CommunityID, in.Now, &pv); err != nil {
		return ports.ChannelOverrideRowDetail{}, err
	}
	if err := insertAudit(ctx, tx, in.AuditID, cur.CommunityID, "CHANNEL", in.ChannelID, in.ActorUserID, "channel.permissions_changed", pv, in.Now); err != nil {
		return ports.ChannelOverrideRowDetail{}, err
	}
	payload, _ := json.Marshal(map[string]any{
		"community_id":       cur.CommunityID.String(),
		"channel_id":         in.ChannelID.String(),
		"permission_version": permVer,
		"principal_type":     in.PrincipalType,
		"principal_id":       in.PrincipalID.String(),
	})
	if err := insertOutbox(ctx, tx, in.OutboxID, "channel", in.ChannelID, permVer, "channel.permissions_changed", in.Now, payload); err != nil {
		return ports.ChannelOverrideRowDetail{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return ports.ChannelOverrideRowDetail{}, err
	}
	return out, nil
}

// DeleteChannelOverride removes one override (#45).
func (r *CommunityRepo) DeleteChannelOverride(ctx context.Context, in ports.DeleteChannelOverrideInput) error {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)

	cur, err := lockChannel(ctx, tx, in.ChannelID)
	if err != nil {
		return err
	}

	tag, err := tx.Exec(ctx, `
		DELETE FROM community.channel_permission_overrides
		WHERE channel_id = $1 AND principal_type = $2 AND principal_id = $3`,
		in.ChannelID, in.PrincipalType, in.PrincipalID)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}

	permVer := cur.PermissionVersion + 1
	_, err = tx.Exec(ctx, `
		UPDATE community.channels
		SET permission_version = $1, updated_at = $2, version = version + 1
		WHERE id = $3`, permVer, in.Now, in.ChannelID)
	if err != nil {
		return err
	}

	var pv int64
	if err := bumpPolicyVersion(ctx, tx, cur.CommunityID, in.Now, &pv); err != nil {
		return err
	}
	if err := insertAudit(ctx, tx, in.AuditID, cur.CommunityID, "CHANNEL", in.ChannelID, in.ActorUserID, "channel.permissions_changed", pv, in.Now); err != nil {
		return err
	}
	payload, _ := json.Marshal(map[string]any{
		"community_id":       cur.CommunityID.String(),
		"channel_id":         in.ChannelID.String(),
		"permission_version": permVer,
		"principal_type":     in.PrincipalType,
		"principal_id":       in.PrincipalID.String(),
		"deleted":            true,
	})
	if err := insertOutbox(ctx, tx, in.OutboxID, "channel", in.ChannelID, permVer, "channel.permissions_changed", in.Now, payload); err != nil {
		return err
	}
	return tx.Commit(ctx)
}
