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
			settings, created_at, updated_at, version
		) VALUES (
			$1,$2,$3,$4,$5,$6,$7,$8,$9,1,'ACTIVE',$11,$10,$10,1
		)`,
		in.ID, in.OwnerUserID, in.Slug, in.SlugNormalized, in.Name, in.Description,
		in.Visibility, in.JoinPolicy, in.MemberLimit, now, createSettings(in.TopicKeys),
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
			schema_version, occurred_at, created_at, payload, next_attempt_at, traceparent
		) VALUES
			($1,'community',$4,1,'community.created',1,$7,$7,$8,$7, $11),
			($2,'channel',$5,1,'channel.created',1,$7,$7,$9,$7, $11),
			($3,'channel',$6,1,'channel.created',1,$7,$7,$10,$7, $11)`,
		in.OutboxCommunity, in.OutboxGeneral, in.OutboxAnnounce,
		in.ID, in.GeneralID, in.AnnouncementsID, now,
		communityPayload, generalPayload, announcePayload, traceOf(ctx),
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

const communityHeaderSelect = `
		SELECT id, owner_user_id, slug, name, description, icon_object_key, banner_object_key,
		       visibility, join_policy, member_count, member_limit, state, policy_version,
		       rules_version, settings, version, created_at, updated_at, primary_language
		FROM community.communities`

// GetHeaderByID loads a community by PK.
func (r *CommunityRepo) GetHeaderByID(ctx context.Context, id uuid.UUID) (ports.CommunityHeader, error) {
	return r.scanHeader(ctx, communityHeaderSelect+`
		WHERE id = $1 AND deleted_at IS NULL`, id)
}

// GetHeaderBySlug loads via uq_communities_slug_active.
func (r *CommunityRepo) GetHeaderBySlug(ctx context.Context, slugNormalized string) (ports.CommunityHeader, error) {
	return r.scanHeader(ctx, communityHeaderSelect+`
		WHERE slug_normalized = $1 AND deleted_at IS NULL`, slugNormalized)
}

