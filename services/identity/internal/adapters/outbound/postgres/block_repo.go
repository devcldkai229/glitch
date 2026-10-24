package postgres

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/devcldkai229/glitch/services/identity/internal/adapters/outbound/postgres/models"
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

// Upsert inserts or reactivates a block pair and writes the blocked outbox in the same TX.
func (r *BlockRepo) Upsert(ctx context.Context, b userprofile.Block, event *ports.BlockEventPayload) (userprofile.Block, error) {
	var out userprofile.Block
	err := r.db.Gorm.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		m := BlockToModel(b)
		if err := tx.Clauses(clause.OnConflict{
			Columns: []clause.Column{
				{Name: "blocker_user_id"},
				{Name: "blocked_user_id"},
			},
			DoUpdates: clause.Assignments(map[string]any{
				"reason_code": m.ReasonCode,
				"expires_at":  nil,
				"updated_at":  m.UpdatedAt,
				"version":     gorm.Expr("identity.user_blocks.version + 1"),
			}),
		}).Create(&m).Error; err != nil {
			return fmt.Errorf("postgres: upsert block: %w", err)
		}

		var stored models.UserBlock
		if err := tx.Select(blockColumns).
			Where("blocker_user_id = ? AND blocked_user_id = ?", b.BlockerUserID, b.BlockedUserID).
			First(&stored).Error; err != nil {
			return fmt.Errorf("postgres: reload block: %w", err)
		}
		out = BlockFromModel(stored)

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
	var n int64
	err := r.db.Gorm.WithContext(ctx).Model(&models.UserBlock{}).
		Where("blocker_user_id = ? AND blocked_user_id = ?", blockerID, blockedID).
		Where("(expires_at IS NULL OR expires_at > now())").
		Limit(1).
		Count(&n).Error
	if err != nil {
		return false, fmt.Errorf("postgres: exists block: %w", err)
	}
	return n > 0, nil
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
		NextAttemptAt:    &now,
	}
	if err := tx.Create(&ev).Error; err != nil {
		return fmt.Errorf("postgres: insert block outbox: %w", err)
	}
	return nil
}
