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

const transferSelectCols = `
	id, community_id, from_user_id, to_user_id, state, expires_at, accepted_at,
	request_id, created_at, updated_at, version`

func scanTransferRow(row pgx.Row) (ports.OwnershipTransferRow, error) {
	var r ports.OwnershipTransferRow
	err := row.Scan(
		&r.ID, &r.CommunityID, &r.FromUserID, &r.ToUserID, &r.State, &r.ExpiresAt, &r.AcceptedAt,
		&r.RequestID, &r.CreatedAt, &r.UpdatedAt, &r.Version,
	)
	return r, err
}

// CreateOwnershipTransfer inserts a PENDING transfer (#52).
func (r *CommunityRepo) CreateOwnershipTransfer(ctx context.Context, in ports.CreateOwnershipTransferInput) (ports.OwnershipTransferRow, error) {
	now := in.Now
	if now.IsZero() {
		now = time.Now().UTC()
	}
	_, _ = r.pool.Exec(ctx, `
		UPDATE community.ownership_transfers
		   SET state = 'EXPIRED', updated_at = $2, version = version + 1
		 WHERE community_id = $1 AND state = 'PENDING' AND expires_at <= $2`, in.CommunityID, now)

	row, err := scanTransferRow(r.pool.QueryRow(ctx, `
		INSERT INTO community.ownership_transfers (
			id, community_id, from_user_id, to_user_id, state, expires_at,
			reauth_proof_hash, request_id, created_at, updated_at, version
		) VALUES ($1,$2,$3,$4,'PENDING',$5,$6,$7,$8,$8,1)
		RETURNING `+transferSelectCols,
		in.ID, in.CommunityID, in.FromUserID, in.ToUserID, in.ExpiresAt,
		in.ReauthProofHash, in.RequestID, now,
	))
	if err != nil {
		if isUniqueViolation(err) {
			// Same request_id → return existing; pending unique → TRANSFER_PENDING.
			existing, getErr := r.getTransferByRequestID(ctx, in.RequestID)
			if getErr == nil {
				return existing, nil
			}
			return ports.OwnershipTransferRow{}, ErrTransferPending
		}
		return ports.OwnershipTransferRow{}, fmt.Errorf("postgres: create ownership transfer: %w", err)
	}
	return row, nil
}

func (r *CommunityRepo) getTransferByRequestID(ctx context.Context, requestID uuid.UUID) (ports.OwnershipTransferRow, error) {
	row, err := scanTransferRow(r.pool.QueryRow(ctx, `
		SELECT `+transferSelectCols+`
		FROM community.ownership_transfers WHERE request_id = $1`, requestID))
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return ports.OwnershipTransferRow{}, ErrNotFound
		}
		return ports.OwnershipTransferRow{}, err
	}
	return row, nil
}

// GetPendingOwnershipTransfer returns the single PENDING transfer if any (#55).
func (r *CommunityRepo) GetPendingOwnershipTransfer(ctx context.Context, communityID uuid.UUID) (ports.OwnershipTransferRow, error) {
	now := time.Now().UTC()
	_, _ = r.pool.Exec(ctx, `
		UPDATE community.ownership_transfers
		   SET state = 'EXPIRED', updated_at = $2, version = version + 1
		 WHERE community_id = $1 AND state = 'PENDING' AND expires_at <= $2`, communityID, now)

	row, err := scanTransferRow(r.pool.QueryRow(ctx, `
		SELECT `+transferSelectCols+`
		FROM community.ownership_transfers
		WHERE community_id = $1 AND state = 'PENDING'`, communityID))
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return ports.OwnershipTransferRow{}, ErrNotFound
		}
		return ports.OwnershipTransferRow{}, fmt.Errorf("postgres: pending transfer: %w", err)
	}
	return row, nil
}

// GetOwnershipTransferByID loads any transfer by PK.
func (r *CommunityRepo) GetOwnershipTransferByID(ctx context.Context, transferID uuid.UUID) (ports.OwnershipTransferRow, error) {
	row, err := scanTransferRow(r.pool.QueryRow(ctx, `
		SELECT `+transferSelectCols+`
		FROM community.ownership_transfers WHERE id = $1`, transferID))
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return ports.OwnershipTransferRow{}, ErrNotFound
		}
		return ports.OwnershipTransferRow{}, fmt.Errorf("postgres: get transfer: %w", err)
	}
	return row, nil
}

