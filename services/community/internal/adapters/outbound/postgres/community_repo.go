package postgres

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/devcldkai229/glitch/services/community/internal/domain/role"
	"github.com/devcldkai229/glitch/services/community/internal/ports"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
	"gorm.io/gorm"
)

// CommunityRepo implements ports.CommunityRepository.
type CommunityRepo struct {
	pool *pgxpool.Pool
	gdb  *gorm.DB
}

// NewCommunityRepo wires pgx + GORM handles.
func NewCommunityRepo(db *DB) *CommunityRepo {
	return &CommunityRepo{pool: db.Pool, gdb: db.Gorm}
}

// CountOwned uses idx_communities_owner (IX-4).
func (r *CommunityRepo) CountOwned(ctx context.Context, ownerUserID uuid.UUID) (int, error) {
	var n int
	err := r.pool.QueryRow(ctx, `
		SELECT count(*)::int
		FROM community.communities
		WHERE owner_user_id = $1 AND deleted_at IS NULL`, ownerUserID).Scan(&n)
	if err != nil {
		return 0, fmt.Errorf("postgres: count owned: %w", err)
	}
	return n, nil
}

// SlugAvailable probes uq_communities_slug_active.
func (r *CommunityRepo) SlugAvailable(ctx context.Context, slugNormalized string) (bool, error) {
	var exists bool
	err := r.pool.QueryRow(ctx, `
		SELECT EXISTS (
			SELECT 1 FROM community.communities
			WHERE slug_normalized = $1 AND deleted_at IS NULL
		)`, slugNormalized).Scan(&exists)
	if err != nil {
		return false, fmt.Errorf("postgres: slug available: %w", err)
	}
	return !exists, nil
}

