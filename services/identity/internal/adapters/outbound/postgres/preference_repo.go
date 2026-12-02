package postgres

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/devcldkai229/glitch/services/identity/internal/adapters/outbound/postgres/models"
	"github.com/devcldkai229/glitch/services/identity/internal/domain/userprofile"
	"github.com/devcldkai229/glitch/services/identity/internal/ports"
	"github.com/google/uuid"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// PreferenceRepo persists identity.user_preferences.
type PreferenceRepo struct {
	db *DB
}

// NewPreferenceRepo constructs a PreferenceRepo.
func NewPreferenceRepo(db *DB) *PreferenceRepo {
	return &PreferenceRepo{db: db}
}

const preferenceProjectedColumns = `
	id, user_id, allow_dm, allow_mentions, allow_discovery,
	allow_behavior_tracking, allow_ai_features, allow_model_training,
	safety_filter_level, notify_push, notify_email, digest_frequency,
	privacy_policy_version, consent_updated_at, created_at, updated_at, version
`

// FindByUserID loads preferences via UNIQUE(user_id).
func (r *PreferenceRepo) FindByUserID(ctx context.Context, userID uuid.UUID) (userprofile.Preferences, error) {
	var m models.UserPreferences
	err := r.db.Gorm.WithContext(ctx).
		Select(preferenceProjectedColumns).
		Where("user_id = ?", userID).
		First(&m).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return userprofile.Preferences{}, ErrNotFound
	}
	if err != nil {
		return userprofile.Preferences{}, fmt.Errorf("postgres: find preferences: %w", err)
	}
	return PreferencesFromModel(m), nil
}

// CreateDefaults inserts default preferences; ignores unique(user_id) races.
func (r *PreferenceRepo) CreateDefaults(ctx context.Context, userID uuid.UUID) error {
	now := time.Now().UTC()
	id, err := uuid.NewV7()
	if err != nil {
		return fmt.Errorf("postgres: preferences uuid: %w", err)
	}
	p := userprofile.DefaultPreferences(id, userID, now)
	m := PreferencesToModel(p)
	if err := r.db.Gorm.WithContext(ctx).
		Clauses(clause.OnConflict{
			Columns:   []clause.Column{{Name: "user_id"}},
			DoNothing: true,
		}).
		Create(&m).Error; err != nil {
		return fmt.Errorf("postgres: create preferences defaults: %w", err)
	}
	return nil
}

// UpdateIfVersion applies an optimistic update; optional consent outbox in the same TX.
func (r *PreferenceRepo) UpdateIfVersion(
	ctx context.Context,
	p userprofile.Preferences,
	expectedVersion int64,
	consent *ports.ConsentOutboxPayload,
) (bool, error) {
	var updated bool
	err := r.db.Gorm.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		res := tx.Model(&models.UserPreferences{}).
			Where("user_id = ? AND version = ?", p.UserID, expectedVersion).
			Updates(map[string]any{
				"allow_dm":                p.AllowDM,
				"allow_mentions":          p.AllowMentions,
				"allow_discovery":         p.AllowDiscovery,
				"allow_behavior_tracking": p.AllowBehaviorTracking,
				"allow_ai_features":       p.AllowAIFeatures,
				"allow_model_training":    p.AllowModelTraining,
				"safety_filter_level":     p.SafetyFilterLevel,
				"notify_push":             p.NotifyPush,
				"notify_email":            p.NotifyEmail,
				"digest_frequency":        string(p.DigestFrequency),
				"privacy_policy_version":  p.PrivacyPolicyVersion,
				"consent_updated_at":      p.ConsentUpdatedAt,
				"updated_at":              p.UpdatedAt,
				"version":                 p.Version,
			})
		if res.Error != nil {
			return fmt.Errorf("postgres: update preferences: %w", res.Error)
		}
		if res.RowsAffected == 0 {
			updated = false
			return nil
		}
		updated = true
		if consent == nil {
			return nil
		}
		payload, err := json.Marshal(consent)
		if err != nil {
			return fmt.Errorf("postgres: marshal consent outbox: %w", err)
		}
		eventID, err := uuid.NewV7()
		if err != nil {
			return err
		}
		ver := consent.Version
		now := p.UpdatedAt
		if now.IsZero() {
			now = time.Now().UTC()
		}
		ev := models.OutboxEvent{
			EventID:          eventID,
			AggregateType:    "user_preferences",
			AggregateID:      p.UserID,
			AggregateVersion: &ver,
			EventType:        "identity.user.consent_changed",
			SchemaVersion:    1,
			OccurredAt:       now,
			CreatedAt:        now,
			Payload:          payload,
			Traceparent:      traceOf(tx.Statement.Context),
			NextAttemptAt:    &now,
		}
		if err := tx.Create(&ev).Error; err != nil {
			return fmt.Errorf("postgres: insert consent outbox: %w", err)
		}
		return nil
	})
	if err != nil {
		return false, err
	}
	return updated, nil
}