func (r *CommunityRepo) scanHeader(ctx context.Context, sql string, arg any) (ports.CommunityHeader, error) {
	var h ports.CommunityHeader
	var settings []byte
	err := r.pool.QueryRow(ctx, sql, arg).Scan(
		&h.ID, &h.OwnerUserID, &h.Slug, &h.Name, &h.Description, &h.IconObjectKey, &h.BannerObjectKey,
		&h.Visibility, &h.JoinPolicy, &h.MemberCount, &h.MemberLimit, &h.State, &h.PolicyVersion,
		&h.RulesVersion, &settings, &h.Version, &h.CreatedAt, &h.UpdatedAt, &h.PrimaryLanguage,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return ports.CommunityHeader{}, ErrNotFound
	}
	if err != nil {
		return ports.CommunityHeader{}, err
	}
	if err := headerSettings(&h, settings); err != nil {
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
		batch.Queue(communityHeaderSelect+`
			WHERE id = $1 AND deleted_at IS NULL`, id)
		batch.Queue(`
			SELECT id, status FROM community.community_memberships
			WHERE community_id = $1 AND user_id = $2`, id, userID)
		batch.Queue(rolesSQL, id, userID)
	} else {
		batch.Queue(communityHeaderSelect+`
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
	var settings []byte
	err := br.QueryRow().Scan(
		&h.ID, &h.OwnerUserID, &h.Slug, &h.Name, &h.Description, &h.IconObjectKey, &h.BannerObjectKey,
		&h.Visibility, &h.JoinPolicy, &h.MemberCount, &h.MemberLimit, &h.State, &h.PolicyVersion,
		&h.RulesVersion, &settings, &h.Version, &h.CreatedAt, &h.UpdatedAt, &h.PrimaryLanguage,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return ports.CommunityHeader{}, ErrNotFound
	}
	if err != nil {
		return ports.CommunityHeader{}, err
	}
	if err := headerSettings(&h, settings); err != nil {
		return ports.CommunityHeader{}, err
	}
	return h, nil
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
		batch.Queue(communityHeaderSelect+`
			WHERE id = $1 AND deleted_at IS NULL`, id)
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
		batch.Queue(communityHeaderSelect+`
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
			SELECT id, slug, name, description, icon_object_key, banner_object_key,
			       settings->'topic_keys', member_count, created_at
			FROM community.communities
			WHERE visibility = 'PUBLIC' AND state = 'ACTIVE' AND deleted_at IS NULL
			ORDER BY created_at DESC, id DESC
			LIMIT $1`, limit)
	} else {
		rows, err = r.pool.Query(ctx, `
			SELECT id, slug, name, description, icon_object_key, banner_object_key,
			       settings->'topic_keys', member_count, created_at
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
		var topics []byte
		if err := rows.Scan(&row.ID, &row.Slug, &row.Name, &row.Description, &row.IconObjectKey,
			&row.BannerObjectKey, &topics, &row.MemberCount, &row.CreatedAt); err != nil {
			return nil, err
		}
		if len(topics) > 0 {
			_ = json.Unmarshal(topics, &row.TopicKeys) // malformed → no topics, never a failed listing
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
		if in.PrimaryLanguage != nil {
			if *in.PrimaryLanguage == "" {
				updates["primary_language"] = nil
			} else {
				updates["primary_language"] = *in.PrimaryLanguage
			}
		}
		if in.Rules != nil || in.AI != nil || in.TopicKeys != nil {
			var cur struct {
				Settings []byte `gorm:"column:settings"`
			}
			if err := tx.Table("community.communities").
				Select("settings").
				Where("id = ? AND version = ? AND deleted_at IS NULL", in.ID, in.ExpectedVersion).
				Take(&cur).Error; err != nil {
				if errors.Is(err, gorm.ErrRecordNotFound) {
					return ErrVersionConflict
				}
				return err
			}
			merged := cur.Settings
			var err error
			if in.Rules != nil {
				if merged, err = mergeSettingsRules(merged, *in.Rules); err != nil {
					return err
				}
				updates["rules_version"] = gorm.Expr("rules_version + 1")
			}
			if in.AI != nil {
				if merged, err = mergeSettingsAI(merged, *in.AI); err != nil {
					return err
				}
			}
			if in.TopicKeys != nil {
				if merged, err = mergeSettingsTopics(merged, *in.TopicKeys); err != nil {
					return err
				}
			}
			updates["settings"] = merged
		}
		res := tx.Table("community.communities").
			Where("id = ? AND version = ? AND deleted_at IS NULL", in.ID, in.ExpectedVersion).
			Updates(updates)
		if res.Error != nil {
			return opsHeld(res.Error)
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
			PrimaryLanguage *string `gorm:"column:primary_language"`
			Visibility      string
			JoinPolicy      string
			MemberCount     int
			MemberLimit     *int
			State           string
			PolicyVersion   int64
			RulesVersion    int
			Settings        []byte
			Version         int64
			CreatedAt       time.Time
			UpdatedAt       time.Time
		}
		if err := tx.Table("community.communities").
			Select("id, owner_user_id, slug, name, description, icon_object_key, banner_object_key, visibility, join_policy, member_count, member_limit, state, policy_version, rules_version, settings, version, created_at, updated_at, primary_language").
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
				schema_version, occurred_at, created_at, payload, next_attempt_at, traceparent
			) VALUES (?, 'community', ?, ?, 'community.updated', 1, ?, ?, ?::jsonb, ?, ?)`,
			in.OutboxID, in.ID, row.Version, in.Now, in.Now, string(payload), in.Now, traceOf(ctx),
		).Error; err != nil {
			return err
		}

		if in.AI != nil {
			ids := make([]string, 0, len(in.AI.DisabledChannelIDs))
			for _, id := range in.AI.DisabledChannelIDs {
				ids = append(ids, id.String())
			}
			aiPayload, _ := json.Marshal(map[string]any{
				"community_id":         in.ID.String(),
				"enabled":              in.AI.Enabled,
				"disabled_channel_ids": ids,
				"version":              row.Version,
			})
			if err := tx.Exec(`
				INSERT INTO community.outbox_events (
					event_id, aggregate_type, aggregate_id, aggregate_version, event_type,
					schema_version, occurred_at, created_at, payload, next_attempt_at, traceparent
				) VALUES (?, 'community', ?, ?, 'community.ai_settings_changed', 1, ?, ?, ?::jsonb, ?, ?)`,
				in.AIOutboxID, in.ID, row.Version, in.Now, in.Now, string(aiPayload), in.Now, traceOf(ctx),
			).Error; err != nil {
				return err
			}
		}

		rules, err := rulesFromSettings(row.Settings)
		if err != nil {
			return err
		}
		result = ports.CommunityHeader{
			ID: row.ID, OwnerUserID: row.OwnerUserID, Slug: row.Slug, Name: row.Name,
			Description: row.Description, IconObjectKey: row.IconObjectKey, BannerObjectKey: row.BannerObjectKey,
			Visibility: row.Visibility, JoinPolicy: row.JoinPolicy, MemberCount: row.MemberCount,
			MemberLimit: row.MemberLimit, State: row.State, PolicyVersion: row.PolicyVersion,
			Rules: rules, RulesVersion: row.RulesVersion, AI: aiFromSettings(row.Settings),
			TopicKeys: topicsFromSettings(row.Settings), PrimaryLanguage: row.PrimaryLanguage,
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
			return opsHeld(res.Error)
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
				schema_version, occurred_at, created_at, payload, next_attempt_at, traceparent
			) VALUES (?, 'community', ?, ?, ?, 1, ?, ?, ?::jsonb, ?, ?)`,
			in.OutboxID, in.ID, row.Version, eventType, in.Now, in.Now, string(payload), in.Now, traceOf(ctx),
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

// JoinCommunity implements §5.4 (membership upsert + guarded member_count + outbox).
func (r *CommunityRepo) JoinCommunity(ctx context.Context, in ports.JoinInput) (ports.JoinResult, error) {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return ports.JoinResult{}, err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	now := in.Now
	if now.IsZero() {
		now = time.Now().UTC()
	}
	var joinedAt any
	if in.TargetStatus == "ACTIVE" {
		joinedAt = now
	}

	var mid uuid.UUID
	err = tx.QueryRow(ctx, `
		INSERT INTO community.community_memberships (id, community_id, user_id, status, joined_at, created_at, updated_at, version)
		VALUES ($1, $2, $3, $4, $5, $6, $6, 1)
		ON CONFLICT (community_id, user_id) DO UPDATE
		   SET status = EXCLUDED.status,
		       joined_at = EXCLUDED.joined_at,
		       left_at = NULL,
		       banned_until = NULL,
		       ban_reason = NULL,
		       version = community.community_memberships.version + 1,
		       updated_at = EXCLUDED.updated_at
		 WHERE community.community_memberships.status IN ('LEFT', 'KICKED', 'INVITED')
		    OR (community.community_memberships.status = 'BANNED'
		        AND community.community_memberships.banned_until IS NOT NULL
		        AND community.community_memberships.banned_until <= $6)
		RETURNING id`,
		in.MembershipID, in.CommunityID, in.UserID, in.TargetStatus, joinedAt, now,
	).Scan(&mid)

	created := true
	status := in.TargetStatus
	if err != nil {
		if !errors.Is(err, pgx.ErrNoRows) {
			return ports.JoinResult{}, fmt.Errorf("postgres: join upsert: %w", err)
		}
		created = false
		var curStatus string
		var curID uuid.UUID
		var bannedUntil *time.Time
		err = tx.QueryRow(ctx, `
			SELECT id, status, banned_until
			FROM community.community_memberships
			WHERE community_id = $1 AND user_id = $2`,
			in.CommunityID, in.UserID,
		).Scan(&curID, &curStatus, &bannedUntil)
		if err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return ports.JoinResult{}, ErrNotFound
			}
			return ports.JoinResult{}, err
		}
		mid = curID
		status = curStatus
		switch curStatus {
		case "ACTIVE", "PENDING":
			// idempotent
		case "BANNED":
			if bannedUntil == nil || bannedUntil.After(now) {
				return ports.JoinResult{}, ErrBanned
			}
			return ports.JoinResult{}, ErrBanned
		default:
			return ports.JoinResult{}, ErrInvalidState
		}
	}

	if created {
		_, err = tx.Exec(ctx, `
			INSERT INTO community.access_policy_audit (
				id, community_id, resource_type, resource_id, actor_user_id, action, policy_version, created_at
			) VALUES ($1, $2, 'MEMBERSHIP', $3, $4, $5, 0, $6)`,
			in.AuditID, in.CommunityID, mid, in.UserID, "member.joined", now,
		)
		if err != nil {
			return ports.JoinResult{}, fmt.Errorf("postgres: join audit: %w", err)
		}
		payload := map[string]any{
			"community_id":  in.CommunityID.String(),
			"user_id":       in.UserID.String(),
			"membership_id": mid.String(),
			"status":        status,
		}
		if in.IdempotencyKey != nil {
			payload["idempotency_key"] = in.IdempotencyKey.String()
		}
		// A PENDING membership is a join request: name who can resolve it so
		// Notification can tell them without asking Community for permissions.
		if status == "PENDING" {
			approvers, err := joinApprovers(ctx, tx, in.CommunityID, now)
			if err != nil {
				return ports.JoinResult{}, err
			}
			payload["approver_user_ids"] = approvers
		}
		raw, _ := json.Marshal(payload)
		_, err = tx.Exec(ctx, `
			INSERT INTO community.outbox_events (
				event_id, aggregate_type, aggregate_id, aggregate_version, event_type,
				schema_version, occurred_at, created_at, payload, next_attempt_at, traceparent
			) VALUES ($1, 'membership', $2, 1, 'member.joined', 1, $3, $3, $4::jsonb, $3, $5)`,
			in.OutboxID, mid, now, string(raw), traceOf(ctx),
		)
		if err != nil {
			return ports.JoinResult{}, fmt.Errorf("postgres: join outbox: %w", err)
		}
	}

	// Last, because it locks the community's row: everyone joining at the same
	// moment waits here, so the lock covers this statement and the commit only.
	// A full community rolls everything above back.
	memberCount := 0
	if status == "ACTIVE" && created {
		err = tx.QueryRow(ctx, `
			UPDATE community.communities
			   SET member_count = member_count + 1, updated_at = $2
			 WHERE id = $1 AND state = 'ACTIVE'
			   AND (member_limit IS NULL OR member_count < member_limit)
			RETURNING member_count`,
			in.CommunityID, now,
		).Scan(&memberCount)
		if err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return ports.JoinResult{}, ErrCommunityFull
			}
			return ports.JoinResult{}, fmt.Errorf("postgres: join count: %w", err)
		}
	} else {
		_ = tx.QueryRow(ctx, `SELECT member_count FROM community.communities WHERE id = $1`, in.CommunityID).Scan(&memberCount)
	}

	if err := tx.Commit(ctx); err != nil {
		return ports.JoinResult{}, err
	}
	return ports.JoinResult{
		MembershipID: mid,
		Status:       status,
		MemberCount:  memberCount,
		Created:      created,
	}, nil
}