// CreateCommunity runs the §5.1 transaction.
func (r *CommunityRepo) CreateCommunity(ctx context.Context, in ports.CreateCommunityInput) (ports.CreateCommunityResult, error) {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return ports.CreateCommunityResult{}, err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	now := in.Now
	if now.IsZero() {
		now = time.Now().UTC()
	}

	_, err = tx.Exec(ctx, `
		INSERT INTO community.communities (
			id, owner_user_id, slug, slug_normalized, name, description,
			visibility, join_policy, member_limit, member_count, state,
			created_at, updated_at, version
		) VALUES (
			$1,$2,$3,$4,$5,$6,$7,$8,$9,1,'ACTIVE',$10,$10,1
		)`,
		in.ID, in.OwnerUserID, in.Slug, in.SlugNormalized, in.Name, in.Description,
		in.Visibility, in.JoinPolicy, in.MemberLimit, now,
	)
	if err != nil {
		if isUniqueViolation(err) {
			return ports.CreateCommunityResult{}, ErrSlugTaken
		}
		return ports.CreateCommunityResult{}, fmt.Errorf("postgres: insert community: %w", err)
	}

	allowBits := in.EveryoneAllow.BitString()
	denyBits := role.PermissionSet{}.BitString()
	_, err = tx.Exec(ctx, `
		INSERT INTO community.community_roles (
			id, community_id, name, priority, allow_bits, deny_bits, is_default, is_managed,
			created_at, updated_at, version
		) VALUES (
			$1,$2,'@everyone',0,$3::bit(128),$4::bit(128),true,true,$5,$5,1
		)`, in.RoleID, in.ID, allowBits, denyBits, now)
	if err != nil {
		return ports.CreateCommunityResult{}, fmt.Errorf("postgres: insert everyone role: %w", err)
	}

	_, err = tx.Exec(ctx, `
		INSERT INTO community.community_memberships (
			id, community_id, user_id, status, joined_at, created_at, updated_at, version
		) VALUES ($1,$2,$3,'ACTIVE',$4,$4,$4,1)`,
		in.MembershipID, in.ID, in.OwnerUserID, now)
	if err != nil {
		return ports.CreateCommunityResult{}, fmt.Errorf("postgres: insert membership: %w", err)
	}

	_, err = tx.Exec(ctx, `
		INSERT INTO community.channel_categories (
			id, community_id, name, position, state, created_at, updated_at, version
		) VALUES ($1,$2,'Chung',1024,'ACTIVE',$3,$3,1)`,
		in.CategoryID, in.ID, now)
	if err != nil {
		return ports.CreateCommunityResult{}, fmt.Errorf("postgres: insert category: %w", err)
	}

	_, err = tx.Exec(ctx, `
		INSERT INTO community.channels (
			id, community_id, category_id, name, slug, channel_type, visibility,
			position, state, created_at, updated_at, version
		) VALUES
			($1,$3,$4,'general','general','TEXT','INHERIT',1024,'ACTIVE',$5,$5,1),
			($2,$3,$4,'announcements','announcements','ANNOUNCEMENT','INHERIT',2048,'ACTIVE',$5,$5,1)`,
		in.GeneralID, in.AnnouncementsID, in.ID, in.CategoryID, now)
	if err != nil {
		return ports.CreateCommunityResult{}, fmt.Errorf("postgres: insert channels: %w", err)
	}

	_, err = tx.Exec(ctx, `
		INSERT INTO community.access_policy_audit (
			id, community_id, resource_type, resource_id, actor_user_id, action, policy_version, created_at
		) VALUES ($1,$2,'COMMUNITY',$2,$3,'community.created',1,$4)`,
		in.AuditID, in.ID, in.OwnerUserID, now)
	if err != nil {
		return ports.CreateCommunityResult{}, fmt.Errorf("postgres: insert audit: %w", err)
	}

	communityPayload, _ := json.Marshal(map[string]any{
		"community_id":  in.ID.String(),
		"slug":          in.Slug,
		"owner_user_id": in.OwnerUserID.String(),
	})
	generalPayload, _ := json.Marshal(map[string]any{
		"community_id": in.ID.String(),
		"channel_id":   in.GeneralID.String(),
		"slug":         "general",
	})
	announcePayload, _ := json.Marshal(map[string]any{
		"community_id": in.ID.String(),
		"channel_id":   in.AnnouncementsID.String(),
		"slug":         "announcements",
	})

	_, err = tx.Exec(ctx, `
		INSERT INTO community.outbox_events (
			event_id, aggregate_type, aggregate_id, aggregate_version, event_type,
			schema_version, occurred_at, created_at, payload, next_attempt_at
		) VALUES
			($1,'community',$4,1,'community.created',1,$7,$7,$8,$7),
			($2,'channel',$5,1,'channel.created',1,$7,$7,$9,$7),
			($3,'channel',$6,1,'channel.created',1,$7,$7,$10,$7)`,
		in.OutboxCommunity, in.OutboxGeneral, in.OutboxAnnounce,
		in.ID, in.GeneralID, in.AnnouncementsID, now,
		communityPayload, generalPayload, announcePayload,
	)
	if err != nil {
		return ports.CreateCommunityResult{}, fmt.Errorf("postgres: insert outbox: %w", err)
	}

	if err := tx.Commit(ctx); err != nil {
		return ports.CreateCommunityResult{}, err
	}
	return ports.CreateCommunityResult{
		ID:              in.ID,
		Slug:            in.Slug,
		Name:            in.Name,
		Visibility:      in.Visibility,
		JoinPolicy:      in.JoinPolicy,
		MemberCount:     1,
		Version:         1,
		CreatedAt:       now,
		GeneralID:       in.GeneralID,
		AnnouncementsID: in.AnnouncementsID,
	}, nil
}

