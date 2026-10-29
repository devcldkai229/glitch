package getprofile

import (
	"context"
	"errors"

	"github.com/devcldkai229/glitch/services/identity/internal/adapters/outbound/postgres"
	"github.com/devcldkai229/glitch/services/identity/internal/domain/userprofile"
	"github.com/devcldkai229/glitch/services/identity/internal/ports"
	"github.com/google/uuid"
)

var (
	ErrNotFound     = errors.New("getprofile: not found")
	ErrInvalidInput = errors.New("getprofile: invalid input")
)

// Viewer identifies the authenticated caller (OIDC) for visibility checks.
type Viewer struct {
	Issuer  string
	Subject string
}

// Handler loads public profile projections by id or handle.
type Handler struct {
	Repo ports.ProfileRepository
}

// ByID returns a profile visible to the viewer.
func (h *Handler) ByID(ctx context.Context, viewer Viewer, id uuid.UUID) (userprofile.Profile, error) {
	if id == uuid.Nil {
		return userprofile.Profile{}, ErrInvalidInput
	}
	p, err := h.Repo.FindByIDProjected(ctx, id)
	if err != nil {
		if errors.Is(err, postgres.ErrNotFound) {
			return userprofile.Profile{}, ErrNotFound
		}
		return userprofile.Profile{}, err
	}
	return h.filter(ctx, viewer, p)
}

// ByHandle returns a profile visible to the viewer via partial unique handle index.
func (h *Handler) ByHandle(ctx context.Context, viewer Viewer, rawHandle string) (userprofile.Profile, error) {
	_, norm, ok := userprofile.NormalizeHandle(rawHandle)
	if !ok {
		return userprofile.Profile{}, ErrInvalidInput
	}
	p, err := h.Repo.FindByHandleNormalized(ctx, norm)
	if err != nil {
		if errors.Is(err, postgres.ErrNotFound) {
			return userprofile.Profile{}, ErrNotFound
		}
		return userprofile.Profile{}, err
	}
	return h.filter(ctx, viewer, p)
}

func (h *Handler) filter(ctx context.Context, viewer Viewer, p userprofile.Profile) (userprofile.Profile, error) {
	if p.DeletedAt != nil || !visibleStatus(p.Status) {
		return userprofile.Profile{}, ErrNotFound
	}

	owner := false
	if viewer.Issuer != "" && viewer.Subject != "" {
		self, err := h.Repo.FindByOIDCProjected(ctx, viewer.Issuer, viewer.Subject)
		if err == nil && self.ID == p.ID {
			owner = true
		} else if err != nil && !errors.Is(err, postgres.ErrNotFound) {
			return userprofile.Profile{}, err
		}
	}

	if p.ProfileVisibility == userprofile.VisibilityPrivate && !owner {
		return userprofile.Profile{}, ErrNotFound
	}
	return p, nil
}

func visibleStatus(s userprofile.UserStatus) bool {
	return s == userprofile.UserStatusActive
}
