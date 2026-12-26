package postgres

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/devcldkai229/glitch/services/identity/internal/adapters/outbound/postgres/models"
	"github.com/devcldkai229/glitch/services/identity/internal/domain/friendship"
	"github.com/devcldkai229/glitch/services/identity/internal/domain/userprofile"
	"github.com/devcldkai229/glitch/services/identity/internal/ports"
	"github.com/google/uuid"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// BlockRepo persists identity.user_blocks.
type BlockRepo struct {
	db *DB
}

// NewBlockRepo constructs a BlockRepo.
func NewBlockRepo(db *DB) *BlockRepo {
	return &BlockRepo{db: db}
}

const blockColumns = `
	id, blocker_user_id, blocked_user_id, reason_code, expires_at,
	created_at, updated_at, version
`

// Upsert inserts or reactivates a block pair. Outbox is written only on insert or
// expired reactivation — not on idempotent re-block of an already-active pair.
func (r *BlockRepo) Upsert(ctx context.Context, b userprofile.Block, event *ports.BlockEventPayload) (userprofile.Block, error) {
	var out userprofile.Block
	err := r.db.Gorm.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var existing models.UserBlock
		err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).
			Select(blockColumns).
			Where("blocker_user_id = ? AND blocked_user_id = ?", b.BlockerUserID, b.BlockedUserID).
			First(&existing).Error
		if err == nil {
			active := existing.ExpiresAt == nil || existing.ExpiresAt.After(time.Now().UTC())
			if active {
				out = BlockFromModel(existing)
				return nil // idempotent; no outbox
			}
			// Reactivate expired row.
			now := b.UpdatedAt
			if now.IsZero() {
				now = time.Now().UTC()
			}
			res := tx.Model(&models.UserBlock{}).
				Where("id = ?", existing.ID).
				Updates(map[string]any{
					"reason_code": b.ReasonCode,
					"expires_at":  nil,
					"updated_at":  now,
					"version":     gorm.Expr("version + 1"),
				})
			if res.Error != nil {
				return fmt.Errorf("postgres: reactivate block: %w", res.Error)
			}
			if err := tx.Select(blockColumns).Where("id = ?", existing.ID).First(&existing).Error; err != nil {
				return fmt.Errorf("postgres: reload reactivated block: %w", err)
			}
			out = BlockFromModel(existing)
			if err := dropFriendship(tx, b.BlockerUserID, b.BlockedUserID); err != nil {
				return err
			}
			if event == nil {
				return nil
			}
			return insertBlockOutbox(tx, "identity.user.blocked", event, out.Version)
		}
		if !errors.Is(err, gorm.ErrRecordNotFound) {
			return fmt.Errorf("postgres: lock block: %w", err)
		}

		m := BlockToModel(b)
		// A unique violation aborts the whole transaction; the savepoint keeps it
		// usable so the conflict branch can reload the winner's row.
		if err := tx.SavePoint("block_insert").Error; err != nil {
			return fmt.Errorf("postgres: savepoint: %w", err)
		}
		if err := tx.Create(&m).Error; err != nil {
			// Concurrent insert won; reload without emitting a second outbox.
			if isUniqueViolation(err) {
				if err2 := tx.RollbackTo("block_insert").Error; err2 != nil {
					return fmt.Errorf("postgres: rollback to savepoint: %w", err2)
				}
				var stored models.UserBlock
				if err2 := tx.Select(blockColumns).
					Where("blocker_user_id = ? AND blocked_user_id = ?", b.BlockerUserID, b.BlockedUserID).
					First(&stored).Error; err2 != nil {
					return fmt.Errorf("postgres: reload after conflict: %w", err2)
				}
				out = BlockFromModel(stored)
				return nil
			}
			return fmt.Errorf("postgres: insert block: %w", err)
		}
		out = BlockFromModel(m)
		if err := dropFriendship(tx, b.BlockerUserID, b.BlockedUserID); err != nil {
			return err
		}
		if event == nil {
			return nil
		}
		return insertBlockOutbox(tx, "identity.user.blocked", event, out.Version)
	})
	if err != nil {
		return userprofile.Block{}, err
	}
	return out, nil
}

// ListByBlocker returns active blocks for the blocker using keyset pagination.
func (r *BlockRepo) ListByBlocker(
	ctx context.Context,
	blockerID uuid.UUID,
	cursor *ports.BlockListCursor,
	limit int,
) ([]userprofile.Block, error) {
	if limit < 1 {
		limit = 20
	}
	q := r.db.Gorm.WithContext(ctx).
		Select(blockColumns).
		Where("blocker_user_id = ?", blockerID).
		Where("(expires_at IS NULL OR expires_at > now())")
	if cursor != nil {
		q = q.Where("(created_at, id) < (?, ?)", cursor.CreatedAt, cursor.ID)
	}
	var rows []models.UserBlock
	if err := q.Order("created_at DESC, id DESC").Limit(limit).Find(&rows).Error; err != nil {
		return nil, fmt.Errorf("postgres: list blocks: %w", err)
	}
	out := make([]userprofile.Block, 0, len(rows))
	for _, m := range rows {
		out = append(out, BlockFromModel(m))
	}
	return out, nil
}

