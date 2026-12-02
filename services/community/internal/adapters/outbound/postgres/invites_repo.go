package postgres

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/devcldkai229/glitch/services/community/internal/ports"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

func scanInviteRow(row pgx.Row) (ports.InviteRow, error) {
	var r ports.InviteRow
	err := row.Scan(
		&r.ID, &r.CommunityID, &r.CodePrefix, &r.CreatedByUserID, &r.ChannelID,
		&r.ExpiresAt, &r.MaxUses, &r.UsedCount, &r.State, &r.RequireApproval,
		&r.CreatedAt, &r.UpdatedAt, &r.Version,
	)
	return r, err
}

const inviteSelectCols = `
	id, community_id, code_prefix, created_by_user_id, channel_id,
	expires_at, max_uses, used_count, state, require_approval,
	created_at, updated_at, version`

// CountActiveInvites counts non-expired ACTIVE invites (D9 cap).
func (r *CommunityRepo) CountActiveInvites(ctx context.Context, communityID uuid.UUID) (int, error) {
	var n int
	err := r.pool.QueryRow(ctx, `
		SELECT count(*)::int
		FROM community.community_invites
		WHERE community_id = $1 AND state = 'ACTIVE'
		  AND (expires_at IS NULL OR expires_at > now())`, communityID).Scan(&n)
	if err != nil {
		return 0, fmt.Errorf("postgres: count active invites: %w", err)
	}
	return n, nil
}

// CreateInvite inserts a hashed invite (#46).
func (r *CommunityRepo) CreateInvite(ctx context.Context, in ports.CreateInviteInput) (ports.InviteRow, error) {
	now := in.Now
	if now.IsZero() {
		now = time.Now().UTC()
	}
	row, err := scanInviteRow(r.pool.QueryRow(ctx, `
		INSERT INTO community.community_invites (
			id, community_id, code_hash, code_prefix, created_by_user_id, channel_id,
			expires_at, max_uses, used_count, state, require_approval,
			created_at, updated_at, version
		) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,0,'ACTIVE',$9,$10,$10,1)
		RETURNING `+inviteSelectCols,
		in.ID, in.CommunityID, in.CodeHash, in.CodePrefix, in.CreatedByUserID, in.ChannelID,
		in.ExpiresAt, in.MaxUses, in.RequireApproval, now,
	))
	if err != nil {
		return ports.InviteRow{}, fmt.Errorf("postgres: create invite: %w", err)
	}
	return row, nil
}

// ListActiveInvites lists non-expired ACTIVE invites; optional createdBy filter.
func (r *CommunityRepo) ListActiveInvites(ctx context.Context, communityID uuid.UUID, createdBy *uuid.UUID) ([]ports.InviteRow, error) {
	// Lazy expiry for display.
	_, _ = r.pool.Exec(ctx, `
		UPDATE community.community_invites
		   SET state = 'EXPIRED', updated_at = now(), version = version + 1
		 WHERE community_id = $1 AND state = 'ACTIVE'
		   AND expires_at IS NOT NULL AND expires_at <= now()`, communityID)

	q := `
		SELECT ` + inviteSelectCols + `
		FROM community.community_invites
		WHERE community_id = $1 AND state = 'ACTIVE'
		  AND (expires_at IS NULL OR expires_at > now())`
	args := []any{communityID}
	if createdBy != nil {
		q += ` AND created_by_user_id = $2`
		args = append(args, *createdBy)
	}
	q += ` ORDER BY created_at DESC, id DESC`

	rows, err := r.pool.Query(ctx, q, args...)
	if err != nil {
		return nil, fmt.Errorf("postgres: list invites: %w", err)
	}
	defer rows.Close()

	var out []ports.InviteRow
	for rows.Next() {
		item, err := scanInviteRow(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, item)
	}
	return out, rows.Err()
}

// GetInviteByID loads one invite in a community.
func (r *CommunityRepo) GetInviteByID(ctx context.Context, communityID, inviteID uuid.UUID) (ports.InviteRow, error) {
	row, err := scanInviteRow(r.pool.QueryRow(ctx, `
		SELECT `+inviteSelectCols+`
		FROM community.community_invites
		WHERE id = $1 AND community_id = $2`, inviteID, communityID))
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return ports.InviteRow{}, ErrNotFound
		}
		return ports.InviteRow{}, fmt.Errorf("postgres: get invite: %w", err)
	}
	return row, nil
}

