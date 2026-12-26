package postgres

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/devcldkai229/glitch/services/community/internal/application/apperrors"
	"github.com/devcldkai229/glitch/services/community/internal/domain/channel"
	"github.com/devcldkai229/glitch/services/community/internal/domain/role"
	"github.com/devcldkai229/glitch/services/community/internal/ports"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// LoadChannelTree is one member's channel tree (#33).
func (r *CommunityRepo) LoadChannelTree(ctx context.Context, communityID, userID uuid.UUID) (ports.ChannelTreeData, error) {
	st, err := r.LoadChannelStructure(ctx, communityID)
	if err != nil || !st.Found {
		return ports.ChannelTreeData{}, err
	}
	ms, err := r.LoadMemberSlices(ctx, userID, []uuid.UUID{communityID})
	if err != nil {
		return ports.ChannelTreeData{}, err
	}
	return st.Tree(ms[communityID]), nil
}

// LoadChannelStructure loads what every member of a community shares, in one
// round trip: header, roles, categories, channels, overrides.
func (r *CommunityRepo) LoadChannelStructure(ctx context.Context, communityID uuid.UUID) (ports.ChannelStructure, error) {
	batch := &pgx.Batch{}
	batch.Queue(`
		SELECT owner_user_id, state, policy_version
		FROM community.communities WHERE id = $1 AND deleted_at IS NULL`, communityID)
	batch.Queue(`
		SELECT id, allow_bits, deny_bits, is_default, priority
		FROM community.community_roles
		WHERE community_id = $1
		ORDER BY priority DESC, id`, communityID)
	batch.Queue(`
		SELECT id, name, position, version
		FROM community.channel_categories
		WHERE community_id = $1 AND state = 'ACTIVE'
		ORDER BY position, id`, communityID)
	batch.Queue(`
		SELECT id, category_id, name, slug, channel_type, visibility, topic, position,
		       nsfw, state, permission_version, version, user_limit
		FROM community.channels
		WHERE community_id = $1 AND state <> 'DELETED'
		ORDER BY category_id, position, id`, communityID)
	batch.Queue(`
		SELECT channel_id, principal_type, principal_id, allow_bits, deny_bits
		FROM community.channel_permission_overrides
		WHERE community_id = $1`, communityID)

	br := r.pool.SendBatch(ctx, batch)
	defer br.Close()
	var out ports.ChannelStructure
	err := br.QueryRow().Scan(&out.OwnerUserID, &out.CommunityState, &out.PolicyVersion)
	if errors.Is(err, pgx.ErrNoRows) {
		return ports.ChannelStructure{}, nil
	}
	if err != nil {
		return ports.ChannelStructure{}, err
	}
	if out.Roles, err = scanEvalRoles(br); err != nil {
		return ports.ChannelStructure{}, err
	}
	if out.Categories, err = scanCategoryRows(br); err != nil {
		return ports.ChannelStructure{}, err
	}
	if out.Channels, err = scanTreeChannels(br); err != nil {
		return ports.ChannelStructure{}, err
	}
	if out.Overrides, err = scanTreeOverrides(br); err != nil {
		return ports.ChannelStructure{}, err
	}
	out.Found = true
	return out, nil
}

// LoadMemberSlices loads one user's membership and granted roles in many
// communities (uq_community_memberships per community, then grants by
// membership). Communities the user never joined are absent.
func (r *CommunityRepo) LoadMemberSlices(ctx context.Context, userID uuid.UUID, communityIDs []uuid.UUID) (map[uuid.UUID]ports.MemberSlice, error) {
	rows, err := r.pool.Query(ctx, `
		SELECT m.community_id, m.id, m.status, m.banned_until, m.muted_until, m.roles_version,
		       CASE WHEN m.status = 'ACTIVE' THEN ARRAY(
		           SELECT g.role_id FROM community.membership_role_grants g
		           WHERE g.membership_id = m.id AND (g.expires_at IS NULL OR g.expires_at > now())
		       ) ELSE '{}'::uuid[] END
		FROM community.community_memberships m
		WHERE m.user_id = $1 AND m.community_id = ANY($2)`, userID, communityIDs)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make(map[uuid.UUID]ports.MemberSlice, len(communityIDs))
	for rows.Next() {
		var cid uuid.UUID
		var m ports.MemberSlice
		if err := rows.Scan(&cid, &m.MembershipID, &m.Status, &m.BannedUntil, &m.MutedUntil, &m.RolesVersion, &m.RoleIDs); err != nil {
			return nil, err
		}
		out[cid] = m
	}
	return out, rows.Err()
}

func scanEvalRoles(br pgx.BatchResults) ([]role.EvalRole, error) {
	rows, err := br.Query()
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]role.EvalRole, 0, 8)
	for rows.Next() {
		var er role.EvalRole
		if err := rows.Scan(&er.ID, &er.Allow, &er.Deny, &er.IsDefault, &er.Priority); err != nil {
			return nil, err
		}
		out = append(out, er)
	}
	return out, rows.Err()
}

func scanCategoryRows(br pgx.BatchResults) ([]ports.CategoryRow, error) {
	rows, err := br.Query()
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]ports.CategoryRow, 0, 8)
	for rows.Next() {
		var row ports.CategoryRow
		if err := rows.Scan(&row.ID, &row.Name, &row.Position, &row.Version); err != nil {
			return nil, err
		}
		out = append(out, row)
	}
	return out, rows.Err()
}

