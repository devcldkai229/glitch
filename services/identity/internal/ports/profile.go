package ports

import (
	"context"

	"github.com/devcldkai229/glitch/services/identity/internal/domain/userprofile"
	"github.com/google/uuid"
)

// ProfileRepository loads and persists user profiles.
type ProfileRepository interface {
	// Full-row reads for write paths (version / OIDC fields required).
	FindByOIDC(ctx context.Context, issuer, subject string) (userprofile.Profile, error)
	FindByID(ctx context.Context, id uuid.UUID) (userprofile.Profile, error)

	// Narrow projections for hot-path reads (index predicates + response columns only).
	FindByOIDCProjected(ctx context.Context, issuer, subject string) (userprofile.Profile, error)
	FindByIDProjected(ctx context.Context, id uuid.UUID) (userprofile.Profile, error)
	FindByHandleNormalized(ctx context.Context, handleNormalized string) (userprofile.Profile, error)

	Create(ctx context.Context, p userprofile.Profile) error
	Update(ctx context.Context, p userprofile.Profile) error

	// HandleExists uses EXISTS/LIMIT 1 against the partial unique handle index.
	HandleExists(ctx context.Context, handleNormalized string) (bool, error)
	HandleExistsExcept(ctx context.Context, handleNormalized string, exceptUserID uuid.UUID) (bool, error)
}

// InterestRepository manages explicit topic interests and the topic catalog.
type InterestRepository interface {
	ListActiveTopics(ctx context.Context) ([]userprofile.TopicCatalogEntry, error)
	ActiveTopicKeys(ctx context.Context, keys []string) (map[string]struct{}, error)
	ListExplicitByUser(ctx context.Context, userID uuid.UUID) ([]userprofile.TopicInterest, error)
	ReplaceExplicit(ctx context.Context, userID uuid.UUID, interests []userprofile.TopicInterest) error
}

// ObjectStore issues LocalStack-only presigned URLs and verifies uploaded objects.
type ObjectStore interface {
	PresignPut(ctx context.Context, objectKey, contentType string, maxBytes int64) (url string, err error)
	PresignGet(ctx context.Context, objectKey string) (url string, err error)
	HeadObject(ctx context.Context, objectKey string) (contentType string, size int64, err error)
	GetObjectHeadBytes(ctx context.Context, objectKey string, n int) ([]byte, error)
}