// LeaveCommunity implements §5.6 leave path (caller enforces owner block).
func (r *CommunityRepo) LeaveCommunity(ctx context.Context, in ports.LeaveInput) error {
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

	_, err = tx.Exec(ctx, `
		UPDATE community.community_memberships
		   SET status = 'LEFT', left_at = $3, roles_version = roles_version + 1,
		       version = version + 1, updated_at = $3
		 WHERE id = $1 AND community_id = $2`,
		mid, in.CommunityID, now,
	)
	if err != nil {
		return fmt.Errorf("postgres: leave update: %w", err)
	}

	_, err = tx.Exec(ctx, `DELETE FROM community.membership_role_grants WHERE membership_id = $1`, mid)
	if err != nil {
		return fmt.Errorf("postgres: leave grants: %w", err)
	}

	tag, err := tx.Exec(ctx, `
		UPDATE community.communities
		   SET member_count = member_count - 1, updated_at = $2
		 WHERE id = $1 AND member_count > 0`,
		in.CommunityID, now,
	)
	if err != nil {
		return fmt.Errorf("postgres: leave count: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return ErrInvalidState
	}

	_, err = tx.Exec(ctx, `
		INSERT INTO community.access_policy_audit (
			id, community_id, resource_type, resource_id, actor_user_id, action, policy_version, created_at
		) VALUES ($1, $2, 'MEMBERSHIP', $3, $4, 'member.left', 0, $5)`,
		in.AuditID, in.CommunityID, mid, in.UserID, now,
	)
	if err != nil {
		return fmt.Errorf("postgres: leave audit: %w", err)
	}
	payload, _ := json.Marshal(map[string]any{
		"community_id":  in.CommunityID.String(),
		"user_id":       in.UserID.String(),
		"membership_id": mid.String(),
	})
	_, err = tx.Exec(ctx, `
		INSERT INTO community.outbox_events (
			event_id, aggregate_type, aggregate_id, aggregate_version, event_type,
			schema_version, occurred_at, created_at, payload, next_attempt_at, traceparent
		) VALUES ($1, 'membership', $2, 1, 'member.left', 1, $3, $3, $4::jsonb, $3, $5)`,
		in.OutboxID, mid, now, string(payload), traceOf(ctx),
	)
	if err != nil {
		return fmt.Errorf("postgres: leave outbox: %w", err)
	}

	return tx.Commit(ctx)
}

// ListMembers implements IX-1 keyset + grants batch (§5.5 member list).
// ListMembers returns ACTIVE members with role ids in one RTT (CTE page + grants join; IX-1).
func (r *CommunityRepo) ListMembers(ctx context.Context, communityID uuid.UUID, cursor *ports.MemberCursor, limit int) ([]ports.MemberListRow, error) {
	if limit <= 0 {
		limit = 50
	}
	if limit > 100 {
		limit = 100
	}

	// Dependent Batch cannot reduce RTT (grants need membership ids). One SQL CTE keeps 1 RTT.
	var (
		rows pgx.Rows
		err  error
	)
	const selectSQL = `
		WITH page AS (
			SELECT id, user_id, nickname, joined_at, muted_until
			FROM community.community_memberships
			WHERE community_id = $1 AND status = 'ACTIVE' AND joined_at IS NOT NULL
			  %s
			ORDER BY joined_at, id
			LIMIT $%d
		)
		SELECT p.id, p.user_id, p.nickname, p.joined_at, p.muted_until, g.role_id
		FROM page p
		LEFT JOIN community.membership_role_grants g ON g.membership_id = p.id
		ORDER BY p.joined_at, p.id`

	if cursor == nil {
		q := fmt.Sprintf(selectSQL, "", 2)
		rows, err = r.pool.Query(ctx, q, communityID, limit)
	} else {
		q := fmt.Sprintf(selectSQL, "AND (joined_at, id) > ($2, $3)", 4)
		rows, err = r.pool.Query(ctx, q, communityID, cursor.JoinedAt, cursor.ID, limit)
	}
	if err != nil {
		return nil, fmt.Errorf("postgres: list members: %w", err)
	}
	defer rows.Close()

	out := make([]ports.MemberListRow, 0, limit)
	index := make(map[uuid.UUID]int, limit)
	for rows.Next() {
		var (
			id, userID uuid.UUID
			nickname   *string
			joinedAt   time.Time
			mutedUntil *time.Time
			roleID     *uuid.UUID
		)
		if err := rows.Scan(&id, &userID, &nickname, &joinedAt, &mutedUntil, &roleID); err != nil {
			return nil, err
		}
		i, ok := index[id]
		if !ok {
			i = len(out)
			index[id] = i
			out = append(out, ports.MemberListRow{
				ID: id, UserID: userID, Nickname: nickname, JoinedAt: joinedAt, MutedUntil: mutedUntil,
				RoleIDs: []uuid.UUID{},
			})
		}
		if roleID != nil {
			out[i].RoleIDs = append(out[i].RoleIDs, *roleID)
		}
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return out, nil
}

// GetMemberCard loads one ACTIVE membership + role ids (1 batch).
func (r *CommunityRepo) GetMemberCard(ctx context.Context, communityID, userID uuid.UUID) (ports.MemberCard, error) {
	batch := &pgx.Batch{}
	batch.Queue(`
		SELECT id, user_id, nickname, joined_at, muted_until, status, version
		FROM community.community_memberships
		WHERE community_id = $1 AND user_id = $2 AND status = 'ACTIVE'`, communityID, userID)
	batch.Queue(`
		SELECT g.role_id
		FROM community.community_memberships m
		JOIN community.membership_role_grants g ON g.membership_id = m.id
		WHERE m.community_id = $1 AND m.user_id = $2 AND m.status = 'ACTIVE'`, communityID, userID)
	br := r.pool.SendBatch(ctx, batch)
	defer br.Close()

	var card ports.MemberCard
	err := br.QueryRow().Scan(&card.MembershipID, &card.UserID, &card.Nickname, &card.JoinedAt, &card.MutedUntil, &card.Status, &card.Version)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return ports.MemberCard{}, ErrNotFound
		}
		return ports.MemberCard{}, err
	}
	roleRows, err := br.Query()
	if err != nil {
		return ports.MemberCard{}, err
	}
	defer roleRows.Close()
	card.RoleIDs = []uuid.UUID{}
	for roleRows.Next() {
		var rid uuid.UUID
		if err := roleRows.Scan(&rid); err != nil {
			return ports.MemberCard{}, err
		}
		card.RoleIDs = append(card.RoleIDs, rid)
	}
	return card, roleRows.Err()
}