func scanTreeChannels(br pgx.BatchResults) ([]ports.ChannelRow, error) {
	rows, err := br.Query()
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]ports.ChannelRow, 0, 16)
	for rows.Next() {
		var row ports.ChannelRow
		if err := rows.Scan(
			&row.ID, &row.CategoryID, &row.Name, &row.Slug, &row.ChannelType, &row.Visibility,
			&row.Topic, &row.Position, &row.NSFW, &row.State, &row.PermissionVersion, &row.Version, &row.UserLimit,
		); err != nil {
			return nil, err
		}
		out = append(out, row)
	}
	return out, rows.Err()
}

func scanTreeOverrides(br pgx.BatchResults) ([]ports.TreeOverrideRow, error) {
	rows, err := br.Query()
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]ports.TreeOverrideRow, 0, 8)
	for rows.Next() {
		var row ports.TreeOverrideRow
		if err := rows.Scan(&row.ChannelID, &row.PrincipalType, &row.PrincipalID, &row.Allow, &row.Deny); err != nil {
			return nil, err
		}
		out = append(out, row)
	}
	return out, rows.Err()
}

// CreateCategory inserts at max(position)+1024 (#34).
func (r *CommunityRepo) CreateCategory(ctx context.Context, in ports.CreateCategoryInput) (ports.CategoryRow, error) {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return ports.CategoryRow{}, err
	}
	defer tx.Rollback(ctx)

	var count int
	if err := tx.QueryRow(ctx, `
		SELECT COUNT(*) FROM community.channel_categories
		WHERE community_id = $1 AND state = 'ACTIVE'`, in.CommunityID).Scan(&count); err != nil {
		return ports.CategoryRow{}, err
	}
	if count >= apperrors.MaxCategoriesPerCommunity {
		return ports.CategoryRow{}, ErrQuotaExceeded
	}

	var maxPos *float64
	if err := tx.QueryRow(ctx, `
		SELECT MAX(position) FROM community.channel_categories
		WHERE community_id = $1 AND state = 'ACTIVE'`, in.CommunityID).Scan(&maxPos); err != nil {
		return ports.CategoryRow{}, err
	}
	pos := channel.PositionStep
	if maxPos != nil {
		pos = *maxPos + channel.PositionStep
	}

	_, err = tx.Exec(ctx, `
		INSERT INTO community.channel_categories (
			id, community_id, name, position, state, created_at, updated_at, version
		) VALUES ($1,$2,$3,$4,'ACTIVE',$5,$5,1)`,
		in.CategoryID, in.CommunityID, in.Name, pos, in.Now)
	if err != nil {
		return ports.CategoryRow{}, fmt.Errorf("postgres: insert category: %w", err)
	}

	var pv int64
	if err := bumpPolicyVersion(ctx, tx, in.CommunityID, in.Now, &pv); err != nil {
		return ports.CategoryRow{}, err
	}
	if err := insertAudit(ctx, tx, in.AuditID, in.CommunityID, "CATEGORY", in.CategoryID, in.ActorUserID, "category.created", pv, in.Now); err != nil {
		return ports.CategoryRow{}, err
	}
	payload, _ := json.Marshal(map[string]any{
		"community_id": in.CommunityID.String(),
		"category_id":  in.CategoryID.String(),
		"name":         in.Name,
	})
	if err := insertOutbox(ctx, tx, in.OutboxID, "category", in.CategoryID, pv, "category.created", in.Now, payload); err != nil {
		return ports.CategoryRow{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return ports.CategoryRow{}, err
	}
	return ports.CategoryRow{ID: in.CategoryID, Name: in.Name, Position: pos, Version: 1}, nil
}

// PatchCategory renames and/or fractional-moves (#35).
func (r *CommunityRepo) PatchCategory(ctx context.Context, in ports.PatchCategoryInput) (ports.CategoryRow, error) {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return ports.CategoryRow{}, err
	}
	defer tx.Rollback(ctx)

	var cur ports.CategoryRow
	var state string
	err = tx.QueryRow(ctx, `
		SELECT id, name, position, version, state
		FROM community.channel_categories
		WHERE id = $1 AND community_id = $2 FOR UPDATE`,
		in.CategoryID, in.CommunityID,
	).Scan(&cur.ID, &cur.Name, &cur.Position, &cur.Version, &state)
	if errors.Is(err, pgx.ErrNoRows) {
		return ports.CategoryRow{}, ErrNotFound
	}
	if err != nil {
		return ports.CategoryRow{}, err
	}
	if state != "ACTIVE" {
		return ports.CategoryRow{}, ErrNotFound
	}
	if cur.Version != in.ExpectedVersion {
		return ports.CategoryRow{}, ErrVersionConflict
	}

	name := cur.Name
	if in.Name != nil {
		name = *in.Name
	}
	pos := cur.Position
	moving := in.BeforeID != nil || in.AfterID != nil
	if moving {
		newPos, rebalance, err := resolveCategoryPosition(ctx, tx, in.CommunityID, in.CategoryID, in.BeforeID, in.AfterID)
		if err != nil {
			return ports.CategoryRow{}, err
		}
		pos = newPos
		if rebalance {
			if err := rebalanceCategories(ctx, tx, in.CommunityID, in.Now); err != nil {
				return ports.CategoryRow{}, err
			}
			newPos, _, err = resolveCategoryPosition(ctx, tx, in.CommunityID, in.CategoryID, in.BeforeID, in.AfterID)
			if err != nil {
				return ports.CategoryRow{}, err
			}
			pos = newPos
		}
	}

	tag, err := tx.Exec(ctx, `
		UPDATE community.channel_categories
		SET name = $1, position = $2, updated_at = $3, version = version + 1
		WHERE id = $4 AND community_id = $5 AND version = $6`,
		name, pos, in.Now, in.CategoryID, in.CommunityID, in.ExpectedVersion)
	if err != nil {
		return ports.CategoryRow{}, err
	}
	if tag.RowsAffected() == 0 {
		return ports.CategoryRow{}, ErrVersionConflict
	}

	var pv int64
	if err := bumpPolicyVersion(ctx, tx, in.CommunityID, in.Now, &pv); err != nil {
		return ports.CategoryRow{}, err
	}
	if err := insertAudit(ctx, tx, in.AuditID, in.CommunityID, "CATEGORY", in.CategoryID, in.ActorUserID, "category.updated", pv, in.Now); err != nil {
		return ports.CategoryRow{}, err
	}
	payload, _ := json.Marshal(map[string]any{
		"community_id": in.CommunityID.String(),
		"category_id":  in.CategoryID.String(),
	})
	if err := insertOutbox(ctx, tx, in.OutboxID, "category", in.CategoryID, pv, "category.updated", in.Now, payload); err != nil {
		return ports.CategoryRow{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return ports.CategoryRow{}, err
	}
	return ports.CategoryRow{ID: in.CategoryID, Name: name, Position: pos, Version: in.ExpectedVersion + 1}, nil
}

