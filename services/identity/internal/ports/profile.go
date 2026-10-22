package ports

import (
	"context"

	"github.com/devcldkai229/glitch/services/identity/internal/domain/userprofile"
	"github.com/google/uuid"
)

// ProfileRepository loads and persists user profiles.
type ProfileRepository interface {
	FindByOIDC(ctx context.Context, issuer, subject string) (userprofile.Profile, error)
	FindByID(ctx context.Context, id uuid.UUID) (userprofile.Profile, error)
	Create(ctx context.Context, p userprofile.Profile) error
	Update(ctx context.Context, p userprofile.Profile) error
	HandleExists(ctx context.Context, handleNormalized string) (bool, error)
}