// LoadAuthzSnapshot loads §5.2 Q1–Q4 in one pgx.Batch.
func (r *CommunityRepo) LoadAuthzSnapshot(ctx context.Context, communityID, userID uuid.UUID, channelID *uuid.UUID) (ports.AuthzSnapshot, error) {
	batch := &pgx.Batch{}
	batch.Queue(`
		SELECT m.id, m.status, m.banned_until, m.muted_until, m.roles_version,
		       c.owner_user_id, c.state, c.policy_version
		FROM community.community_memberships m
		JOIN community.communities c ON c.id = m.community_id
		WHERE m.community_id = $1 AND m.user_id = $2 AND c.deleted_at IS NULL`,
		communityID, userID)
	batch.Queue(`
		SELECT r.id, r.allow_bits, r.deny_bits, r.is_default, r.priority
		FROM community.community_roles r
		WHERE r.community_id = $1 AND r.is_default
		UNION ALL
		SELECT r.id, r.allow_bits, r.deny_bits, r.is_default, r.priority
		FROM community.community_memberships m
		JOIN community.membership_role_grants g ON g.membership_id = m.id
		JOIN community.community_roles r ON r.id = g.role_id
		WHERE m.community_id = $1 AND m.user_id = $2
		  AND (g.expires_at IS NULL OR g.expires_at > now())`, communityID, userID)

	hasChannel := channelID != nil && *channelID != uuid.Nil
	if hasChannel {
		batch.Queue(`
			SELECT id, community_id, visibility, state, channel_type, permission_version, slowmode_seconds
			FROM community.channels WHERE id = $1`, *channelID)
		batch.Queue(`
			SELECT principal_type, principal_id, allow_bits, deny_bits
			FROM community.channel_permission_overrides
			WHERE channel_id = $1`, *channelID)
	}

	br := r.pool.SendBatch(ctx, batch)
	defer br.Close()

	var snap ports.AuthzSnapshot
	err := br.QueryRow().Scan(
		&snap.MembershipID, &snap.MemberStatus, &snap.BannedUntil, &snap.MutedUntil, &snap.RolesVersion,
		&snap.OwnerUserID, &snap.CommunityState, &snap.PolicyVersion,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return ports.AuthzSnapshot{Found: false}, nil
		}
		return ports.AuthzSnapshot{}, err
	}
	snap.Found = true

	roleRows, err := br.Query()
	if err != nil {
		return ports.AuthzSnapshot{}, err
	}
	for roleRows.Next() {
		var er role.EvalRole
		var allow, deny role.PermissionSet
		if err := roleRows.Scan(&er.ID, &allow, &deny, &er.IsDefault, &er.Priority); err != nil {
			roleRows.Close()
			return ports.AuthzSnapshot{}, err
		}
		er.Allow, er.Deny = allow, deny
		snap.Roles = append(snap.Roles, er)
	}
	roleRows.Close()
	if err := roleRows.Err(); err != nil {
		return ports.AuthzSnapshot{}, err
	}

	if hasChannel {
		var ch role.ChannelEval
		err = br.QueryRow().Scan(
			&ch.ID, &ch.CommunityID, &ch.Visibility, &ch.State, &ch.ChannelType, &ch.PermissionVersion, &ch.SlowmodeSeconds,
		)
		if err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return ports.AuthzSnapshot{}, ErrNotFound
			}
			return ports.AuthzSnapshot{}, err
		}
		snap.Channel = &ch

		orows, err := br.Query()
		if err != nil {
			return ports.AuthzSnapshot{}, err
		}
		for orows.Next() {
			var o role.ChannelOverride
			var allow, deny role.PermissionSet
			if err := orows.Scan(&o.PrincipalType, &o.PrincipalID, &allow, &deny); err != nil {
				orows.Close()
				return ports.AuthzSnapshot{}, err
			}
			o.Allow, o.Deny = allow, deny
			snap.Overrides = append(snap.Overrides, o)
		}
		orows.Close()
		if err := orows.Err(); err != nil {
			return ports.AuthzSnapshot{}, err
		}
	}

	return snap, nil
}