// ArchiveCategory sets ARCHIVED and nulls child category_id (#36).
func (r *CommunityRepo) ArchiveCategory(ctx context.Context, in ports.ArchiveCategoryInput) (bool, error) {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return false, err
	}
	defer tx.Rollback(ctx)

	var state string
	err = tx.QueryRow(ctx, `
		SELECT state FROM community.channel_categories
		WHERE id = $1 AND community_id = $2 FOR UPDATE`,
		in.CategoryID, in.CommunityID,
	).Scan(&state)
	if errors.Is(err, pgx.ErrNoRows) {
		return false, ErrNotFound
	}
	if err != nil {
		return false, err
	}
	if state == "ARCHIVED" || state == "DELETED" {
		return true, nil
	}
	if state != "ACTIVE" {
		return false, ErrNotFound
	}

	_, err = tx.Exec(ctx, `
		UPDATE community.channels SET category_id = NULL, updated_at = $1
		WHERE community_id = $2 AND category_id = $3 AND state <> 'DELETED'`,
		in.Now, in.CommunityID, in.CategoryID)
	if err != nil {
		return false, err
	}
	_, err = tx.Exec(ctx, `
		UPDATE community.channel_categories
		SET state = 'ARCHIVED', updated_at = $1, version = version + 1
		WHERE id = $2 AND community_id = $3`,
		in.Now, in.CategoryID, in.CommunityID)
	if err != nil {
		return false, err
	}

	var pv int64
	if err := bumpPolicyVersion(ctx, tx, in.CommunityID, in.Now, &pv); err != nil {
		return false, err
	}
	if err := insertAudit(ctx, tx, in.AuditID, in.CommunityID, "CATEGORY", in.CategoryID, in.ActorUserID, "category.archived", pv, in.Now); err != nil {
		return false, err
	}
	payload, _ := json.Marshal(map[string]any{
		"community_id": in.CommunityID.String(),
		"category_id":  in.CategoryID.String(),
	})
	if err := insertOutbox(ctx, tx, in.OutboxID, "category", in.CategoryID, pv, "category.archived", in.Now, payload); err != nil {
		return false, err
	}
	if err := tx.Commit(ctx); err != nil {
		return false, err
	}
	return false, nil
}

// CreateChannel inserts a channel with IX-3 live slug (#37).
func (r *CommunityRepo) CreateChannel(ctx context.Context, in ports.CreateChannelInput) (ports.ChannelDetail, error) {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return ports.ChannelDetail{}, err
	}
	defer tx.Rollback(ctx)

	var count int
	if err := tx.QueryRow(ctx, `
		SELECT COUNT(*) FROM community.channels
		WHERE community_id = $1 AND state <> 'DELETED'`, in.CommunityID).Scan(&count); err != nil {
		return ports.ChannelDetail{}, err
	}
	limit := apperrors.MaxChannelsPerCommunity
	if in.MaxChannels > 0 && in.MaxChannels < limit {
		limit = in.MaxChannels
	}
	if count >= limit {
		return ports.ChannelDetail{}, ErrQuotaExceeded
	}

	if in.CategoryID != nil {
		var st string
		err := tx.QueryRow(ctx, `
			SELECT state FROM community.channel_categories
			WHERE id = $1 AND community_id = $2`, *in.CategoryID, in.CommunityID).Scan(&st)
		if errors.Is(err, pgx.ErrNoRows) || st != "ACTIVE" {
			return ports.ChannelDetail{}, ErrNotFound
		}
		if err != nil {
			return ports.ChannelDetail{}, err
		}
	}

	var maxPos *float64
	if in.CategoryID != nil {
		err = tx.QueryRow(ctx, `
			SELECT MAX(position) FROM community.channels
			WHERE community_id = $1 AND category_id = $2 AND state <> 'DELETED'`,
			in.CommunityID, *in.CategoryID).Scan(&maxPos)
	} else {
		err = tx.QueryRow(ctx, `
			SELECT MAX(position) FROM community.channels
			WHERE community_id = $1 AND category_id IS NULL AND state <> 'DELETED'`,
			in.CommunityID).Scan(&maxPos)
	}
	if err != nil {
		return ports.ChannelDetail{}, err
	}
	pos := channel.PositionStep
	if maxPos != nil {
		pos = *maxPos + channel.PositionStep
	}

	_, err = tx.Exec(ctx, `
		INSERT INTO community.channels (
			id, community_id, category_id, name, slug, channel_type, visibility, topic,
			position, slowmode_seconds, nsfw, state, created_at, updated_at, version, user_limit
		) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,'ACTIVE',$12,$12,1,$13)`,
		in.ChannelID, in.CommunityID, in.CategoryID, in.Name, in.Slug, in.ChannelType, in.Visibility,
		in.Topic, pos, in.SlowmodeSeconds, in.NSFW, in.Now, in.UserLimit)
	if err != nil {
		if isUniqueViolation(err) {
			return ports.ChannelDetail{}, ErrSlugTaken
		}
		return ports.ChannelDetail{}, fmt.Errorf("postgres: insert channel: %w", err)
	}

	var pv int64
	if err := bumpPolicyVersion(ctx, tx, in.CommunityID, in.Now, &pv); err != nil {
		return ports.ChannelDetail{}, err
	}
	if err := insertAudit(ctx, tx, in.AuditID, in.CommunityID, "CHANNEL", in.ChannelID, in.ActorUserID, "channel.created", pv, in.Now); err != nil {
		return ports.ChannelDetail{}, err
	}
	payload, _ := json.Marshal(map[string]any{
		"community_id": in.CommunityID.String(),
		"channel_id":   in.ChannelID.String(),
		"slug":         in.Slug,
	})
	if err := insertOutbox(ctx, tx, in.OutboxID, "channel", in.ChannelID, 1, "channel.created", in.Now, payload); err != nil {
		return ports.ChannelDetail{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return ports.ChannelDetail{}, err
	}
	return ports.ChannelDetail{
		ID: in.ChannelID, CommunityID: in.CommunityID, CategoryID: in.CategoryID,
		Name: in.Name, Slug: in.Slug, ChannelType: in.ChannelType, Visibility: in.Visibility,
		Topic: in.Topic, Position: pos, SlowmodeSeconds: in.SlowmodeSeconds, NSFW: in.NSFW,
		PermissionVersion: 1, State: "ACTIVE", Version: 1, UpdatedAt: in.Now,
		UserLimit: in.UserLimit,
	}, nil
}

