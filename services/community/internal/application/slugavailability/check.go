package slugavailability

import (
	"context"

	"github.com/devcldkai229/glitch/services/community/internal/adapters/outbound/identityclient"
	"github.com/devcldkai229/glitch/services/community/internal/application/apperrors"
	"github.com/devcldkai229/glitch/services/community/internal/domain/community"
	"github.com/devcldkai229/glitch/services/community/internal/ports"
)

// Handler checks slug availability.
type Handler struct {
	Users ports.UserResolver
	Repo  ports.CommunityRepository
}

// Handle normalizes the slug and probes the unique index.
func (h *Handler) Handle(ctx context.Context, issuer, subject, rawSlug string) (available bool, normalized string, err error) {
	if _, _, err := h.Users.Resolve(ctx, issuer, subject); err != nil {
		return false, "", mapResolveErr(err)
	}
	normalized, err = community.NormalizeSlug(rawSlug)
	if err != nil {
		return false, "", apperrors.ErrInvalidInput
	}
	ok, err := h.Repo.SlugAvailable(ctx, normalized)
	if err != nil {
		return false, "", err
	}
	return ok, normalized, nil
}

func mapResolveErr(err error) error {
	switch {
	case err == identityclient.ErrNotFound, err == identityclient.ErrInactive:
		return apperrors.ErrInactive
	case err == identityclient.ErrUnavailable:
		return apperrors.ErrUnavailable
	default:
		return err
	}
}