// RevokeInvite sets state=REVOKED with OCC (#48).
func (r *CommunityRepo) RevokeInvite(ctx context.Context, in ports.RevokeInviteInput) (ports.InviteRow, error) {
	now := in.Now
	if now.IsZero() {
		now = time.Now().UTC()
	}
	row, err := scanInviteRow(r.pool.QueryRow(ctx, `
		UPDATE community.community_invites
		   SET state = 'REVOKED', revoked_at = $4, updated_at = $4, version = version + 1
		 WHERE id = $1 AND community_id = $2 AND version = $3 AND state = 'ACTIVE'
		RETURNING `+inviteSelectCols,
		in.InviteID, in.CommunityID, in.ExpectedVersion, now,
	))
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			// Distinguish missing vs version conflict.
			var exists bool
			_ = r.pool.QueryRow(ctx, `
				SELECT EXISTS (
					SELECT 1 FROM community.community_invites
					WHERE id = $1 AND community_id = $2
				)`, in.InviteID, in.CommunityID).Scan(&exists)
			if !exists {
				return ports.InviteRow{}, ErrNotFound
			}
			return ports.InviteRow{}, ErrVersionConflict
		}
		return ports.InviteRow{}, fmt.Errorf("postgres: revoke invite: %w", err)
	}
	return row, nil
}

// GetInviteByCodeHash looks up invite by UNIQUE(code_hash).
func (r *CommunityRepo) GetInviteByCodeHash(ctx context.Context, codeHash []byte) (ports.InviteRow, error) {
	row, err := scanInviteRow(r.pool.QueryRow(ctx, `
		SELECT `+inviteSelectCols+`
		FROM community.community_invites
		WHERE code_hash = $1`, codeHash))
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return ports.InviteRow{}, ErrInviteInvalid
		}
		return ports.InviteRow{}, fmt.Errorf("postgres: invite by hash: %w", err)
	}
	return row, nil
}

// GetInvitePreview joins invite + community for public preview (#49).
func (r *CommunityRepo) GetInvitePreview(ctx context.Context, codeHash []byte) (ports.InvitePreview, error) {
	var p ports.InvitePreview
	err := r.pool.QueryRow(ctx, `
		SELECT i.id, i.community_id, c.name, c.slug, c.icon_object_key, c.member_count,
		       c.visibility, c.join_policy, i.require_approval, i.channel_id,
		       i.expires_at, i.max_uses, i.used_count
		FROM community.community_invites i
		JOIN community.communities c ON c.id = i.community_id
		WHERE i.code_hash = $1
		  AND i.state = 'ACTIVE'
		  AND (i.expires_at IS NULL OR i.expires_at > now())
		  AND (i.max_uses IS NULL OR i.used_count < i.max_uses)
		  AND c.state = 'ACTIVE' AND c.deleted_at IS NULL`, codeHash,
	).Scan(
		&p.InviteID, &p.CommunityID, &p.Name, &p.Slug, &p.IconObjectKey, &p.MemberCount,
		&p.Visibility, &p.JoinPolicy, &p.RequireApproval, &p.ChannelID,
		&p.ExpiresAt, &p.MaxUses, &p.UsedCount,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return ports.InvitePreview{}, ErrInviteInvalid
		}
		return ports.InvitePreview{}, fmt.Errorf("postgres: invite preview: %w", err)
	}
	return p, nil
}