// LookupChannelMeta returns community/state/version including DELETED (#42).
func (r *CommunityRepo) LookupChannelMeta(ctx context.Context, channelID uuid.UUID) (uuid.UUID, string, int64, error) {
	var communityID uuid.UUID
	var state string
	var version int64
	err := r.pool.QueryRow(ctx, `
		SELECT community_id, state, version FROM community.channels WHERE id = $1`, channelID,
	).Scan(&communityID, &state, &version)
	if errors.Is(err, pgx.ErrNoRows) {
		return uuid.Nil, "", 0, ErrNotFound
	}
	return communityID, state, version, err
}

// GetChannelDetail loads a channel by PK (#38).
func (r *CommunityRepo) GetChannelDetail(ctx context.Context, channelID uuid.UUID) (ports.ChannelDetail, error) {
	var d ports.ChannelDetail
	err := r.pool.QueryRow(ctx, `
		SELECT id, community_id, category_id, name, slug, channel_type, visibility, topic,
		       position, slowmode_seconds, nsfw, retention_days, permission_version, state, version, updated_at, user_limit
		FROM community.channels
		WHERE id = $1 AND state <> 'DELETED'`, channelID,
	).Scan(
		&d.ID, &d.CommunityID, &d.CategoryID, &d.Name, &d.Slug, &d.ChannelType, &d.Visibility, &d.Topic,
		&d.Position, &d.SlowmodeSeconds, &d.NSFW, &d.RetentionDays, &d.PermissionVersion, &d.State, &d.Version, &d.UpdatedAt, &d.UserLimit,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return ports.ChannelDetail{}, ErrNotFound
	}
	return d, err
}