// PatchMembership updates nickname and/or muted_until with optimistic concurrency.
func (r *CommunityRepo) PatchMembership(ctx context.Context, in ports.PatchMembershipInput) (ports.MemberCard, error) {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return ports.MemberCard{}, err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	now := in.Now
	if now.IsZero() {
		now = time.Now().UTC()
	}

	var mid uuid.UUID
	var status string
	var ver int64
	err = tx.QueryRow(ctx, `
		SELECT id, status, version FROM community.community_memberships
		WHERE community_id = $1 AND user_id = $2
		FOR UPDATE`, in.CommunityID, in.UserID,
	).Scan(&mid, &status, &ver)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return ports.MemberCard{}, ErrNotFound
		}
		return ports.MemberCard{}, err
	}
	if status != "ACTIVE" {
		return ports.MemberCard{}, ErrNotFound
	}
	if ver != in.ExpectedVersion {
		return ports.MemberCard{}, ErrVersionConflict
	}

	sets := []string{"version = version + 1", "updated_at = $3"}
	args := []any{in.CommunityID, in.UserID, now}
	argN := 4
	if in.SetNickname {
		sets = append(sets, fmt.Sprintf("nickname = $%d", argN))
		args = append(args, in.Nickname)
		argN++
	}
	if in.SetMute {
		sets = append(sets, fmt.Sprintf("muted_until = $%d", argN))
		args = append(args, in.MutedUntil)
		argN++
	}
	if !in.SetNickname && !in.SetMute {
		return ports.MemberCard{}, ErrInvalidState
	}

	q := fmt.Sprintf(`
		UPDATE community.community_memberships
		   SET %s
		 WHERE community_id = $1 AND user_id = $2 AND version = $%d AND status = 'ACTIVE'
		 RETURNING id, user_id, nickname, joined_at, muted_until, status, version`,
		joinComma(sets), argN)
	args = append(args, in.ExpectedVersion)

	var card ports.MemberCard
	err = tx.QueryRow(ctx, q, args...).Scan(
		&card.MembershipID, &card.UserID, &card.Nickname, &card.JoinedAt, &card.MutedUntil, &card.Status, &card.Version,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return ports.MemberCard{}, ErrVersionConflict
		}
		return ports.MemberCard{}, fmt.Errorf("postgres: patch membership: %w", err)
	}

	if in.EmitTimedOut {
		_, err = tx.Exec(ctx, `
			INSERT INTO community.access_policy_audit (
				id, community_id, resource_type, resource_id, actor_user_id, action, policy_version, created_at
			) VALUES ($1, $2, 'MEMBERSHIP', $3, $4, 'member.timed_out', 0, $5)`,
			in.AuditID, in.CommunityID, mid, in.ActorUserID, now,
		)
		if err != nil {
			return ports.MemberCard{}, fmt.Errorf("postgres: mute audit: %w", err)
		}
		payload := map[string]any{
			"community_id":  in.CommunityID.String(),
			"user_id":       in.UserID.String(),
			"membership_id": mid.String(),
		}
		if in.MutedUntil != nil {
			payload["muted_until"] = in.MutedUntil.UTC().Format(time.RFC3339)
		} else {
			payload["muted_until"] = nil
		}
		raw, _ := json.Marshal(payload)
		_, err = tx.Exec(ctx, `
			INSERT INTO community.outbox_events (
				event_id, aggregate_type, aggregate_id, aggregate_version, event_type,
				schema_version, occurred_at, created_at, payload, next_attempt_at, traceparent
			) VALUES ($1, 'membership', $2, 1, 'member.timed_out', 1, $3, $3, $4::jsonb, $3, $5)`,
			in.OutboxID, mid, now, string(raw), traceOf(ctx),
		)
		if err != nil {
			return ports.MemberCard{}, fmt.Errorf("postgres: mute outbox: %w", err)
		}
	}

	if err := tx.Commit(ctx); err != nil {
		return ports.MemberCard{}, err
	}
	card.RoleIDs = []uuid.UUID{}
	return card, nil
}

func joinComma(parts []string) string {
	out := parts[0]
	for i := 1; i < len(parts); i++ {
		out += ", " + parts[i]
	}
	return out
}

// ListJoinRequests lists PENDING memberships ordered by created_at, id.
func (r *CommunityRepo) ListJoinRequests(ctx context.Context, communityID uuid.UUID, cursor *ports.JoinRequestCursor, limit int) ([]ports.JoinRequestRow, error) {
	if limit <= 0 {
		limit = 50
	}
	if limit > 100 {
		limit = 100
	}
	var rows pgx.Rows
	var err error
	if cursor == nil {
		rows, err = r.pool.Query(ctx, `
			SELECT id, user_id, created_at
			FROM community.community_memberships
			WHERE community_id = $1 AND status = 'PENDING'
			ORDER BY created_at, id
			LIMIT $2`, communityID, limit)
	} else {
		rows, err = r.pool.Query(ctx, `
			SELECT id, user_id, created_at
			FROM community.community_memberships
			WHERE community_id = $1 AND status = 'PENDING'
			  AND (created_at, id) > ($2, $3)
			ORDER BY created_at, id
			LIMIT $4`, communityID, cursor.CreatedAt, cursor.ID, limit)
	}
	if err != nil {
		return nil, fmt.Errorf("postgres: list join requests: %w", err)
	}
	defer rows.Close()
	out := make([]ports.JoinRequestRow, 0, limit)
	for rows.Next() {
		var row ports.JoinRequestRow
		if err := rows.Scan(&row.ID, &row.UserID, &row.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, row)
	}
	return out, rows.Err()
}