// AcceptOwnershipTransfer runs #53 TX: OCC transfer + owner swap + audit + outbox.
func (r *CommunityRepo) AcceptOwnershipTransfer(ctx context.Context, in ports.AcceptOwnershipTransferInput) (ports.AcceptOwnershipTransferResult, error) {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return ports.AcceptOwnershipTransferResult{}, err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	now := in.Now
	if now.IsZero() {
		now = time.Now().UTC()
	}

	var tr ports.OwnershipTransferRow
	err = tx.QueryRow(ctx, `
		SELECT `+transferSelectCols+`
		FROM community.ownership_transfers WHERE id = $1 FOR UPDATE`, in.TransferID,
	).Scan(
		&tr.ID, &tr.CommunityID, &tr.FromUserID, &tr.ToUserID, &tr.State, &tr.ExpiresAt, &tr.AcceptedAt,
		&tr.RequestID, &tr.CreatedAt, &tr.UpdatedAt, &tr.Version,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return ports.AcceptOwnershipTransferResult{}, ErrNotFound
		}
		return ports.AcceptOwnershipTransferResult{}, fmt.Errorf("postgres: lock transfer: %w", err)
	}
	if tr.ToUserID != in.ActorUserID {
		return ports.AcceptOwnershipTransferResult{}, ErrTransferInvalid
	}
	if tr.Version != in.ExpectedVersion {
		return ports.AcceptOwnershipTransferResult{}, ErrVersionConflict
	}
	if tr.State != "PENDING" {
		return ports.AcceptOwnershipTransferResult{}, ErrTransferInvalid
	}
	if !tr.ExpiresAt.After(now) {
		_, _ = tx.Exec(ctx, `
			UPDATE community.ownership_transfers
			   SET state = 'EXPIRED', updated_at = $2, version = version + 1
			 WHERE id = $1`, tr.ID, now)
		return ports.AcceptOwnershipTransferResult{}, ErrTransferInvalid
	}

	accepted := now
	err = tx.QueryRow(ctx, `
		UPDATE community.ownership_transfers
		   SET state = 'ACCEPTED', accepted_at = $3, updated_at = $3, version = version + 1
		 WHERE id = $1 AND state = 'PENDING' AND version = $2 AND expires_at > $3
		RETURNING `+transferSelectCols,
		tr.ID, in.ExpectedVersion, now,
	).Scan(
		&tr.ID, &tr.CommunityID, &tr.FromUserID, &tr.ToUserID, &tr.State, &tr.ExpiresAt, &tr.AcceptedAt,
		&tr.RequestID, &tr.CreatedAt, &tr.UpdatedAt, &tr.Version,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return ports.AcceptOwnershipTransferResult{}, ErrVersionConflict
		}
		return ports.AcceptOwnershipTransferResult{}, fmt.Errorf("postgres: accept transfer: %w", err)
	}
	_ = accepted

	var header ports.CommunityHeader
	err = tx.QueryRow(ctx, `
		UPDATE community.communities
		   SET owner_user_id = $2,
		       policy_version = policy_version + 1,
		       version = version + 1,
		       updated_at = $4
		 WHERE id = $1 AND owner_user_id = $3 AND deleted_at IS NULL AND state = 'ACTIVE'
		RETURNING id, owner_user_id, slug, name, description, icon_object_key, banner_object_key,
		          visibility, join_policy, member_count, member_limit, state,
		          policy_version, version, created_at, updated_at`,
		tr.CommunityID, tr.ToUserID, tr.FromUserID, now,
	).Scan(
		&header.ID, &header.OwnerUserID, &header.Slug, &header.Name, &header.Description,
		&header.IconObjectKey, &header.BannerObjectKey, &header.Visibility, &header.JoinPolicy,
		&header.MemberCount, &header.MemberLimit, &header.State, &header.PolicyVersion,
		&header.Version, &header.CreatedAt, &header.UpdatedAt,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return ports.AcceptOwnershipTransferResult{}, ErrInvalidState
		}
		return ports.AcceptOwnershipTransferResult{}, fmt.Errorf("postgres: swap owner: %w", err)
	}

	_, err = tx.Exec(ctx, `
		INSERT INTO community.access_policy_audit (
			id, community_id, resource_type, resource_id, actor_user_id, action, policy_version, created_at
		) VALUES ($1, $2, 'COMMUNITY', $2, $3, 'community.ownership_transferred', $4, $5)`,
		in.AuditID, tr.CommunityID, in.ActorUserID, header.PolicyVersion, now,
	)
	if err != nil {
		return ports.AcceptOwnershipTransferResult{}, fmt.Errorf("postgres: transfer audit: %w", err)
	}
	payload, _ := json.Marshal(map[string]any{
		"community_id":      tr.CommunityID.String(),
		"from_user_id":      tr.FromUserID.String(),
		"to_user_id":        tr.ToUserID.String(),
		"policy_version":    header.PolicyVersion,
		"aggregate_version": header.Version,
	})
	if err := insertOutbox(ctx, tx, in.OutboxID, "community", tr.CommunityID, header.Version, "community.ownership_transferred", now, payload); err != nil {
		return ports.AcceptOwnershipTransferResult{}, fmt.Errorf("postgres: transfer outbox: %w", err)
	}

	if err := tx.Commit(ctx); err != nil {
		return ports.AcceptOwnershipTransferResult{}, err
	}
	return ports.AcceptOwnershipTransferResult{Transfer: tr, Header: header}, nil
}