// PatchChannel updates mutable fields with OCC (#39).
func (r *CommunityRepo) PatchChannel(ctx context.Context, in ports.PatchChannelInput) (ports.ChannelDetail, error) {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return ports.ChannelDetail{}, err
	}
	defer tx.Rollback(ctx)

	cur, err := lockChannel(ctx, tx, in.ChannelID)
	if err != nil {
		return ports.ChannelDetail{}, err
	}
	if cur.Version != in.ExpectedVersion {
		return ports.ChannelDetail{}, ErrVersionConflict
	}

	name := cur.Name
	if in.Name != nil {
		name = *in.Name
	}
	topic := cur.Topic
	if in.ClearTopic {
		topic = nil
	} else if in.Topic != nil {
		topic = in.Topic
	}
	slow := cur.SlowmodeSeconds
	if in.ClearSlowmode {
		slow = nil
	} else if in.SlowmodeSeconds != nil {
		slow = in.SlowmodeSeconds
	}
	nsfw := cur.NSFW
	if in.NSFW != nil {
		nsfw = *in.NSFW
	}
	vis := cur.Visibility
	visChanged := false
	if in.Visibility != nil && *in.Visibility != cur.Visibility {
		vis = *in.Visibility
		visChanged = true
	}
	limit := cur.UserLimit
	if in.ClearUserLimit {
		limit = nil
	} else if in.UserLimit != nil {
		limit = in.UserLimit
	}
	ret := cur.RetentionDays
	if in.ClearRetention {
		ret = nil
	} else if in.RetentionDays != nil {
		ret = in.RetentionDays
	}

	permVer := cur.PermissionVersion
	if visChanged {
		permVer++
	}

	tag, err := tx.Exec(ctx, `
		UPDATE community.channels
		SET name = $1, topic = $2, slowmode_seconds = $3, nsfw = $4, visibility = $5,
		    retention_days = $6, permission_version = $7, updated_at = $8, version = version + 1,
		    user_limit = $11
		WHERE id = $9 AND version = $10`,
		name, topic, slow, nsfw, vis, ret, permVer, in.Now, in.ChannelID, in.ExpectedVersion, limit)
	if err != nil {
		return ports.ChannelDetail{}, err
	}
	if tag.RowsAffected() == 0 {
		return ports.ChannelDetail{}, ErrVersionConflict
	}

	var pv int64
	if err := bumpPolicyVersion(ctx, tx, cur.CommunityID, in.Now, &pv); err != nil {
		return ports.ChannelDetail{}, err
	}
	if err := insertAudit(ctx, tx, in.AuditID, cur.CommunityID, "CHANNEL", in.ChannelID, in.ActorUserID, "channel.updated", pv, in.Now); err != nil {
		return ports.ChannelDetail{}, err
	}
	payload, _ := json.Marshal(map[string]any{
		"community_id": cur.CommunityID.String(),
		"channel_id":   in.ChannelID.String(),
	})
	if err := insertOutbox(ctx, tx, in.OutboxID, "channel", in.ChannelID, in.ExpectedVersion+1, "channel.updated", in.Now, payload); err != nil {
		return ports.ChannelDetail{}, err
	}
	if visChanged {
		permPayload, _ := json.Marshal(map[string]any{
			"community_id":       cur.CommunityID.String(),
			"channel_id":         in.ChannelID.String(),
			"permission_version": permVer,
		})
		if err := insertOutbox(ctx, tx, in.OutboxPermID, "channel", in.ChannelID, permVer, "channel.permissions_changed", in.Now, permPayload); err != nil {
			return ports.ChannelDetail{}, err
		}
	}
	if err := tx.Commit(ctx); err != nil {
		return ports.ChannelDetail{}, err
	}
	return ports.ChannelDetail{
		ID: in.ChannelID, CommunityID: cur.CommunityID, CategoryID: cur.CategoryID,
		Name: name, Slug: cur.Slug, ChannelType: cur.ChannelType, Visibility: vis,
		Topic: topic, Position: cur.Position, SlowmodeSeconds: slow, NSFW: nsfw,
		RetentionDays: ret, PermissionVersion: permVer, State: cur.State,
		Version: in.ExpectedVersion + 1, UpdatedAt: in.Now,
		UserLimit: limit,
	}, nil
}

// MoveChannel relocates within/across categories (§5.10 / #40).
func (r *CommunityRepo) MoveChannel(ctx context.Context, in ports.MoveChannelInput) (ports.ChannelDetail, error) {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return ports.ChannelDetail{}, err
	}
	defer tx.Rollback(ctx)

	cur, err := lockChannel(ctx, tx, in.ChannelID)
	if err != nil {
		return ports.ChannelDetail{}, err
	}
	if cur.Version != in.ExpectedVersion {
		return ports.ChannelDetail{}, ErrVersionConflict
	}

	catID := cur.CategoryID
	if in.ClearCategory {
		catID = nil
	} else if in.SetCategory {
		catID = in.CategoryID
		if catID != nil {
			var st string
			err := tx.QueryRow(ctx, `
				SELECT state FROM community.channel_categories
				WHERE id = $1 AND community_id = $2`, *catID, cur.CommunityID).Scan(&st)
			if errors.Is(err, pgx.ErrNoRows) || st != "ACTIVE" {
				return ports.ChannelDetail{}, ErrNotFound
			}
			if err != nil {
				return ports.ChannelDetail{}, err
			}
		}
	}

	pos := cur.Position
	if in.BeforeID != nil || in.AfterID != nil || in.SetCategory || in.ClearCategory {
		newPos, rebalance, err := resolveChannelPosition(ctx, tx, cur.CommunityID, in.ChannelID, catID, in.BeforeID, in.AfterID)
		if err != nil {
			return ports.ChannelDetail{}, err
		}
		pos = newPos
		if rebalance {
			if err := rebalanceChannels(ctx, tx, cur.CommunityID, catID, in.Now); err != nil {
				return ports.ChannelDetail{}, err
			}
			newPos, _, err = resolveChannelPosition(ctx, tx, cur.CommunityID, in.ChannelID, catID, in.BeforeID, in.AfterID)
			if err != nil {
				return ports.ChannelDetail{}, err
			}
			pos = newPos
		}
	}

	tag, err := tx.Exec(ctx, `
		UPDATE community.channels
		SET category_id = $1, position = $2, updated_at = $3, version = version + 1
		WHERE id = $4 AND version = $5`,
		catID, pos, in.Now, in.ChannelID, in.ExpectedVersion)
	if err != nil {
		return ports.ChannelDetail{}, err
	}
	if tag.RowsAffected() == 0 {
		return ports.ChannelDetail{}, ErrVersionConflict
	}

	var pv int64
	if err := bumpPolicyVersion(ctx, tx, cur.CommunityID, in.Now, &pv); err != nil {
		return ports.ChannelDetail{}, err
	}
	if err := insertAudit(ctx, tx, in.AuditID, cur.CommunityID, "CHANNEL", in.ChannelID, in.ActorUserID, "channel.updated", pv, in.Now); err != nil {
		return ports.ChannelDetail{}, err
	}
	payload, _ := json.Marshal(map[string]any{
		"community_id": cur.CommunityID.String(),
		"channel_id":   in.ChannelID.String(),
	})
	if err := insertOutbox(ctx, tx, in.OutboxID, "channel", in.ChannelID, in.ExpectedVersion+1, "channel.updated", in.Now, payload); err != nil {
		return ports.ChannelDetail{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return ports.ChannelDetail{}, err
	}
	return ports.ChannelDetail{
		ID: in.ChannelID, CommunityID: cur.CommunityID, CategoryID: catID,
		Name: cur.Name, Slug: cur.Slug, ChannelType: cur.ChannelType, Visibility: cur.Visibility,
		Topic: cur.Topic, Position: pos, SlowmodeSeconds: cur.SlowmodeSeconds, NSFW: cur.NSFW,
		RetentionDays: cur.RetentionDays, PermissionVersion: cur.PermissionVersion, State: cur.State,
		Version: in.ExpectedVersion + 1, UpdatedAt: in.Now,
	}, nil
}