// ListSidebar implements §5.3.
func (r *CommunityRepo) ListSidebar(ctx context.Context, userID uuid.UUID) ([]ports.SidebarRow, error) {
	rows, err := r.pool.Query(ctx, `
		SELECT c.id, c.slug, c.name, c.icon_object_key, c.member_count, m.joined_at, m.nickname
		FROM community.community_memberships m
		JOIN community.communities c ON c.id = m.community_id
		WHERE m.user_id = $1 AND m.status = 'ACTIVE' AND c.state = 'ACTIVE'
		ORDER BY m.joined_at DESC
		LIMIT 200`, userID)
	if err != nil {
		return nil, fmt.Errorf("postgres: list sidebar: %w", err)
	}
	defer rows.Close()
	out := make([]ports.SidebarRow, 0, 32)
	for rows.Next() {
		var row ports.SidebarRow
		if err := rows.Scan(&row.ID, &row.Slug, &row.Name, &row.IconObjectKey, &row.MemberCount, &row.JoinedAt, &row.Nickname); err != nil {
			return nil, err
		}
		out = append(out, row)
	}
	return out, rows.Err()
}

// GetHeaderByID loads a community by PK.
func (r *CommunityRepo) GetHeaderByID(ctx context.Context, id uuid.UUID) (ports.CommunityHeader, error) {
	return r.scanHeader(ctx, `
		SELECT id, owner_user_id, slug, name, description, icon_object_key, banner_object_key,
		       visibility, join_policy, member_count, member_limit, state, policy_version,
		       version, created_at, updated_at
		FROM community.communities WHERE id = $1 AND deleted_at IS NULL`, id)
}

// GetHeaderBySlug loads via uq_communities_slug_active.
func (r *CommunityRepo) GetHeaderBySlug(ctx context.Context, slugNormalized string) (ports.CommunityHeader, error) {
	return r.scanHeader(ctx, `
		SELECT id, owner_user_id, slug, name, description, icon_object_key, banner_object_key,
		       visibility, join_policy, member_count, member_limit, state, policy_version,
		       version, created_at, updated_at
		FROM community.communities
		WHERE slug_normalized = $1 AND deleted_at IS NULL`, slugNormalized)
}

func (r *CommunityRepo) scanHeader(ctx context.Context, sql string, arg any) (ports.CommunityHeader, error) {
	var h ports.CommunityHeader
	err := r.pool.QueryRow(ctx, sql, arg).Scan(
		&h.ID, &h.OwnerUserID, &h.Slug, &h.Name, &h.Description, &h.IconObjectKey, &h.BannerObjectKey,
		&h.Visibility, &h.JoinPolicy, &h.MemberCount, &h.MemberLimit, &h.State, &h.PolicyVersion,
		&h.Version, &h.CreatedAt, &h.UpdatedAt,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return ports.CommunityHeader{}, ErrNotFound
	}
	if err != nil {
		return ports.CommunityHeader{}, err
	}
	return h, nil
}

// GetHeaderBatch loads header + membership + roles in one round-trip.
func (r *CommunityRepo) GetHeaderBatch(ctx context.Context, idOrSlug string, asUUID bool, userID uuid.UUID) (ports.CommunityHeader, ports.MembershipProbe, []role.RoleBits, error) {
	batch := &pgx.Batch{}
	if asUUID {
		id, err := uuid.Parse(idOrSlug)
		if err != nil {
			return ports.CommunityHeader{}, ports.MembershipProbe{}, nil, ErrNotFound
		}
		batch.Queue(`
			SELECT id, owner_user_id, slug, name, description, icon_object_key, banner_object_key,
			       visibility, join_policy, member_count, member_limit, state, policy_version,
			       version, created_at, updated_at
			FROM community.communities WHERE id = $1 AND deleted_at IS NULL`, id)
		batch.Queue(`
			SELECT id, status FROM community.community_memberships
			WHERE community_id = $1 AND user_id = $2`, id, userID)
		batch.Queue(rolesSQL, id, userID)
	} else {
		batch.Queue(`
			SELECT id, owner_user_id, slug, name, description, icon_object_key, banner_object_key,
			       visibility, join_policy, member_count, member_limit, state, policy_version,
			       version, created_at, updated_at
			FROM community.communities
			WHERE slug_normalized = $1 AND deleted_at IS NULL`, idOrSlug)
		batch.Queue(`
			SELECT m.id, m.status
			FROM community.communities c
			JOIN community.community_memberships m ON m.community_id = c.id AND m.user_id = $2
			WHERE c.slug_normalized = $1 AND c.deleted_at IS NULL`, idOrSlug, userID)
		batch.Queue(`
			SELECT r.allow_bits, r.deny_bits
			FROM community.communities c
			JOIN community.community_roles r ON r.community_id = c.id AND r.is_default
			WHERE c.slug_normalized = $1 AND c.deleted_at IS NULL
			UNION ALL
			SELECT r.allow_bits, r.deny_bits
			FROM community.communities c
			JOIN community.community_memberships m ON m.community_id = c.id AND m.user_id = $2
			JOIN community.membership_role_grants g ON g.membership_id = m.id
			JOIN community.community_roles r ON r.id = g.role_id
			WHERE c.slug_normalized = $1 AND c.deleted_at IS NULL
			  AND (g.expires_at IS NULL OR g.expires_at > now())`, idOrSlug, userID)
	}

	br := r.pool.SendBatch(ctx, batch)
	defer br.Close()

	h, err := scanHeaderRow(br)
	if err != nil {
		return ports.CommunityHeader{}, ports.MembershipProbe{}, nil, err
	}
	mem, err := scanMembership(br)
	if err != nil {
		return ports.CommunityHeader{}, ports.MembershipProbe{}, nil, err
	}
	roles, err := scanRoles(br)
	if err != nil {
		return ports.CommunityHeader{}, ports.MembershipProbe{}, nil, err
	}
	return h, mem, roles, nil
}

