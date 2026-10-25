package postgres

import (
	"context"
	"errors"
	"fmt"

	"github.com/devcldkai229/glitch/services/identity/internal/adapters/outbound/postgres/models"
	"github.com/devcldkai229/glitch/services/identity/internal/domain/userprofile"
	"github.com/google/uuid"
	"gorm.io/gorm"
)

// ErrNotFound is returned when a profile row is missing.
var ErrNotFound = errors.New("postgres: profile not found")

// ProfileRepo is a GORM-backed profile repository.
type ProfileRepo struct {
	db *DB
}

// NewProfileRepo constructs a ProfileRepo.
func NewProfileRepo(db *DB) *ProfileRepo {
	return &ProfileRepo{db: db}
}

// Columns returned by projected lookups — matches public profile /me DTO fields.
const profileProjectedColumns = `
	id, handle, handle_normalized, display_name, bio,
	avatar_kind, avatar_style, avatar_seed, avatar_object_key,
	locale, timezone, status, profile_visibility,
	onboarding_completed_at, last_seen_at, deleted_at, created_at, updated_at
`

// FindByOIDC loads a full profile row by Cognito issuer+subject (UNIQUE index).
func (r *ProfileRepo) FindByOIDC(ctx context.Context, issuer, subject string) (userprofile.Profile, error) {
	var m models.UserProfile
	err := r.db.Gorm.WithContext(ctx).
		Where("oidc_issuer = ? AND oidc_subject = ?", issuer, subject).
		First(&m).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return userprofile.Profile{}, ErrNotFound
	}
	if err != nil {
		return userprofile.Profile{}, fmt.Errorf("postgres: find by oidc: %w", err)
	}
	return ProfileFromModel(m), nil
}

// FindByOIDCProjected loads response columns only via UNIQUE (oidc_issuer, oidc_subject).
func (r *ProfileRepo) FindByOIDCProjected(ctx context.Context, issuer, subject string) (userprofile.Profile, error) {
	var m models.UserProfile
	err := r.db.Gorm.WithContext(ctx).
		Select(profileProjectedColumns).
		Where("oidc_issuer = ? AND oidc_subject = ?", issuer, subject).
		First(&m).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return userprofile.Profile{}, ErrNotFound
	}
	if err != nil {
		return userprofile.Profile{}, fmt.Errorf("postgres: find by oidc projected: %w", err)
	}
	return ProfileFromModel(m), nil
}

// FindByID loads a full profile by primary key.
func (r *ProfileRepo) FindByID(ctx context.Context, id uuid.UUID) (userprofile.Profile, error) {
	var m models.UserProfile
	err := r.db.Gorm.WithContext(ctx).Where("id = ?", id).First(&m).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return userprofile.Profile{}, ErrNotFound
	}
	if err != nil {
		return userprofile.Profile{}, fmt.Errorf("postgres: find by id: %w", err)
	}
	return ProfileFromModel(m), nil
}

// FindByIDProjected loads response columns by primary key for non-deleted rows.
func (r *ProfileRepo) FindByIDProjected(ctx context.Context, id uuid.UUID) (userprofile.Profile, error) {
	var m models.UserProfile
	err := r.db.Gorm.WithContext(ctx).
		Select(profileProjectedColumns).
		Where("id = ? AND deleted_at IS NULL", id).
		First(&m).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return userprofile.Profile{}, ErrNotFound
	}
	if err != nil {
		return userprofile.Profile{}, fmt.Errorf("postgres: find by id projected: %w", err)
	}
	return ProfileFromModel(m), nil
}

// FindByIDsProjected batch-loads public profile fields for non-deleted rows.
func (r *ProfileRepo) FindByIDsProjected(ctx context.Context, ids []uuid.UUID) ([]userprofile.Profile, error) {
	if len(ids) == 0 {
		return nil, nil
	}
	var rows []models.UserProfile
	err := r.db.Gorm.WithContext(ctx).
		Select(profileProjectedColumns).
		Where("id IN ? AND deleted_at IS NULL", ids).
		Find(&rows).Error
	if err != nil {
		return nil, fmt.Errorf("postgres: find by ids projected: %w", err)
	}
	out := make([]userprofile.Profile, 0, len(rows))
	for _, m := range rows {
		out = append(out, ProfileFromModel(m))
	}
	return out, nil
}

// FindByIDsInternal batch-loads public fields by primary key (includes soft-deleted).
func (r *ProfileRepo) FindByIDsInternal(ctx context.Context, ids []uuid.UUID) ([]userprofile.Profile, error) {
	if len(ids) == 0 {
		return nil, nil
	}
	var rows []models.UserProfile
	err := r.db.Gorm.WithContext(ctx).
		Select(profileProjectedColumns).
		Where("id IN ?", ids).
		Find(&rows).Error
	if err != nil {
		return nil, fmt.Errorf("postgres: find by ids internal: %w", err)
	}
	out := make([]userprofile.Profile, 0, len(rows))
	for _, m := range rows {
		out = append(out, ProfileFromModel(m))
	}
	return out, nil
}