func lockChannel(ctx context.Context, tx pgx.Tx, channelID uuid.UUID) (ports.ChannelDetail, error) {
	var d ports.ChannelDetail
	err := tx.QueryRow(ctx, `
		SELECT id, community_id, category_id, name, slug, channel_type, visibility, topic,
		       position, slowmode_seconds, nsfw, retention_days, permission_version, state, version, updated_at, user_limit
		FROM community.channels
		WHERE id = $1 AND state <> 'DELETED' FOR UPDATE`, channelID,
	).Scan(
		&d.ID, &d.CommunityID, &d.CategoryID, &d.Name, &d.Slug, &d.ChannelType, &d.Visibility, &d.Topic,
		&d.Position, &d.SlowmodeSeconds, &d.NSFW, &d.RetentionDays, &d.PermissionVersion, &d.State, &d.Version, &d.UpdatedAt, &d.UserLimit,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return ports.ChannelDetail{}, ErrNotFound
	}
	return d, err
}

func bumpPolicyVersion(ctx context.Context, tx pgx.Tx, communityID uuid.UUID, now time.Time, pv *int64) error {
	return tx.QueryRow(ctx, `
		UPDATE community.communities
		SET policy_version = policy_version + 1, updated_at = $2
		WHERE id = $1 AND deleted_at IS NULL
		RETURNING policy_version`, communityID, now).Scan(pv)
}

func insertAudit(ctx context.Context, tx pgx.Tx, id, communityID uuid.UUID, resourceType string, resourceID, actor uuid.UUID, action string, pv int64, now time.Time) error {
	_, err := tx.Exec(ctx, `
		INSERT INTO community.access_policy_audit (
			id, community_id, resource_type, resource_id, actor_user_id, action, policy_version, created_at
		) VALUES ($1,$2,$3,$4,$5,$6,$7,$8)`,
		id, communityID, resourceType, resourceID, actor, action, pv, now)
	return err
}

func insertOutbox(ctx context.Context, tx pgx.Tx, eventID uuid.UUID, aggType string, aggID uuid.UUID, aggVer int64, eventType string, now time.Time, payload []byte) error {
	_, err := tx.Exec(ctx, `
		INSERT INTO community.outbox_events (
			event_id, aggregate_type, aggregate_id, aggregate_version, event_type,
			schema_version, occurred_at, created_at, payload, next_attempt_at, traceparent
		) VALUES ($1,$2,$3,$4,$5,1,$6,$6,$7,$6, $8)`,
		eventID, aggType, aggID, aggVer, eventType, now, payload, traceOf(ctx))
	return err
}

func resolveCategoryPosition(ctx context.Context, tx pgx.Tx, communityID, selfID uuid.UUID, beforeID, afterID *uuid.UUID) (float64, bool, error) {
	var beforePos, afterPos *float64
	if afterID != nil {
		var pos float64
		err := tx.QueryRow(ctx, `
			SELECT position FROM community.channel_categories
			WHERE id = $1 AND community_id = $2 AND state = 'ACTIVE'`, *afterID, communityID).Scan(&pos)
		if errors.Is(err, pgx.ErrNoRows) {
			return 0, false, ErrNotFound
		}
		if err != nil {
			return 0, false, err
		}
		afterPos = &pos
	}
	if beforeID != nil {
		var pos float64
		err := tx.QueryRow(ctx, `
			SELECT position FROM community.channel_categories
			WHERE id = $1 AND community_id = $2 AND state = 'ACTIVE'`, *beforeID, communityID).Scan(&pos)
		if errors.Is(err, pgx.ErrNoRows) {
			return 0, false, ErrNotFound
		}
		if err != nil {
			return 0, false, err
		}
		beforePos = &pos
	}
	_ = selfID
	return computeFractional(beforePos, afterPos, func() (float64, error) {
		var maxPos *float64
		if err := tx.QueryRow(ctx, `
			SELECT MAX(position) FROM community.channel_categories
			WHERE community_id = $1 AND state = 'ACTIVE'`, communityID).Scan(&maxPos); err != nil {
			return 0, err
		}
		if maxPos == nil {
			return channel.PositionStep, nil
		}
		return *maxPos + channel.PositionStep, nil
	})
}

func resolveChannelPosition(ctx context.Context, tx pgx.Tx, communityID, selfID uuid.UUID, catID *uuid.UUID, beforeID, afterID *uuid.UUID) (float64, bool, error) {
	var beforePos, afterPos *float64
	if afterID != nil {
		pos, err := neighborChannelPos(ctx, tx, communityID, *afterID, catID)
		if err != nil {
			return 0, false, err
		}
		afterPos = &pos
	}
	if beforeID != nil {
		pos, err := neighborChannelPos(ctx, tx, communityID, *beforeID, catID)
		if err != nil {
			return 0, false, err
		}
		beforePos = &pos
	}
	_ = selfID
	return computeFractional(beforePos, afterPos, func() (float64, error) {
		var maxPos *float64
		var err error
		if catID != nil {
			err = tx.QueryRow(ctx, `
				SELECT MAX(position) FROM community.channels
				WHERE community_id = $1 AND category_id = $2 AND state <> 'DELETED'`,
				communityID, *catID).Scan(&maxPos)
		} else {
			err = tx.QueryRow(ctx, `
				SELECT MAX(position) FROM community.channels
				WHERE community_id = $1 AND category_id IS NULL AND state <> 'DELETED'`,
				communityID).Scan(&maxPos)
		}
		if err != nil {
			return 0, err
		}
		if maxPos == nil {
			return channel.PositionStep, nil
		}
		return *maxPos + channel.PositionStep, nil
	})
}

