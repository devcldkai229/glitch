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

// Friends answers whether two users are friends (identity.friendships).
type Friends interface {
	AreFriends(ctx context.Context, a, b uuid.UUID) (bool, error)
}

// View is a profile as the viewer may see it. Restricted means a PRIVATE
// profile seen by someone who is neither its owner nor a friend: only the
// basics (id, handle, display name, avatar) are filled, like a locked
// profile on a social network (GL-ADR-031).
// Self means the viewer is the profile's owner: only then do private
// fields (locale, timezone, last seen, onboarding) leave the service.
type View struct {
	userprofile.Profile
	Restricted bool
	Self       bool
}

// Blocks answers whether blocker has an active block on blocked.
type Blocks interface {
	Exists(ctx context.Context, blockerID, blockedID uuid.UUID) (bool, error)
}

// Handler loads public profile projections by id or handle.
type Handler struct {
	Repo ports.ProfileRepository
	// Friends lets friends see a PRIVATE profile in full (nil: nobody but the owner).
	Friends Friends
	// Blocks hides a profile from someone its owner blocked (404, like an
	// unknown user). Nil: blocks are not consulted.
	Blocks Blocks
}

// ByID returns a profile visible to the viewer.
func (h *Handler) ByID(ctx context.Context, viewer Viewer, id uuid.UUID) (View, error) {
	if id == uuid.Nil {
		return View{}, ErrInvalidInput
	}
	p, err := h.Repo.FindByIDProjected(ctx, id)
	if err != nil {
		if errors.Is(err, postgres.ErrNotFound) {
			return View{}, ErrNotFound
		}
		return View{}, err
	}
	return h.filter(ctx, viewer, p)
}

// ByHandle returns a profile visible to the viewer via partial unique handle index.
func (h *Handler) ByHandle(ctx context.Context, viewer Viewer, rawHandle string) (View, error) {
	_, norm, ok := userprofile.NormalizeHandle(rawHandle)
	if !ok {
		return View{}, ErrInvalidInput
	}
	p, err := h.Repo.FindByHandleNormalized(ctx, norm)
	if err != nil {
		if errors.Is(err, postgres.ErrNotFound) {
			return View{}, ErrNotFound
		}
		return View{}, err
	}
	return h.filter(ctx, viewer, p)
}

func (h *Handler) filter(ctx context.Context, viewer Viewer, p userprofile.Profile) (View, error) {
	if p.DeletedAt != nil || !visibleStatus(p.Status) {
		return View{}, ErrNotFound
	}
	var viewerID uuid.UUID
	if viewer.Issuer != "" && viewer.Subject != "" {
		self, err := h.Repo.FindByOIDCProjected(ctx, viewer.Issuer, viewer.Subject)
		if err == nil {
			viewerID = self.ID
		} else if !errors.Is(err, postgres.ErrNotFound) {
			return View{}, err
		}
	}
	if viewerID == p.ID {
		return View{Profile: p, Self: true}, nil
	}
	if viewerID != uuid.Nil && h.Blocks != nil {
		blocked, err := h.Blocks.Exists(ctx, p.ID, viewerID)
		if err != nil {
			return View{}, err
		}
		if blocked {
			return View{}, ErrNotFound
		}
	}
	if p.ProfileVisibility != userprofile.VisibilityPrivate {
		return View{Profile: p}, nil
	}
	if viewerID != uuid.Nil && h.Friends != nil {
		ok, err := h.Friends.AreFriends(ctx, viewerID, p.ID)
		if err != nil {
			return View{}, err
		}
		if ok {
			return View{Profile: p}, nil
		}
	}
	return View{Profile: basics(p), Restricted: true}, nil
}

// basics keeps what a locked profile still shows.
func basics(p userprofile.Profile) userprofile.Profile {
	return userprofile.Profile{
		ID: p.ID, Handle: p.Handle, DisplayName: p.DisplayName, Status: p.Status,
		AvatarKind: p.AvatarKind, AvatarStyle: p.AvatarStyle, AvatarSeed: p.AvatarSeed, AvatarObjectKey: p.AvatarObjectKey,
		ProfileVisibility: p.ProfileVisibility, CreatedAt: p.CreatedAt,
	}
}

func visibleStatus(s userprofile.UserStatus) bool {
	return s == userprofile.UserStatusActive
}