const rolesSQL = `
SELECT r.allow_bits, r.deny_bits
FROM community.community_roles r
WHERE r.community_id = $1 AND r.is_default
UNION ALL
SELECT r.allow_bits, r.deny_bits
FROM community.community_memberships m
JOIN community.membership_role_grants g ON g.membership_id = m.id
JOIN community.community_roles r ON r.id = g.role_id
WHERE m.community_id = $1 AND m.user_id = $2
  AND (g.expires_at IS NULL OR g.expires_at > now())`

func scanHeaderRow(br pgx.BatchResults) (ports.CommunityHeader, error) {
	var h ports.CommunityHeader
	err := br.QueryRow().Scan(
		&h.ID, &h.OwnerUserID, &h.Slug, &h.Name, &h.Description, &h.IconObjectKey, &h.BannerObjectKey,
		&h.Visibility, &h.JoinPolicy, &h.MemberCount, &h.MemberLimit, &h.State, &h.PolicyVersion,
		&h.Version, &h.CreatedAt, &h.UpdatedAt,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return ports.CommunityHeader{}, ErrNotFound
	}
	return h, err
}

func scanMembership(br pgx.BatchResults) (ports.MembershipProbe, error) {
	var m ports.MembershipProbe
	err := br.QueryRow().Scan(&m.ID, &m.Status)
	if errors.Is(err, pgx.ErrNoRows) {
		return ports.MembershipProbe{Found: false}, nil
	}
	if err != nil {
		return ports.MembershipProbe{}, err
	}
	m.Found = true
	return m, nil
}

func scanRoles(br pgx.BatchResults) ([]role.RoleBits, error) {
	rows, err := br.Query()
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []role.RoleBits
	for rows.Next() {
		var allow, deny role.PermissionSet
		if err := rows.Scan(&allow, &deny); err != nil {
			return nil, err
		}
		out = append(out, role.RoleBits{Allow: allow, Deny: deny})
	}
	return out, rows.Err()
}