// ResolveJoinRequest approves or rejects a PENDING membership.
func (r *CommunityRepo) ResolveJoinRequest(ctx context.Context, in ports.ResolveJoinInput) (ports.ResolveJoinResult, error) {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return ports.ResolveJoinResult{}, err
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
			return ports.ResolveJoinResult{}, ErrNotFound
		}
		return ports.ResolveJoinResult{}, err
	}

	memberCount := 0
	_ = tx.QueryRow(ctx, `SELECT member_count FROM community.communities WHERE id = $1`, in.CommunityID).Scan(&memberCount)

	if status == "ACTIVE" && in.Action == ports.ResolveJoinApprove {
		return ports.ResolveJoinResult{MembershipID: mid, Status: "ACTIVE", MemberCount: memberCount, Idempotent: true}, tx.Commit(ctx)
	}
	if status != "PENDING" {
		return ports.ResolveJoinResult{}, ErrNotFound
	}

	switch in.Action {
	case ports.ResolveJoinApprove:
		_, err = tx.Exec(ctx, `
			UPDATE community.community_memberships
			   SET status = 'ACTIVE', joined_at = $3, left_at = NULL,
			       version = version + 1, updated_at = $3
			 WHERE id = $1 AND community_id = $2`,
			mid, in.CommunityID, now,
		)
		if err != nil {
			return ports.ResolveJoinResult{}, err
		}
		err = tx.QueryRow(ctx, `
			UPDATE community.communities
			   SET member_count = member_count + 1, updated_at = $2
			 WHERE id = $1 AND state = 'ACTIVE'
			   AND (member_limit IS NULL OR member_count < member_limit)
			RETURNING member_count`,
			in.CommunityID, now,
		).Scan(&memberCount)
		if err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return ports.ResolveJoinResult{}, ErrCommunityFull
			}
			return ports.ResolveJoinResult{}, err
		}
		_, err = tx.Exec(ctx, `
			INSERT INTO community.access_policy_audit (
				id, community_id, resource_type, resource_id, actor_user_id, action, policy_version, created_at
			) VALUES ($1, $2, 'MEMBERSHIP', $3, $4, 'member.joined', 0, $5)`,
			in.AuditID, in.CommunityID, mid, in.ActorUserID, now,
		)
		if err != nil {
			return ports.ResolveJoinResult{}, err
		}
		payload, _ := json.Marshal(map[string]any{
			"community_id": in.CommunityID.String(), "user_id": in.UserID.String(),
			"membership_id": mid.String(), "status": "ACTIVE", "via": "approve",
			"actor_user_id": in.ActorUserID.String(),
		})
		_, err = tx.Exec(ctx, `
			INSERT INTO community.outbox_events (
				event_id, aggregate_type, aggregate_id, aggregate_version, event_type,
				schema_version, occurred_at, created_at, payload, next_attempt_at, traceparent
			) VALUES ($1, 'membership', $2, 1, 'member.joined', 1, $3, $3, $4::jsonb, $3, $5)`,
			in.OutboxID, mid, now, string(payload), traceOf(ctx),
		)
		if err != nil {
			return ports.ResolveJoinResult{}, err
		}
		if err := tx.Commit(ctx); err != nil {
			return ports.ResolveJoinResult{}, err
		}
		return ports.ResolveJoinResult{MembershipID: mid, Status: "ACTIVE", MemberCount: memberCount}, nil

	case ports.ResolveJoinReject:
		_, err = tx.Exec(ctx, `
			UPDATE community.community_memberships
			   SET status = 'LEFT', left_at = $3, version = version + 1, updated_at = $3
			 WHERE id = $1 AND community_id = $2`,
			mid, in.CommunityID, now,
		)
		if err != nil {
			return ports.ResolveJoinResult{}, err
		}
		_, err = tx.Exec(ctx, `
			INSERT INTO community.access_policy_audit (
				id, community_id, resource_type, resource_id, actor_user_id, action, policy_version, created_at
			) VALUES ($1, $2, 'MEMBERSHIP', $3, $4, 'member.left', 0, $5)`,
			in.AuditID, in.CommunityID, mid, in.ActorUserID, now,
		)
		if err != nil {
			return ports.ResolveJoinResult{}, err
		}
		payload, _ := json.Marshal(map[string]any{
			"community_id": in.CommunityID.String(), "user_id": in.UserID.String(),
			"membership_id": mid.String(), "reason": "rejected",
			"actor_user_id": in.ActorUserID.String(),
		})
		_, err = tx.Exec(ctx, `
			INSERT INTO community.outbox_events (
				event_id, aggregate_type, aggregate_id, aggregate_version, event_type,
				schema_version, occurred_at, created_at, payload, next_attempt_at, traceparent
			) VALUES ($1, 'membership', $2, 1, 'member.left', 1, $3, $3, $4::jsonb, $3, $5)`,
			in.OutboxID, mid, now, string(payload), traceOf(ctx),
		)
		if err != nil {
			return ports.ResolveJoinResult{}, err
		}
		if err := tx.Commit(ctx); err != nil {
			return ports.ResolveJoinResult{}, err
		}
		return ports.ResolveJoinResult{MembershipID: mid, Status: "LEFT", MemberCount: memberCount}, nil
	default:
		return ports.ResolveJoinResult{}, ErrInvalidState
	}
}

// KickMember implements §5.6 kick path (caller enforces hierarchy + owner block).
func (r *CommunityRepo) KickMember(ctx context.Context, in ports.KickMemberInput) error {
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

	_, err = tx.Exec(ctx, `
		UPDATE community.community_memberships
		   SET status = 'KICKED', left_at = $3, roles_version = roles_version + 1,
		       version = version + 1, updated_at = $3
		 WHERE id = $1 AND community_id = $2`,
		mid, in.CommunityID, now,
	)
	if err != nil {
		return fmt.Errorf("postgres: kick update: %w", err)
	}
	_, err = tx.Exec(ctx, `DELETE FROM community.membership_role_grants WHERE membership_id = $1`, mid)
	if err != nil {
		return fmt.Errorf("postgres: kick grants: %w", err)
	}
	tag, err := tx.Exec(ctx, `
		UPDATE community.communities
		   SET member_count = member_count - 1, updated_at = $2
		 WHERE id = $1 AND member_count > 0`,
		in.CommunityID, now,
	)
	if err != nil {
		return fmt.Errorf("postgres: kick count: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return ErrInvalidState
	}
	_, err = tx.Exec(ctx, `
		INSERT INTO community.access_policy_audit (
			id, community_id, resource_type, resource_id, actor_user_id, action, policy_version, created_at
		) VALUES ($1, $2, 'MEMBERSHIP', $3, $4, 'member.kicked', 0, $5)`,
		in.AuditID, in.CommunityID, mid, in.ActorUserID, now,
	)
	if err != nil {
		return fmt.Errorf("postgres: kick audit: %w", err)
	}
	payload, _ := json.Marshal(map[string]any{
		"community_id": in.CommunityID.String(), "user_id": in.UserID.String(),
		"membership_id": mid.String(), "actor_user_id": in.ActorUserID.String(),
	})
	_, err = tx.Exec(ctx, `
		INSERT INTO community.outbox_events (
			event_id, aggregate_type, aggregate_id, aggregate_version, event_type,
			schema_version, occurred_at, created_at, payload, next_attempt_at, traceparent
		) VALUES ($1, 'membership', $2, 1, 'member.kicked', 1, $3, $3, $4::jsonb, $3, $5)`,
		in.OutboxID, mid, now, string(payload), traceOf(ctx),
	)
	if err != nil {
		return fmt.Errorf("postgres: kick outbox: %w", err)
	}
	return tx.Commit(ctx)
}

// MembershipUser maps an ACTIVE membership of the community to its user
// (primary key lookup, scoped to the community).
func (r *CommunityRepo) MembershipUser(ctx context.Context, communityID, membershipID uuid.UUID) (uuid.UUID, error) {
	var userID uuid.UUID
	err := r.pool.QueryRow(ctx, `
		SELECT user_id FROM community.community_memberships
		WHERE id = $2 AND community_id = $1 AND status = 'ACTIVE'`, communityID, membershipID,
	).Scan(&userID)
	if errors.Is(err, pgx.ErrNoRows) {
		return uuid.Nil, ErrNotFound
	}
	if err != nil {
		return uuid.Nil, fmt.Errorf("postgres: membership user: %w", err)
	}
	return userID, nil
}

// LoadMemberPriorities returns max role priority for an ACTIVE member.
func (r *CommunityRepo) LoadMemberPriorities(ctx context.Context, communityID, userID uuid.UUID) (int, bool, error) {
	var status string
	err := r.pool.QueryRow(ctx, `
		SELECT status FROM community.community_memberships
		WHERE community_id = $1 AND user_id = $2`, communityID, userID,
	).Scan(&status)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return 0, false, nil
		}
		return 0, false, err
	}
	if status != "ACTIVE" {
		return 0, false, nil
	}
	var top int
	err = r.pool.QueryRow(ctx, `
		SELECT COALESCE(MAX(priority), 0) FROM (
			SELECT r.priority
			FROM community.community_roles r
			WHERE r.community_id = $1 AND r.is_default
			UNION ALL
			SELECT r.priority
			FROM community.community_memberships m
			JOIN community.membership_role_grants g ON g.membership_id = m.id
			JOIN community.community_roles r ON r.id = g.role_id
			WHERE m.community_id = $1 AND m.user_id = $2
			  AND (g.expires_at IS NULL OR g.expires_at > now())
		) t`, communityID, userID,
	).Scan(&top)
	if err != nil {
		return 0, false, err
	}
	return top, true, nil
}