// RedeemInvite runs §5.5 TX: lock invite → redemption → membership → member_count (P9).
func (r *CommunityRepo) RedeemInvite(ctx context.Context, in ports.RedeemInviteInput) (ports.RedeemInviteResult, error) {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return ports.RedeemInviteResult{}, err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	now := in.Now
	if now.IsZero() {
		now = time.Now().UTC()
	}

	// 1. Lock invite row first (P9).
	var (
		state           string
		requireApproval bool
		expiresAt       *time.Time
		maxUses         *int
		usedCount       int
		communityID     uuid.UUID
	)
	err = tx.QueryRow(ctx, `
		SELECT community_id, state, require_approval, expires_at, max_uses, used_count
		FROM community.community_invites
		WHERE id = $1
		FOR UPDATE`, in.InviteID,
	).Scan(&communityID, &state, &requireApproval, &expiresAt, &maxUses, &usedCount)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return ports.RedeemInviteResult{}, ErrInviteInvalid
		}
		return ports.RedeemInviteResult{}, fmt.Errorf("postgres: redeem lock invite: %w", err)
	}
	if communityID != in.CommunityID {
		return ports.RedeemInviteResult{}, ErrInviteInvalid
	}
	if state != "ACTIVE" {
		return ports.RedeemInviteResult{}, ErrInviteInvalid
	}
	if expiresAt != nil && !expiresAt.After(now) {
		_, _ = tx.Exec(ctx, `
			UPDATE community.community_invites
			   SET state = 'EXPIRED', updated_at = $2, version = version + 1
			 WHERE id = $1`, in.InviteID, now)
		return ports.RedeemInviteResult{}, ErrInviteInvalid
	}
	if maxUses != nil && usedCount >= *maxUses {
		return ports.RedeemInviteResult{}, ErrInviteExhausted
	}

	// 2. Insert redemption (dedup same user / same idempotency key).
	var redID uuid.UUID
	err = tx.QueryRow(ctx, `
		INSERT INTO community.invite_redemptions (
			id, invite_id, redeemer_user_id, membership_id, redeemed_at, idempotency_key, result, created_at
		) VALUES ($1, $2, $3, NULL, $4, $5, 'ACCEPTED', $4)
		ON CONFLICT (invite_id, redeemer_user_id) DO NOTHING
		RETURNING id`,
		in.RedemptionID, in.InviteID, in.UserID, now, in.IdempotencyKey,
	).Scan(&redID)

	createdRedemption := true
	if err != nil {
		if !errors.Is(err, pgx.ErrNoRows) {
			return ports.RedeemInviteResult{}, fmt.Errorf("postgres: insert redemption: %w", err)
		}
		createdRedemption = false
		// Prior redemption by this user — return membership without consuming another use.
		var mid uuid.UUID
		var status string
		var memberCount int
		err = tx.QueryRow(ctx, `
			SELECT m.id, m.status, c.member_count
			FROM community.community_memberships m
			JOIN community.communities c ON c.id = m.community_id
			WHERE m.community_id = $1 AND m.user_id = $2`,
			in.CommunityID, in.UserID,
		).Scan(&mid, &status, &memberCount)
		if err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return ports.RedeemInviteResult{}, ErrInviteInvalid
			}
			return ports.RedeemInviteResult{}, err
		}
		if err := tx.Commit(ctx); err != nil {
			return ports.RedeemInviteResult{}, err
		}
		return ports.RedeemInviteResult{
			MembershipID: mid, Status: status, MemberCount: memberCount, Created: false,
		}, nil
	}
	_ = redID
	_ = createdRedemption

	// 3. Bump used_count with guards.
	err = tx.QueryRow(ctx, `
		UPDATE community.community_invites
		   SET used_count = used_count + 1, updated_at = $2, version = version + 1
		 WHERE id = $1 AND state = 'ACTIVE'
		   AND (expires_at IS NULL OR expires_at > $2)
		   AND (max_uses IS NULL OR used_count < max_uses)
		RETURNING used_count`,
		in.InviteID, now,
	).Scan(&usedCount)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return ports.RedeemInviteResult{}, ErrInviteExhausted
		}
		return ports.RedeemInviteResult{}, fmt.Errorf("postgres: bump invite uses: %w", err)
	}

	// 4. Membership upsert (same guards as JoinCommunity).
	target := in.TargetStatus
	if target == "" {
		if requireApproval {
			target = "PENDING"
		} else {
			target = "ACTIVE"
		}
	}
	var joinedAt any
	if target == "ACTIVE" {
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
		in.MembershipID, in.CommunityID, in.UserID, target, joinedAt, now,
	).Scan(&mid)

	created := true
	status := target
	if err != nil {
		if !errors.Is(err, pgx.ErrNoRows) {
			return ports.RedeemInviteResult{}, fmt.Errorf("postgres: redeem membership: %w", err)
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
			return ports.RedeemInviteResult{}, err
		}
		mid = curID
		status = curStatus
		switch curStatus {
		case "ACTIVE", "PENDING":
			// idempotent — still linked redemption but no second use was the intent;
			// used_count already bumped above only for new redemption path with membership create.
		case "BANNED":
			return ports.RedeemInviteResult{}, ErrBanned
		default:
			return ports.RedeemInviteResult{}, ErrInvalidState
		}
	}

	// Attach membership_id on redemption.
	_, err = tx.Exec(ctx, `
		UPDATE community.invite_redemptions SET membership_id = $2 WHERE id = $1`,
		in.RedemptionID, mid)
	if err != nil {
		return ports.RedeemInviteResult{}, fmt.Errorf("postgres: redemption membership link: %w", err)
	}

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
				return ports.RedeemInviteResult{}, ErrCommunityFull
			}
			return ports.RedeemInviteResult{}, fmt.Errorf("postgres: redeem count: %w", err)
		}
	} else {
		_ = tx.QueryRow(ctx, `SELECT member_count FROM community.communities WHERE id = $1`, in.CommunityID).Scan(&memberCount)
	}

	if created {
		_, err = tx.Exec(ctx, `
			INSERT INTO community.access_policy_audit (
				id, community_id, resource_type, resource_id, actor_user_id, action, policy_version, created_at
			) VALUES ($1, $2, 'MEMBERSHIP', $3, $4, 'member.joined', 0, $5)`,
			in.AuditID, in.CommunityID, mid, in.UserID, now,
		)
		if err != nil {
			return ports.RedeemInviteResult{}, fmt.Errorf("postgres: redeem audit: %w", err)
		}
		payload := map[string]any{
			"community_id":  in.CommunityID.String(),
			"user_id":       in.UserID.String(),
			"membership_id": mid.String(),
			"status":        status,
			"via_invite_id": in.InviteID.String(),
		}
		payload["idempotency_key"] = in.IdempotencyKey.String()
		// A PENDING membership is a join request: name who can resolve it so
		// Notification can tell them without asking Community for permissions.
		if status == "PENDING" {
			approvers, err := joinApprovers(ctx, tx, in.CommunityID, now)
			if err != nil {
				return ports.RedeemInviteResult{}, err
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
			return ports.RedeemInviteResult{}, fmt.Errorf("postgres: redeem outbox: %w", err)
		}
	}

	if err := tx.Commit(ctx); err != nil {
		return ports.RedeemInviteResult{}, err
	}
	return ports.RedeemInviteResult{
		MembershipID: mid,
		Status:       status,
		MemberCount:  memberCount,
		Created:      created,
	}, nil
}