// GetPreviewBatch loads guest preview data in one round-trip (§4.1 #8 / §5.9).
func (r *CommunityRepo) GetPreviewBatch(ctx context.Context, idOrSlug string, asUUID bool) (ports.PreviewData, error) {
	batch := &pgx.Batch{}
	if asUUID {
		id, err := uuid.Parse(idOrSlug)
		if err != nil {
			return ports.PreviewData{}, ErrNotFound
		}
		batch.Queue(`
			SELECT id, owner_user_id, slug, name, description, icon_object_key, banner_object_key,
			       visibility, join_policy, member_count, member_limit, state, policy_version,
			       version, created_at, updated_at
			FROM community.communities WHERE id = $1 AND deleted_at IS NULL`, id)
		batch.Queue(`
			SELECT id, allow_bits, deny_bits
			FROM community.community_roles
			WHERE community_id = $1 AND is_default`, id)
		batch.Queue(`
			SELECT id, name, position
			FROM community.channel_categories
			WHERE community_id = $1 AND state = 'ACTIVE'
			ORDER BY position, id`, id)
		batch.Queue(`
			SELECT id, category_id, name, slug, channel_type, visibility, topic, position, nsfw, permission_version
			FROM community.channels
			WHERE community_id = $1 AND state <> 'DELETED'
			ORDER BY category_id, position, id`, id)
		batch.Queue(`
			SELECT o.channel_id, o.allow_bits, o.deny_bits
			FROM community.channel_permission_overrides o
			JOIN community.community_roles r
			  ON r.id = o.principal_id AND r.community_id = o.community_id AND r.is_default
			WHERE o.community_id = $1 AND o.principal_type = 'ROLE'`, id)
	} else {
		batch.Queue(`
			SELECT id, owner_user_id, slug, name, description, icon_object_key, banner_object_key,
			       visibility, join_policy, member_count, member_limit, state, policy_version,
			       version, created_at, updated_at
			FROM community.communities
			WHERE slug_normalized = $1 AND deleted_at IS NULL`, idOrSlug)
		batch.Queue(`
			SELECT r.id, r.allow_bits, r.deny_bits
			FROM community.communities c
			JOIN community.community_roles r ON r.community_id = c.id AND r.is_default
			WHERE c.slug_normalized = $1 AND c.deleted_at IS NULL`, idOrSlug)
		batch.Queue(`
			SELECT cat.id, cat.name, cat.position
			FROM community.communities c
			JOIN community.channel_categories cat ON cat.community_id = c.id AND cat.state = 'ACTIVE'
			WHERE c.slug_normalized = $1 AND c.deleted_at IS NULL
			ORDER BY cat.position, cat.id`, idOrSlug)
		batch.Queue(`
			SELECT ch.id, ch.category_id, ch.name, ch.slug, ch.channel_type, ch.visibility, ch.topic,
			       ch.position, ch.nsfw, ch.permission_version
			FROM community.communities c
			JOIN community.channels ch ON ch.community_id = c.id AND ch.state <> 'DELETED'
			WHERE c.slug_normalized = $1 AND c.deleted_at IS NULL
			ORDER BY ch.category_id, ch.position, ch.id`, idOrSlug)
		batch.Queue(`
			SELECT o.channel_id, o.allow_bits, o.deny_bits
			FROM community.communities c
			JOIN community.community_roles r ON r.community_id = c.id AND r.is_default
			JOIN community.channel_permission_overrides o
			  ON o.community_id = c.id AND o.principal_type = 'ROLE' AND o.principal_id = r.id
			WHERE c.slug_normalized = $1 AND c.deleted_at IS NULL`, idOrSlug)
	}

	br := r.pool.SendBatch(ctx, batch)
	defer br.Close()

	header, err := scanHeaderRow(br)
	if err != nil {
		return ports.PreviewData{}, err
	}
	everyone, err := scanEveryoneRole(br)
	if err != nil {
		return ports.PreviewData{}, err
	}
	categories, err := scanCategories(br)
	if err != nil {
		return ports.PreviewData{}, err
	}
	channels, err := scanChannels(br)
	if err != nil {
		return ports.PreviewData{}, err
	}
	overrides, err := scanOverrides(br)
	if err != nil {
		return ports.PreviewData{}, err
	}
	return ports.PreviewData{
		Header:     header,
		Everyone:   everyone,
		Categories: categories,
		Channels:   channels,
		Overrides:  overrides,
	}, nil
}

func scanEveryoneRole(br pgx.BatchResults) (ports.EveryoneRole, error) {
	var e ports.EveryoneRole
	err := br.QueryRow().Scan(&e.ID, &e.Allow, &e.Deny)
	if errors.Is(err, pgx.ErrNoRows) {
		return ports.EveryoneRole{}, ErrNotFound
	}
	return e, err
}