// BanMember implements §5.7 (upsert BANNED + ACTIVE ban record).
func (r *CommunityRepo) BanMember(ctx context.Context, in ports.BanMemberInput) (ports.BanRecordRow, error) {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return ports.BanRecordRow{}, err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	now := in.Now
	if now.IsZero() {
		now = time.Now().UTC()
	}

	var mid uuid.UUID
	var prevStatus string
	err = tx.QueryRow(ctx, `
		SELECT id, status FROM community.community_memberships
		WHERE community_id = $1 AND user_id = $2
		FOR UPDATE`, in.CommunityID, in.UserID,
	).Scan(&mid, &prevStatus)
	wasActive := false
	if err != nil {
		if !errors.Is(err, pgx.ErrNoRows) {
			return ports.BanRecordRow{}, err
		}
		mid = in.MembershipID
		if mid == uuid.Nil {
			mid = uuid.Must(uuid.NewV7())
		}
		_, err = tx.Exec(ctx, `
			INSERT INTO community.community_memberships (
				id, community_id, user_id, status, banned_until, ban_reason,
				left_at, created_at, updated_at, version
			) VALUES ($1, $2, $3, 'BANNED', $4, $5, $6, $6, $6, 1)`,
			mid, in.CommunityID, in.UserID, in.EndsAt, in.Reason, now,
		)
		if err != nil {
			return ports.BanRecordRow{}, fmt.Errorf("postgres: ban insert membership: %w", err)
		}
		prevStatus = "BANNED"
	} else {
		wasActive = prevStatus == "ACTIVE"
		_, err = tx.Exec(ctx, `
			UPDATE community.community_memberships
			   SET status = 'BANNED', banned_until = $3, ban_reason = $4,
			       left_at = CASE WHEN status = 'ACTIVE' THEN $5 ELSE left_at END,
			       roles_version = roles_version + 1, version = version + 1, updated_at = $5
			 WHERE id = $1 AND community_id = $2`,
			mid, in.CommunityID, in.EndsAt, in.Reason, now,
		)
		if err != nil {
			return ports.BanRecordRow{}, fmt.Errorf("postgres: ban update membership: %w", err)
		}
		if wasActive {
			_, err = tx.Exec(ctx, `DELETE FROM community.membership_role_grants WHERE membership_id = $1`, mid)
			if err != nil {
				return ports.BanRecordRow{}, fmt.Errorf("postgres: ban grants: %w", err)
			}
			tag, err := tx.Exec(ctx, `
				UPDATE community.communities
				   SET member_count = member_count - 1, updated_at = $2
				 WHERE id = $1 AND member_count > 0`,
				in.CommunityID, now,
			)
			if err != nil {
				return ports.BanRecordRow{}, fmt.Errorf("postgres: ban count: %w", err)
			}
			if tag.RowsAffected() == 0 {
				return ports.BanRecordRow{}, ErrInvalidState
			}
		}
	}

	banID := in.BanRecordID
	if banID == uuid.Nil {
		banID = uuid.Must(uuid.NewV7())
	}
	_, err = tx.Exec(ctx, `
		INSERT INTO community.member_ban_records (
			id, community_id, user_id, actor_user_id, reason, starts_at, ends_at,
			status, created_at, updated_at, version
		) VALUES ($1, $2, $3, $4, $5, $6, $7, 'ACTIVE', $6, $6, 1)`,
		banID, in.CommunityID, in.UserID, in.ActorUserID, in.Reason, now, in.EndsAt,
	)
	if err != nil {
		if isUniqueViolation(err) {
			return ports.BanRecordRow{}, ErrAlreadyBanned
		}
		return ports.BanRecordRow{}, fmt.Errorf("postgres: ban insert record: %w", err)
	}

	_, err = tx.Exec(ctx, `
		INSERT INTO community.access_policy_audit (
			id, community_id, resource_type, resource_id, actor_user_id, action, policy_version, created_at
		) VALUES ($1, $2, 'MEMBERSHIP', $3, $4, 'member.banned', 0, $5)`,
		in.AuditID, in.CommunityID, mid, in.ActorUserID, now,
	)
	if err != nil {
		return ports.BanRecordRow{}, fmt.Errorf("postgres: ban audit: %w", err)
	}
	payload := map[string]any{
		"community_id": in.CommunityID.String(), "user_id": in.UserID.String(),
		"membership_id": mid.String(), "actor_user_id": in.ActorUserID.String(),
		"ban_record_id": banID.String(),
	}
	if in.EndsAt != nil {
		payload["ends_at"] = in.EndsAt.UTC().Format(time.RFC3339)
	}
	raw, _ := json.Marshal(payload)
	_, err = tx.Exec(ctx, `
		INSERT INTO community.outbox_events (
			event_id, aggregate_type, aggregate_id, aggregate_version, event_type,
			schema_version, occurred_at, created_at, payload, next_attempt_at, traceparent
		) VALUES ($1, 'membership', $2, 1, 'member.banned', 1, $3, $3, $4::jsonb, $3, $5)`,
		in.OutboxID, mid, now, string(raw), traceOf(ctx),
	)
	if err != nil {
		return ports.BanRecordRow{}, fmt.Errorf("postgres: ban outbox: %w", err)
	}

	if err := tx.Commit(ctx); err != nil {
		return ports.BanRecordRow{}, err
	}
	return ports.BanRecordRow{
		ID: banID, UserID: in.UserID, ActorUserID: in.ActorUserID, Reason: in.Reason,
		StartsAt: now, EndsAt: in.EndsAt, Status: "ACTIVE", Version: 1,
	}, nil
}