func neighborChannelPos(ctx context.Context, tx pgx.Tx, communityID, neighborID uuid.UUID, catID *uuid.UUID) (float64, error) {
	var pos float64
	var nCat *uuid.UUID
	err := tx.QueryRow(ctx, `
		SELECT position, category_id FROM community.channels
		WHERE id = $1 AND community_id = $2 AND state <> 'DELETED'`, neighborID, communityID,
	).Scan(&pos, &nCat)
	if errors.Is(err, pgx.ErrNoRows) {
		return 0, ErrNotFound
	}
	if err != nil {
		return 0, err
	}
	same := (catID == nil && nCat == nil) || (catID != nil && nCat != nil && *catID == *nCat)
	if !same {
		return 0, ErrNotFound
	}
	return pos, nil
}

func computeFractional(beforePos, afterPos *float64, appendFn func() (float64, error)) (float64, bool, error) {
	switch {
	case beforePos != nil && afterPos != nil:
		if *beforePos >= *afterPos {
			return 0, false, ErrNotFound
		}
		mid, need := channel.MidPosition(*beforePos, *afterPos)
		return mid, need, nil
	case afterPos != nil && beforePos == nil:
		// insert before afterPos: find previous or use after/2
		mid, need := channel.MidPosition(0, *afterPos)
		if *afterPos <= channel.PositionGapThreshold {
			return mid, true, nil
		}
		return mid, need, nil
	case beforePos != nil && afterPos == nil:
		return *beforePos + channel.PositionStep, false, nil
	default:
		pos, err := appendFn()
		return pos, false, err
	}
}

func rebalanceCategories(ctx context.Context, tx pgx.Tx, communityID uuid.UUID, now time.Time) error {
	rows, err := tx.Query(ctx, `
		SELECT id FROM community.channel_categories
		WHERE community_id = $1 AND state = 'ACTIVE'
		ORDER BY position, id`, communityID)
	if err != nil {
		return err
	}
	defer rows.Close()
	ids := make([]uuid.UUID, 0, 16)
	for rows.Next() {
		var id uuid.UUID
		if err := rows.Scan(&id); err != nil {
			return err
		}
		ids = append(ids, id)
	}
	if err := rows.Err(); err != nil {
		return err
	}
	for i, id := range ids {
		pos := float64(i+1) * channel.PositionStep
		if _, err := tx.Exec(ctx, `
			UPDATE community.channel_categories SET position = $1, updated_at = $2 WHERE id = $3`,
			pos, now, id); err != nil {
			return err
		}
	}
	return nil
}

func rebalanceChannels(ctx context.Context, tx pgx.Tx, communityID uuid.UUID, catID *uuid.UUID, now time.Time) error {
	var rows pgx.Rows
	var err error
	if catID != nil {
		rows, err = tx.Query(ctx, `
			SELECT id FROM community.channels
			WHERE community_id = $1 AND category_id = $2 AND state <> 'DELETED'
			ORDER BY position, id`, communityID, *catID)
	} else {
		rows, err = tx.Query(ctx, `
			SELECT id FROM community.channels
			WHERE community_id = $1 AND category_id IS NULL AND state <> 'DELETED'
			ORDER BY position, id`, communityID)
	}
	if err != nil {
		return err
	}
	defer rows.Close()
	ids := make([]uuid.UUID, 0, 16)
	for rows.Next() {
		var id uuid.UUID
		if err := rows.Scan(&id); err != nil {
			return err
		}
		ids = append(ids, id)
	}
	if err := rows.Err(); err != nil {
		return err
	}
	for i, id := range ids {
		pos := float64(i+1) * channel.PositionStep
		if _, err := tx.Exec(ctx, `
			UPDATE community.channels SET position = $1, updated_at = $2 WHERE id = $3`,
			pos, now, id); err != nil {
			return err
		}
	}
	return nil
}

// ArchiveChannel sets state=ARCHIVED (#41). Already ARCHIVED → already=true.
func (r *CommunityRepo) ArchiveChannel(ctx context.Context, in ports.ChannelLifecycleInput) (bool, ports.ChannelDetail, error) {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return false, ports.ChannelDetail{}, err
	}
	defer tx.Rollback(ctx)

	cur, err := lockChannel(ctx, tx, in.ChannelID)
	if err != nil {
		return false, ports.ChannelDetail{}, err
	}
	if cur.State == "ARCHIVED" {
		return true, cur, nil
	}
	if cur.State != "ACTIVE" {
		return false, ports.ChannelDetail{}, ErrInvalidState
	}
	if cur.Version != in.ExpectedVersion {
		return false, ports.ChannelDetail{}, ErrVersionConflict
	}

	tag, err := tx.Exec(ctx, `
		UPDATE community.channels
		SET state = 'ARCHIVED', archived_at = $1, updated_at = $1, version = version + 1
		WHERE id = $2 AND version = $3`,
		in.Now, in.ChannelID, in.ExpectedVersion)
	if err != nil {
		return false, ports.ChannelDetail{}, err
	}
	if tag.RowsAffected() == 0 {
		return false, ports.ChannelDetail{}, ErrVersionConflict
	}

	var pv int64
	if err := bumpPolicyVersion(ctx, tx, cur.CommunityID, in.Now, &pv); err != nil {
		return false, ports.ChannelDetail{}, err
	}
	if err := insertAudit(ctx, tx, in.AuditID, cur.CommunityID, "CHANNEL", in.ChannelID, in.ActorUserID, "channel.archived", pv, in.Now); err != nil {
		return false, ports.ChannelDetail{}, err
	}
	payload, _ := json.Marshal(map[string]any{
		"community_id": cur.CommunityID.String(),
		"channel_id":   in.ChannelID.String(),
	})
	if err := insertOutbox(ctx, tx, in.OutboxID, "channel", in.ChannelID, in.ExpectedVersion+1, "channel.archived", in.Now, payload); err != nil {
		return false, ports.ChannelDetail{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return false, ports.ChannelDetail{}, err
	}
	cur.State = "ARCHIVED"
	cur.Version = in.ExpectedVersion + 1
	cur.UpdatedAt = in.Now
	return false, cur, nil
}