// Delete hard-deletes a block pair; writes unblocked outbox when a row was removed.
func (r *BlockRepo) Delete(
	ctx context.Context,
	blockerID, blockedID uuid.UUID,
	event *ports.BlockEventPayload,
) (bool, error) {
	var deleted bool
	err := r.db.Gorm.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		res := tx.Where("blocker_user_id = ? AND blocked_user_id = ?", blockerID, blockedID).
			Delete(&models.UserBlock{})
		if res.Error != nil {
			return fmt.Errorf("postgres: delete block: %w", res.Error)
		}
		deleted = res.RowsAffected > 0
		if !deleted || event == nil {
			return nil
		}
		return insertBlockOutbox(tx, "identity.user.unblocked", event, 0)
	})
	if err != nil {
		return false, err
	}
	return deleted, nil
}

// Exists reports whether an active block exists for the pair.
func (r *BlockRepo) Exists(ctx context.Context, blockerID, blockedID uuid.UUID) (bool, error) {
	var one int
	err := r.db.Gorm.WithContext(ctx).Raw(
		`SELECT 1 FROM identity.user_blocks
		 WHERE blocker_user_id = ? AND blocked_user_id = ?
		   AND (expires_at IS NULL OR expires_at > now())
		 LIMIT 1`,
		blockerID, blockedID,
	).Scan(&one).Error
	if err != nil {
		return false, fmt.Errorf("postgres: exists block: %w", err)
	}
	return one == 1, nil
}

// dropFriendship ends any friendship, pending request or follow between the pair
// when one side blocks the other (GL-ADR-031), in the block's transaction.
func dropFriendship(tx *gorm.DB, a, b uuid.UUID) error {
	low, high := friendship.Pair(a, b)
	if err := tx.Exec(`DELETE FROM identity.friendships WHERE user_low_id = ? AND user_high_id = ?`, low, high).Error; err != nil {
		return fmt.Errorf("postgres: drop friendship on block: %w", err)
	}
	// Follows in both directions end too (GL-ADR-039); the counter trigger
	// moves the stats in this same transaction.
	if err := tx.Exec(`DELETE FROM identity.user_follows
		WHERE (follower_id = ? AND followee_id = ?) OR (follower_id = ? AND followee_id = ?)`, a, b, b, a).Error; err != nil {
		return fmt.Errorf("postgres: drop follows on block: %w", err)
	}
	return nil
}

func insertBlockOutbox(tx *gorm.DB, eventType string, event *ports.BlockEventPayload, version int64) error {
	payload, err := json.Marshal(event)
	if err != nil {
		return fmt.Errorf("postgres: marshal block outbox: %w", err)
	}
	eventID, err := uuid.NewV7()
	if err != nil {
		return err
	}
	now := event.OccurredAt
	if now.IsZero() {
		now = time.Now().UTC()
	}
	var ver *int64
	if version > 0 {
		v := version
		ver = &v
	}
	ev := models.OutboxEvent{
		EventID:          eventID,
		AggregateType:    "user_blocks",
		AggregateID:      event.BlockerUserID,
		AggregateVersion: ver,
		EventType:        eventType,
		SchemaVersion:    1,
		OccurredAt:       now,
		CreatedAt:        now,
		Payload:          payload,
		Traceparent:      traceOf(tx.Statement.Context),
		NextAttemptAt:    &now,
	}
	if err := tx.Create(&ev).Error; err != nil {
		return fmt.Errorf("postgres: insert block outbox: %w", err)
	}
	return nil
}

// BlockRelations returns, among others, who has an active block on actor
// (blockedBy: blocker ∈ others, blocked = actor) and whom actor has an active
// block on (blocking: blocker = actor, blocked ∈ others). Both probes use
// uq_user_blocks (blocker_user_id, blocked_user_id): N probes for blockedBy,
// one prefix range for blocking. No new index (notification plan §4.1).
func (r *BlockRepo) BlockRelations(ctx context.Context, actor uuid.UUID, others []uuid.UUID) (blockedBy, blocking []uuid.UUID, err error) {
	if len(others) == 0 {
		return nil, nil, nil
	}
	rows, err := r.db.Pool.Query(ctx, `
		SELECT blocker_user_id, false FROM identity.user_blocks
		 WHERE blocker_user_id = ANY($2) AND blocked_user_id = $1
		   AND (expires_at IS NULL OR expires_at > now())
		UNION ALL
		SELECT blocked_user_id, true FROM identity.user_blocks
		 WHERE blocker_user_id = $1 AND blocked_user_id = ANY($2)
		   AND (expires_at IS NULL OR expires_at > now())`, actor, others)
	if err != nil {
		return nil, nil, fmt.Errorf("postgres: block relations: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var id uuid.UUID
		var byActor bool
		if err := rows.Scan(&id, &byActor); err != nil {
			return nil, nil, fmt.Errorf("postgres: block relations scan: %w", err)
		}
		if byActor {
			blocking = append(blocking, id)
		} else {
			blockedBy = append(blockedBy, id)
		}
	}
	return blockedBy, blocking, rows.Err()
}