func scanCategories(br pgx.BatchResults) ([]ports.CategoryRow, error) {
	rows, err := br.Query()
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]ports.CategoryRow, 0, 8)
	for rows.Next() {
		var row ports.CategoryRow
		if err := rows.Scan(&row.ID, &row.Name, &row.Position); err != nil {
			return nil, err
		}
		out = append(out, row)
	}
	return out, rows.Err()
}

func scanChannels(br pgx.BatchResults) ([]ports.ChannelRow, error) {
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
			&row.Topic, &row.Position, &row.NSFW, &row.PermissionVersion,
		); err != nil {
			return nil, err
		}
		out = append(out, row)
	}
	return out, rows.Err()
}

func scanOverrides(br pgx.BatchResults) ([]ports.ChannelOverrideRow, error) {
	rows, err := br.Query()
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]ports.ChannelOverrideRow, 0, 8)
	for rows.Next() {
		var row ports.ChannelOverrideRow
		if err := rows.Scan(&row.ChannelID, &row.Allow, &row.Deny); err != nil {
			return nil, err
		}
		out = append(out, row)
	}
	return out, rows.Err()
}

// Discover lists public ACTIVE communities newest-first (existing index, no IX-5).
func (r *CommunityRepo) Discover(ctx context.Context, limit int, cursor *ports.DiscoverCursor) ([]ports.DiscoverRow, error) {
	if limit <= 0 || limit > 50 {
		limit = 20
	}
	var rows pgx.Rows
	var err error
	if cursor == nil {
		rows, err = r.pool.Query(ctx, `
			SELECT id, slug, name, icon_object_key, member_count, created_at
			FROM community.communities
			WHERE visibility = 'PUBLIC' AND state = 'ACTIVE' AND deleted_at IS NULL
			ORDER BY created_at DESC, id DESC
			LIMIT $1`, limit)
	} else {
		rows, err = r.pool.Query(ctx, `
			SELECT id, slug, name, icon_object_key, member_count, created_at
			FROM community.communities
			WHERE visibility = 'PUBLIC' AND state = 'ACTIVE' AND deleted_at IS NULL
			  AND (created_at, id) < ($1, $2)
			ORDER BY created_at DESC, id DESC
			LIMIT $3`, cursor.CreatedAt, cursor.ID, limit)
	}
	if err != nil {
		return nil, fmt.Errorf("postgres: discover: %w", err)
	}
	defer rows.Close()
	out := make([]ports.DiscoverRow, 0, limit)
	for rows.Next() {
		var row ports.DiscoverRow
		if err := rows.Scan(&row.ID, &row.Slug, &row.Name, &row.IconObjectKey, &row.MemberCount, &row.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, row)
	}
	return out, rows.Err()
}