// ListInviteRedemptions keysets forensic redemptions (#51).
func (r *CommunityRepo) ListInviteRedemptions(
	ctx context.Context, communityID, inviteID uuid.UUID, cursor *ports.InviteRedemptionCursor, limit int,
) ([]ports.InviteRedemptionRow, error) {
	if limit <= 0 || limit > 100 {
		limit = 50
	}
	// Ensure invite belongs to community.
	var ok bool
	err := r.pool.QueryRow(ctx, `
		SELECT EXISTS (
			SELECT 1 FROM community.community_invites
			WHERE id = $1 AND community_id = $2
		)`, inviteID, communityID).Scan(&ok)
	if err != nil {
		return nil, err
	}
	if !ok {
		return nil, ErrNotFound
	}

	q := `
		SELECT id, invite_id, redeemer_user_id, membership_id, redeemed_at, result
		FROM community.invite_redemptions
		WHERE invite_id = $1`
	args := []any{inviteID}
	if cursor != nil {
		q += ` AND (redeemed_at, id) < ($2, $3)`
		args = append(args, cursor.RedeemedAt, cursor.ID)
	}
	q += ` ORDER BY redeemed_at DESC, id DESC LIMIT $` + fmt.Sprint(len(args)+1)
	args = append(args, limit)

	rows, err := r.pool.Query(ctx, q, args...)
	if err != nil {
		return nil, fmt.Errorf("postgres: list redemptions: %w", err)
	}
	defer rows.Close()

	var out []ports.InviteRedemptionRow
	for rows.Next() {
		var item ports.InviteRedemptionRow
		if err := rows.Scan(
			&item.ID, &item.InviteID, &item.RedeemerUserID, &item.MembershipID, &item.RedeemedAt, &item.Result,
		); err != nil {
			return nil, err
		}
		out = append(out, item)
	}
	return out, rows.Err()
}
