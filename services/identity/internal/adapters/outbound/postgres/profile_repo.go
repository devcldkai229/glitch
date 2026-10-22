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

// FindByOIDC loads a profile by Cognito issuer+subject.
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

// FindByID loads a profile by GLITCH user id.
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

// Create inserts a new profile row.
func (r *ProfileRepo) Create(ctx context.Context, p userprofile.Profile) error {
	m := ProfileToModel(p)
	if err := r.db.Gorm.WithContext(ctx).Create(&m).Error; err != nil {
		return fmt.Errorf("postgres: create profile: %w", err)
	}
	return nil
}

// Update persists an existing profile.
func (r *ProfileRepo) Update(ctx context.Context, p userprofile.Profile) error {
	m := ProfileToModel(p)
	if err := r.db.Gorm.WithContext(ctx).Save(&m).Error; err != nil {
		return fmt.Errorf("postgres: update profile: %w", err)
	}
	return nil
}

// HandleExists reports whether an active handle_normalized is taken.
func (r *ProfileRepo) HandleExists(ctx context.Context, handleNormalized string) (bool, error) {
	var count int64
	err := r.db.Gorm.WithContext(ctx).Model(&models.UserProfile{}).
		Where("handle_normalized = ? AND deleted_at IS NULL", handleNormalized).
		Count(&count).Error
	if err != nil {
		return false, fmt.Errorf("postgres: handle exists: %w", err)
	}
	return count > 0, nil
}

// HandleExistsExcept reports whether handle is taken by another active user.
func (r *ProfileRepo) HandleExistsExcept(ctx context.Context, handleNormalized string, exceptUserID uuid.UUID) (bool, error) {
	var count int64
	err := r.db.Gorm.WithContext(ctx).Model(&models.UserProfile{}).
		Where("handle_normalized = ? AND deleted_at IS NULL AND id <> ?", handleNormalized, exceptUserID).
		Count(&count).Error
	if err != nil {
		return false, fmt.Errorf("postgres: handle exists except: %w", err)
	}
	return count > 0, nil
}