// PatchCommunity updates via GORM with optimistic concurrency, then writes audit+outbox in the same GORM TX.
func (r *CommunityRepo) PatchCommunity(ctx context.Context, in ports.PatchCommunityInput) (ports.CommunityHeader, error) {
	var result ports.CommunityHeader
	err := r.gdb.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		updates := map[string]any{
			"updated_at": in.Now,
			"version":    gorm.Expr("version + 1"),
		}
		if in.Name != nil {
			updates["name"] = *in.Name
		}
		if in.Description != nil {
			updates["description"] = *in.Description
		}
		if in.Visibility != nil {
			updates["visibility"] = *in.Visibility
		}
		if in.JoinPolicy != nil {
			updates["join_policy"] = *in.JoinPolicy
		}
		if in.IconObjectKey != nil {
			updates["icon_object_key"] = *in.IconObjectKey
		}
		if in.BannerObjectKey != nil {
			updates["banner_object_key"] = *in.BannerObjectKey
		}
		res := tx.Table("community.communities").
			Where("id = ? AND version = ? AND deleted_at IS NULL", in.ID, in.ExpectedVersion).
			Updates(updates)
		if res.Error != nil {
			return res.Error
		}
		if res.RowsAffected == 0 {
			return ErrVersionConflict
		}

		var row struct {
			ID              uuid.UUID
			OwnerUserID     uuid.UUID
			Slug            string
			Name            string
			Description     *string
			IconObjectKey   *string
			BannerObjectKey *string
			Visibility      string
			JoinPolicy      string
			MemberCount     int
			MemberLimit     *int
			State           string
			PolicyVersion   int64
			Version         int64
			CreatedAt       time.Time
			UpdatedAt       time.Time
		}
		if err := tx.Table("community.communities").
			Select("id, owner_user_id, slug, name, description, icon_object_key, banner_object_key, visibility, join_policy, member_count, member_limit, state, policy_version, version, created_at, updated_at").
			Where("id = ?", in.ID).
			Take(&row).Error; err != nil {
			return err
		}

		if err := tx.Exec(`
			INSERT INTO community.access_policy_audit (
				id, community_id, resource_type, resource_id, actor_user_id, action, policy_version, created_at
			) VALUES (?, ?, 'COMMUNITY', ?, ?, 'community.updated', ?, ?)`,
			in.AuditID, in.ID, in.ID, in.ActorUserID, row.PolicyVersion, in.Now,
		).Error; err != nil {
			return err
		}

		payload, _ := json.Marshal(map[string]any{
			"community_id": in.ID.String(),
			"version":      row.Version,
		})
		if err := tx.Exec(`
			INSERT INTO community.outbox_events (
				event_id, aggregate_type, aggregate_id, aggregate_version, event_type,
				schema_version, occurred_at, created_at, payload, next_attempt_at
			) VALUES (?, 'community', ?, ?, 'community.updated', 1, ?, ?, ?::jsonb, ?)`,
			in.OutboxID, in.ID, row.Version, in.Now, in.Now, string(payload), in.Now,
		).Error; err != nil {
			return err
		}

		result = ports.CommunityHeader{
			ID: row.ID, OwnerUserID: row.OwnerUserID, Slug: row.Slug, Name: row.Name,
			Description: row.Description, IconObjectKey: row.IconObjectKey, BannerObjectKey: row.BannerObjectKey,
			Visibility: row.Visibility, JoinPolicy: row.JoinPolicy, MemberCount: row.MemberCount,
			MemberLimit: row.MemberLimit, State: row.State, PolicyVersion: row.PolicyVersion,
			Version: row.Version, CreatedAt: row.CreatedAt, UpdatedAt: row.UpdatedAt,
		}
		return nil
	})
	if err != nil {
		return ports.CommunityHeader{}, err
	}
	return result, nil
}