// FindByHandleNormalized looks up an active profile via the partial unique index.
func (r *ProfileRepo) FindByHandleNormalized(ctx context.Context, handleNormalized string) (userprofile.Profile, error) {
	var m models.UserProfile
	err := r.db.Gorm.WithContext(ctx).
		Select(profileProjectedColumns).
		Where("handle_normalized = ? AND deleted_at IS NULL", handleNormalized).
		First(&m).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return userprofile.Profile{}, ErrNotFound
	}
	if err != nil {
		return userprofile.Profile{}, fmt.Errorf("postgres: find by handle: %w", err)
	}
	return ProfileFromModel(m), nil
}

// Create inserts a new profile row.
func (r *ProfileRepo) Create(ctx context.Context, p userprofile.Profile) error {
	m := ProfileToModel(p)
	if err := r.db.Gorm.WithContext(ctx).Create(&m).Error; err != nil {
		return fmt.Errorf("postgres: create profile: %w", err)
	}
	return nil
}

// Update persists an existing profile (legacy full Save; prefer UpdateIfVersion for writes).
func (r *ProfileRepo) Update(ctx context.Context, p userprofile.Profile) error {
	m := ProfileToModel(p)
	if err := r.db.Gorm.WithContext(ctx).Save(&m).Error; err != nil {
		return fmt.Errorf("postgres: update profile: %w", err)
	}
	return nil
}

// UpdateIfVersion applies an optimistic profile update when version matches.
func (r *ProfileRepo) UpdateIfVersion(ctx context.Context, p userprofile.Profile, expectedVersion int64) (bool, error) {
	res := r.db.Gorm.WithContext(ctx).Model(&models.UserProfile{}).
		Where("id = ? AND version = ?", p.ID, expectedVersion).
		Updates(map[string]any{
			"handle":                  p.Handle,
			"handle_normalized":       p.HandleNormalized,
			"display_name":            p.DisplayName,
			"bio":                     p.Bio,
			"avatar_kind":             string(p.AvatarKind),
			"avatar_style":            p.AvatarStyle,
			"avatar_seed":             p.AvatarSeed,
			"avatar_object_key":       p.AvatarObjectKey,
			"locale":                  p.Locale,
			"timezone":                p.Timezone,
			"status":                  string(p.Status),
			"status_reason":           p.StatusReason,
			"status_changed_at":       p.StatusChangedAt,
			"last_seen_at":            p.LastSeenAt,
			"profile_visibility":      string(p.ProfileVisibility),
			"onboarding_completed_at": p.OnboardingCompletedAt,
			"deleted_at":              p.DeletedAt,
			"updated_at":              p.UpdatedAt,
			"version":                 p.Version,
		})
	if res.Error != nil {
		return false, fmt.Errorf("postgres: update profile if version: %w", res.Error)
	}
	return res.RowsAffected > 0, nil
}

const profileStatusColumns = `id, status, updated_at, version`

// FindStatusByID loads a narrow status projection by primary key.
func (r *ProfileRepo) FindStatusByID(ctx context.Context, id uuid.UUID) (userprofile.Profile, error) {
	var m models.UserProfile
	err := r.db.Gorm.WithContext(ctx).
		Select(profileStatusColumns).
		Where("id = ?", id).
		First(&m).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return userprofile.Profile{}, ErrNotFound
	}
	if err != nil {
		return userprofile.Profile{}, fmt.Errorf("postgres: find status by id: %w", err)
	}
	return ProfileFromModel(m), nil
}

// HandleExists reports whether an active handle_normalized is taken (EXISTS / LIMIT 1).
func (r *ProfileRepo) HandleExists(ctx context.Context, handleNormalized string) (bool, error) {
	var one int
	err := r.db.Gorm.WithContext(ctx).
		Raw(
			`SELECT 1 FROM identity.user_profiles WHERE handle_normalized = ? AND deleted_at IS NULL LIMIT 1`,
			handleNormalized,
		).Scan(&one).Error
	if err != nil {
		return false, fmt.Errorf("postgres: handle exists: %w", err)
	}
	return one == 1, nil
}

// HandleExistsExcept reports whether handle is taken by another active user.
func (r *ProfileRepo) HandleExistsExcept(ctx context.Context, handleNormalized string, exceptUserID uuid.UUID) (bool, error) {
	var one int
	err := r.db.Gorm.WithContext(ctx).
		Raw(
			`SELECT 1 FROM identity.user_profiles WHERE handle_normalized = ? AND deleted_at IS NULL AND id <> ? LIMIT 1`,
			handleNormalized, exceptUserID,
		).Scan(&one).Error
	if err != nil {
		return false, fmt.Errorf("postgres: handle exists except: %w", err)
	}
	return one == 1, nil
}