// UnbanMember revokes ACTIVE ban and sets membership LEFT.
func (r *CommunityRepo) UnbanMember(ctx context.Context, in ports.UnbanMemberInput) error {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	now := in.Now
	if now.IsZero() {
		now = time.Now().UTC()
	}

	var banID uuid.UUID
	err = tx.QueryRow(ctx, `
		SELECT id FROM community.member_ban_records
		WHERE community_id = $1 AND user_id = $2 AND status = 'ACTIVE'
		FOR UPDATE`, in.CommunityID, in.UserID,
	).Scan(&banID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		}
		return err
	}
	_, err = tx.Exec(ctx, `
		UPDATE community.member_ban_records
		   SET status = 'REVOKED', revoked_at = $3, version = version + 1, updated_at = $3
		 WHERE id = $1 AND community_id = $2`,
		banID, in.CommunityID, now,
	)
	if err != nil {
		return fmt.Errorf("postgres: unban revoke: %w", err)
	}

	var mid uuid.UUID
	err = tx.QueryRow(ctx, `
		SELECT id FROM community.community_memberships
		WHERE community_id = $1 AND user_id = $2
		FOR UPDATE`, in.CommunityID, in.UserID,
	).Scan(&mid)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			mid = uuid.Must(uuid.NewV7())
			_, err = tx.Exec(ctx, `
				INSERT INTO community.community_memberships (
					id, community_id, user_id, status, left_at, created_at, updated_at, version
				) VALUES ($1, $2, $3, 'LEFT', $4, $4, $4, 1)`,
				mid, in.CommunityID, in.UserID, now,
			)
			if err != nil {
				return fmt.Errorf("postgres: unban insert left: %w", err)
			}
		} else {
			return err
		}
	} else {
		_, err = tx.Exec(ctx, `
			UPDATE community.community_memberships
			   SET status = 'LEFT', left_at = $3, banned_until = NULL, ban_reason = NULL,
			       version = version + 1, updated_at = $3
			 WHERE id = $1 AND community_id = $2`,
			mid, in.CommunityID, now,
		)
		if err != nil {
			return fmt.Errorf("postgres: unban membership: %w", err)
		}
	}

	_, err = tx.Exec(ctx, `
		INSERT INTO community.access_policy_audit (
			id, community_id, resource_type, resource_id, actor_user_id, action, policy_version, created_at
		) VALUES ($1, $2, 'MEMBERSHIP', $3, $4, 'member.unbanned', 0, $5)`,
		in.AuditID, in.CommunityID, mid, in.ActorUserID, now,
	)
	if err != nil {
		return fmt.Errorf("postgres: unban audit: %w", err)
	}
	payload, _ := json.Marshal(map[string]any{
		"community_id": in.CommunityID.String(), "user_id": in.UserID.String(),
		"membership_id": mid.String(), "ban_record_id": banID.String(),
	})
	_, err = tx.Exec(ctx, `
		INSERT INTO community.outbox_events (
			event_id, aggregate_type, aggregate_id, aggregate_version, event_type,
			schema_version, occurred_at, created_at, payload, next_attempt_at, traceparent
		) VALUES ($1, 'membership', $2, 1, 'member.unbanned', 1, $3, $3, $4::jsonb, $3, $5)`,
		in.OutboxID, mid, now, string(payload), traceOf(ctx),
	)
	if err != nil {
		return fmt.Errorf("postgres: unban outbox: %w", err)
	}
	return tx.Commit(ctx)
}

// ListActiveBans keysets by user_id on ACTIVE bans.
func (r *CommunityRepo) ListActiveBans(ctx context.Context, communityID uuid.UUID, cursorUserID *uuid.UUID, limit int) ([]ports.BanRecordRow, error) {
	if limit <= 0 {
		limit = 50
	}
	if limit > 100 {
		limit = 100
	}
	var rows pgx.Rows
	var err error
	if cursorUserID == nil {
		rows, err = r.pool.Query(ctx, `
			SELECT id, user_id, actor_user_id, reason, starts_at, ends_at, revoked_at, status, version
			FROM community.member_ban_records
			WHERE community_id = $1 AND status = 'ACTIVE'
			ORDER BY user_id
			LIMIT $2`, communityID, limit)
	} else {
		rows, err = r.pool.Query(ctx, `
			SELECT id, user_id, actor_user_id, reason, starts_at, ends_at, revoked_at, status, version
			FROM community.member_ban_records
			WHERE community_id = $1 AND status = 'ACTIVE' AND user_id > $2
			ORDER BY user_id
			LIMIT $3`, communityID, *cursorUserID, limit)
	}
	if err != nil {
		return nil, fmt.Errorf("postgres: list active bans: %w", err)
	}
	defer rows.Close()
	return scanBanRows(rows)
}

// ListBanHistory returns ban history with lazy EXPIRE of overdue ACTIVE rows.
func (r *CommunityRepo) ListBanHistory(ctx context.Context, communityID, userID uuid.UUID, cursor *ports.BanHistoryCursor, limit int) ([]ports.BanRecordRow, error) {
	if limit <= 0 {
		limit = 50
	}
	if limit > 100 {
		limit = 100
	}
	now := time.Now().UTC()
	_, _ = r.pool.Exec(ctx, `
		UPDATE community.member_ban_records
		   SET status = 'EXPIRED', updated_at = $3, version = version + 1
		 WHERE community_id = $1 AND user_id = $2 AND status = 'ACTIVE'
		   AND ends_at IS NOT NULL AND ends_at <= $3`,
		communityID, userID, now,
	)
	_, _ = r.pool.Exec(ctx, `
		UPDATE community.community_memberships
		   SET banned_until = NULL
		 WHERE community_id = $1 AND user_id = $2 AND status = 'BANNED'
		   AND banned_until IS NOT NULL AND banned_until <= $3`,
		communityID, userID, now,
	)

	var rows pgx.Rows
	var err error
	if cursor == nil {
		rows, err = r.pool.Query(ctx, `
			SELECT id, user_id, actor_user_id, reason, starts_at, ends_at, revoked_at, status, version
			FROM community.member_ban_records
			WHERE community_id = $1 AND user_id = $2
			ORDER BY starts_at DESC, id DESC
			LIMIT $3`, communityID, userID, limit)
	} else {
		rows, err = r.pool.Query(ctx, `
			SELECT id, user_id, actor_user_id, reason, starts_at, ends_at, revoked_at, status, version
			FROM community.member_ban_records
			WHERE community_id = $1 AND user_id = $2
			  AND (starts_at, id) < ($3, $4)
			ORDER BY starts_at DESC, id DESC
			LIMIT $5`, communityID, userID, cursor.StartsAt, cursor.ID, limit)
	}
	if err != nil {
		return nil, fmt.Errorf("postgres: list ban history: %w", err)
	}
	defer rows.Close()
	return scanBanRows(rows)
}

func scanBanRows(rows pgx.Rows) ([]ports.BanRecordRow, error) {
	out := make([]ports.BanRecordRow, 0, 16)
	for rows.Next() {
		var row ports.BanRecordRow
		if err := rows.Scan(
			&row.ID, &row.UserID, &row.ActorUserID, &row.Reason,
			&row.StartsAt, &row.EndsAt, &row.RevokedAt, &row.Status, &row.Version,
		); err != nil {
			return nil, err
		}
		out = append(out, row)
	}
	return out, rows.Err()
}

func isUniqueViolation(err error) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && pgErr.Code == "23505"
}