// TransitionLifecycle archives, restores, or soft-deletes a community in one GORM TX.
func (r *CommunityRepo) TransitionLifecycle(ctx context.Context, in ports.LifecycleInput) (ports.CommunityHeader, error) {
	var result ports.CommunityHeader
	err := r.gdb.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var cur struct {
			ID              uuid.UUID
			OwnerUserID     uuid.UUID
			Slug            string
			Name            string
			Description     *string
			IconObjectKey   *string
			BannerObjectKey *string
			Visibility      string
			JoinPolicy      string
			MemberCount     int
			MemberLimit     *int
			State           string
			PolicyVersion   int64
			Version         int64
			CreatedAt       time.Time
			UpdatedAt       time.Time
		}
		q := tx.Table("community.communities").
			Select("id, owner_user_id, slug, name, description, icon_object_key, banner_object_key, visibility, join_policy, member_count, member_limit, state, policy_version, version, created_at, updated_at").
			Where("id = ? AND version = ? AND deleted_at IS NULL", in.ID, in.ExpectedVersion)
		if err := q.Take(&cur).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return ErrVersionConflict
			}
			return err
		}

		updates := map[string]any{
			"updated_at":     in.Now,
			"version":        gorm.Expr("version + 1"),
			"policy_version": gorm.Expr("policy_version + 1"),
		}
		var auditAction, eventType string
		fromState := cur.State

		switch in.Action {
		case ports.LifecycleArchive:
			if cur.State != "ACTIVE" {
				return ErrInvalidState
			}
			updates["state"] = "ARCHIVED"
			updates["archived_at"] = in.Now
			auditAction = "community.archived"
			eventType = "community.archived"
		case ports.LifecycleRestore:
			if cur.State != "ARCHIVED" {
				return ErrInvalidState
			}
			updates["state"] = "ACTIVE"
			updates["archived_at"] = nil
			auditAction = "community.restored"
			eventType = "community.restored"
		case ports.LifecycleDelete:
			if cur.State == "DELETED" {
				return ErrNotFound
			}
			updates["state"] = "DELETED"
			updates["deleted_at"] = in.Now
			if cur.State == "ACTIVE" {
				updates["archived_at"] = in.Now
			}
			auditAction = "community.deleting"
			eventType = "community.deleting"
		default:
			return ErrInvalidState
		}

		res := tx.Table("community.communities").
			Where("id = ? AND version = ? AND deleted_at IS NULL", in.ID, in.ExpectedVersion).
			Updates(updates)
		if res.Error != nil {
			return res.Error
		}
		if res.RowsAffected == 0 {
			return ErrVersionConflict
		}

		var row struct {
			ID              uuid.UUID
			OwnerUserID     uuid.UUID
			Slug            string
			Name            string
			Description     *string
			IconObjectKey   *string
			BannerObjectKey *string
			Visibility      string
			JoinPolicy      string
			MemberCount     int
			MemberLimit     *int
			State           string
			PolicyVersion   int64
			Version         int64
			CreatedAt       time.Time
			UpdatedAt       time.Time
		}
		if err := tx.Table("community.communities").
			Select("id, owner_user_id, slug, name, description, icon_object_key, banner_object_key, visibility, join_policy, member_count, member_limit, state, policy_version, version, created_at, updated_at").
			Where("id = ?", in.ID).
			Take(&row).Error; err != nil {
			return err
		}

		if err := tx.Exec(`
			INSERT INTO community.access_policy_audit (
				id, community_id, resource_type, resource_id, actor_user_id, action, policy_version, created_at
			) VALUES (?, ?, 'COMMUNITY', ?, ?, ?, ?, ?)`,
			in.AuditID, in.ID, in.ID, in.ActorUserID, auditAction, row.PolicyVersion, in.Now,
		).Error; err != nil {
			return err
		}

		payload, _ := json.Marshal(map[string]any{
			"community_id":   in.ID.String(),
			"from_state":     fromState,
			"to_state":       row.State,
			"version":        row.Version,
			"policy_version": row.PolicyVersion,
		})
		if err := tx.Exec(`
			INSERT INTO community.outbox_events (
				event_id, aggregate_type, aggregate_id, aggregate_version, event_type,
				schema_version, occurred_at, created_at, payload, next_attempt_at
			) VALUES (?, 'community', ?, ?, ?, 1, ?, ?, ?::jsonb, ?)`,
			in.OutboxID, in.ID, row.Version, eventType, in.Now, in.Now, string(payload), in.Now,
		).Error; err != nil {
			return err
		}

		result = ports.CommunityHeader{
			ID: row.ID, OwnerUserID: row.OwnerUserID, Slug: row.Slug, Name: row.Name,
			Description: row.Description, IconObjectKey: row.IconObjectKey, BannerObjectKey: row.BannerObjectKey,
			Visibility: row.Visibility, JoinPolicy: row.JoinPolicy, MemberCount: row.MemberCount,
			MemberLimit: row.MemberLimit, State: row.State, PolicyVersion: row.PolicyVersion,
			Version: row.Version, CreatedAt: row.CreatedAt, UpdatedAt: row.UpdatedAt,
		}
		return nil
	})
	if err != nil {
		return ports.CommunityHeader{}, err
	}
	return result, nil
}

func isUniqueViolation(err error) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && pgErr.Code == "23505"
}