// RestoreChannel sets ARCHIVED→ACTIVE (#41).
func (r *CommunityRepo) RestoreChannel(ctx context.Context, in ports.ChannelLifecycleInput) (ports.ChannelDetail, error) {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return ports.ChannelDetail{}, err
	}
	defer tx.Rollback(ctx)

	cur, err := lockChannel(ctx, tx, in.ChannelID)
	if err != nil {
		return ports.ChannelDetail{}, err
	}
	if cur.State != "ARCHIVED" {
		return ports.ChannelDetail{}, ErrInvalidState
	}
	if cur.Version != in.ExpectedVersion {
		return ports.ChannelDetail{}, ErrVersionConflict
	}

	tag, err := tx.Exec(ctx, `
		UPDATE community.channels
		SET state = 'ACTIVE', archived_at = NULL, updated_at = $1, version = version + 1
		WHERE id = $2 AND version = $3`,
		in.Now, in.ChannelID, in.ExpectedVersion)
	if err != nil {
		return ports.ChannelDetail{}, err
	}
	if tag.RowsAffected() == 0 {
		return ports.ChannelDetail{}, ErrVersionConflict
	}

	var pv int64
	if err := bumpPolicyVersion(ctx, tx, cur.CommunityID, in.Now, &pv); err != nil {
		return ports.ChannelDetail{}, err
	}
	if err := insertAudit(ctx, tx, in.AuditID, cur.CommunityID, "CHANNEL", in.ChannelID, in.ActorUserID, "channel.updated", pv, in.Now); err != nil {
		return ports.ChannelDetail{}, err
	}
	payload, _ := json.Marshal(map[string]any{
		"community_id": cur.CommunityID.String(),
		"channel_id":   in.ChannelID.String(),
		"from_state":   "ARCHIVED",
		"to_state":     "ACTIVE",
	})
	if err := insertOutbox(ctx, tx, in.OutboxID, "channel", in.ChannelID, in.ExpectedVersion+1, "channel.updated", in.Now, payload); err != nil {
		return ports.ChannelDetail{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return ports.ChannelDetail{}, err
	}
	cur.State = "ACTIVE"
	cur.Version = in.ExpectedVersion + 1
	cur.UpdatedAt = in.Now
	return cur, nil
}

// SoftDeleteChannel sets state=DELETED (#42). Already DELETED → already=true.
func (r *CommunityRepo) SoftDeleteChannel(ctx context.Context, in ports.ChannelLifecycleInput) (bool, error) {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return false, err
	}
	defer tx.Rollback(ctx)

	var cur ports.ChannelDetail
	err = tx.QueryRow(ctx, `
		SELECT id, community_id, category_id, name, slug, channel_type, visibility, topic,
		       position, slowmode_seconds, nsfw, retention_days, permission_version, state, version, updated_at, user_limit
		FROM community.channels WHERE id = $1 FOR UPDATE`, in.ChannelID,
	).Scan(
		&cur.ID, &cur.CommunityID, &cur.CategoryID, &cur.Name, &cur.Slug, &cur.ChannelType, &cur.Visibility, &cur.Topic,
		&cur.Position, &cur.SlowmodeSeconds, &cur.NSFW, &cur.RetentionDays, &cur.PermissionVersion, &cur.State, &cur.Version, &cur.UpdatedAt, &cur.UserLimit,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return false, ErrNotFound
	}
	if err != nil {
		return false, err
	}
	if cur.State == "DELETED" {
		return true, nil
	}
	if cur.Version != in.ExpectedVersion {
		return false, ErrVersionConflict
	}

	tag, err := tx.Exec(ctx, `
		UPDATE community.channels
		SET state = 'DELETED', updated_at = $1, version = version + 1
		WHERE id = $2 AND version = $3`,
		in.Now, in.ChannelID, in.ExpectedVersion)
	if err != nil {
		return false, err
	}
	if tag.RowsAffected() == 0 {
		return false, ErrVersionConflict
	}

	var pv int64
	if err := bumpPolicyVersion(ctx, tx, cur.CommunityID, in.Now, &pv); err != nil {
		return false, err
	}
	if err := insertAudit(ctx, tx, in.AuditID, cur.CommunityID, "CHANNEL", in.ChannelID, in.ActorUserID, "channel.deleted", pv, in.Now); err != nil {
		return false, err
	}
	payload, _ := json.Marshal(map[string]any{
		"community_id": cur.CommunityID.String(),
		"channel_id":   in.ChannelID.String(),
		"slug":         cur.Slug,
	})
	if err := insertOutbox(ctx, tx, in.OutboxID, "channel", in.ChannelID, in.ExpectedVersion+1, "channel.deleted", in.Now, payload); err != nil {
		return false, err
	}
	if err := tx.Commit(ctx); err != nil {
		return false, err
	}
	return false, nil
}
