package postgres

import (
	"context"
	"fmt"
	"time"

	"github.com/devcldkai229/glitch/services/identity/internal/adapters/outbound/postgres/models"
	"github.com/devcldkai229/glitch/services/identity/internal/domain/userprofile"
	"github.com/google/uuid"
	"gorm.io/gorm"
)

// InterestRepo persists topic catalog and explicit interests.
type InterestRepo struct {
	db *DB
}

// NewInterestRepo constructs an InterestRepo.
func NewInterestRepo(db *DB) *InterestRepo {
	return &InterestRepo{db: db}
}

// ListActiveTopics returns active catalog entries ordered by sort_order.
func (r *InterestRepo) ListActiveTopics(ctx context.Context) ([]userprofile.TopicCatalogEntry, error) {
	var rows []models.TopicCatalog
	err := r.db.Gorm.WithContext(ctx).
		Where("active = ?", true).
		Order("sort_order ASC, topic_key ASC").
		Find(&rows).Error
	if err != nil {
		return nil, fmt.Errorf("postgres: list topics: %w", err)
	}
	out := make([]userprofile.TopicCatalogEntry, 0, len(rows))
	for _, m := range rows {
		out = append(out, userprofile.TopicCatalogEntry{
			TopicKey:  m.TopicKey,
			Label:     m.Label,
			SortOrder: m.SortOrder,
			Active:    m.Active,
		})
	}
	return out, nil
}

// ActiveTopicKeys returns the subset of keys that exist and are active.
func (r *InterestRepo) ActiveTopicKeys(ctx context.Context, keys []string) (map[string]struct{}, error) {
	out := make(map[string]struct{}, len(keys))
	if len(keys) == 0 {
		return out, nil
	}
	var found []string
	err := r.db.Gorm.WithContext(ctx).Model(&models.TopicCatalog{}).
		Where("topic_key IN ? AND active = ?", keys, true).
		Pluck("topic_key", &found).Error
	if err != nil {
		return nil, fmt.Errorf("postgres: active topic keys: %w", err)
	}
	for _, k := range found {
		out[k] = struct{}{}
	}
	return out, nil
}

// ListExplicitByUser returns EXPLICIT interests for a user.
func (r *InterestRepo) ListExplicitByUser(ctx context.Context, userID uuid.UUID) ([]userprofile.TopicInterest, error) {
	var rows []models.UserTopicInterest
	err := r.db.Gorm.WithContext(ctx).
		Where("user_id = ? AND source = ?", userID, string(userprofile.InterestSourceExplicit)).
		Order("topic_key ASC").
		Find(&rows).Error
	if err != nil {
		return nil, fmt.Errorf("postgres: list interests: %w", err)
	}
	out := make([]userprofile.TopicInterest, 0, len(rows))
	for _, m := range rows {
		out = append(out, TopicInterestFromModel(m))
	}
	return out, nil
}

// ReplaceExplicit atomically replaces EXPLICIT interests for a user (does not touch IMPORTED).
// Locks the profile row FOR UPDATE so concurrent first writes serialize.
func (r *InterestRepo) ReplaceExplicit(ctx context.Context, userID uuid.UUID, interests []userprofile.TopicInterest) error {
	return r.db.Gorm.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		// A string: GORM treats a bare uuid.UUID as an array of rows, not one value.
		var lockID string
		if err := tx.Raw(
			`SELECT id FROM identity.user_profiles WHERE id = ? FOR UPDATE`,
			userID,
		).Scan(&lockID).Error; err != nil {
			return fmt.Errorf("postgres: lock profile: %w", err)
		}
		if lockID == "" {
			return fmt.Errorf("postgres: lock profile: %w", ErrNotFound)
		}
		if err := tx.Where("user_id = ? AND source = ?", userID, string(userprofile.InterestSourceExplicit)).
			Delete(&models.UserTopicInterest{}).Error; err != nil {
			return fmt.Errorf("postgres: delete explicit interests: %w", err)
		}
		now := time.Now().UTC()
		for _, t := range interests {
			m := TopicInterestToModel(t)
			if m.CreatedAt.IsZero() {
				m.CreatedAt = now
			}
			if m.UpdatedAt.IsZero() {
				m.UpdatedAt = now
			}
			if err := tx.Create(&m).Error; err != nil {
				return fmt.Errorf("postgres: insert interest: %w", err)
			}
		}
		return nil
	})
}