// CancelOwnershipTransfer sets PENDING → CANCELLED with OCC (#54).
func (r *CommunityRepo) CancelOwnershipTransfer(ctx context.Context, in ports.CancelOwnershipTransferInput) (ports.OwnershipTransferRow, error) {
	now := in.Now
	if now.IsZero() {
		now = time.Now().UTC()
	}
	row, err := scanTransferRow(r.pool.QueryRow(ctx, `
		UPDATE community.ownership_transfers
		   SET state = 'CANCELLED', updated_at = $4, version = version + 1
		 WHERE id = $1 AND community_id = $2 AND version = $3 AND state = 'PENDING'
		RETURNING `+transferSelectCols,
		in.TransferID, in.CommunityID, in.ExpectedVersion, now,
	))
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			existing, getErr := r.GetOwnershipTransferByID(ctx, in.TransferID)
			if getErr != nil {
				return ports.OwnershipTransferRow{}, ErrNotFound
			}
			if existing.CommunityID != in.CommunityID {
				return ports.OwnershipTransferRow{}, ErrNotFound
			}
			if existing.State != "PENDING" {
				return ports.OwnershipTransferRow{}, ErrTransferInvalid
			}
			return ports.OwnershipTransferRow{}, ErrVersionConflict
		}
		return ports.OwnershipTransferRow{}, fmt.Errorf("postgres: cancel transfer: %w", err)
	}
	return row, nil
}

// ListAuditLog keysets access_policy_audit (#56).
func (r *CommunityRepo) ListAuditLog(
	ctx context.Context, communityID uuid.UUID, resourceType *string, cursor *ports.AuditLogCursor, limit int,
) ([]ports.AuditLogRow, error) {
	if limit <= 0 || limit > 100 {
		limit = 50
	}
	q := `
		SELECT id, community_id, resource_type, resource_id, actor_user_id, action, policy_version, reason, created_at
		FROM community.access_policy_audit
		WHERE community_id = $1`
	args := []any{communityID}
	argN := 2
	if resourceType != nil && *resourceType != "" {
		q += fmt.Sprintf(` AND resource_type = $%d`, argN)
		args = append(args, *resourceType)
		argN++
	}
	if cursor != nil {
		q += fmt.Sprintf(` AND (created_at, id) < ($%d, $%d)`, argN, argN+1)
		args = append(args, cursor.CreatedAt, cursor.ID)
		argN += 2
	}
	q += fmt.Sprintf(` ORDER BY created_at DESC, id DESC LIMIT $%d`, argN)
	args = append(args, limit)

	rows, err := r.pool.Query(ctx, q, args...)
	if err != nil {
		return nil, fmt.Errorf("postgres: list audit: %w", err)
	}
	defer rows.Close()

	var out []ports.AuditLogRow
	for rows.Next() {
		var item ports.AuditLogRow
		if err := rows.Scan(
			&item.ID, &item.CommunityID, &item.ResourceType, &item.ResourceID,
			&item.ActorUserID, &item.Action, &item.PolicyVersion, &item.Reason, &item.CreatedAt,
		); err != nil {
			return nil, err
		}
		out = append(out, item)
	}
	return out, rows.Err()
}
