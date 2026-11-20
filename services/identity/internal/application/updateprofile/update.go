package updateprofile

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/devcldkai229/glitch/services/identity/internal/adapters/outbound/postgres"
	"github.com/devcldkai229/glitch/services/identity/internal/domain/userprofile"
	"github.com/devcldkai229/glitch/services/identity/internal/ports"
)

var (
	ErrInvalidInput = errors.New("updateprofile: invalid input")
	ErrHandleTaken  = errors.New("updateprofile: handle taken")
	ErrNotFound     = errors.New("updateprofile: profile not found")
	ErrForbidden    = errors.New("updateprofile: forbidden")
	ErrConflict     = errors.New("updateprofile: version conflict")
)

// Input updates display name, handle, bio/locale/timezone, and/or DiceBear avatar.
type Input struct {
	Issuer      string
	Subject     string
	DisplayName *string
	Handle      *string
	Bio         *string
	Locale      *string
	Timezone    *string
	// Visibility is PUBLIC | PRIVATE | UNLISTED.
	Visibility  *string
	AvatarKind  *string // NONE | DICEBEAR (OBJECT via avatar complete only)
	AvatarStyle *string
	AvatarSeed  *string
}

// Handler updates an authenticated user's profile fields.
type Handler struct {
	Repo ports.ProfileRepository
	Now  func() time.Time
}

func (h *Handler) now() time.Time {
	if h.Now != nil {
		return h.Now().UTC()
	}
	return time.Now().UTC()
}

// Handle applies profile updates for the OIDC principal.
func (h *Handler) Handle(ctx context.Context, in Input) (userprofile.Profile, error) {
	if in.Issuer == "" || in.Subject == "" {
		return userprofile.Profile{}, ErrInvalidInput
	}
	p, err := h.Repo.FindByOIDC(ctx, in.Issuer, in.Subject)
	if err != nil {
		if errors.Is(err, postgres.ErrNotFound) {
			return userprofile.Profile{}, ErrNotFound
		}
		return userprofile.Profile{}, err
	}
	if p.Status != userprofile.UserStatusActive {
		return userprofile.Profile{}, ErrForbidden
	}

	changed := false
	if in.DisplayName != nil {
		dn := strings.TrimSpace(*in.DisplayName)
		if dn == "" || len(dn) > 100 {
			return userprofile.Profile{}, ErrInvalidInput
		}
		p.DisplayName = dn
		changed = true
	}
	if in.Handle != nil {
		handle, norm, ok := userprofile.NormalizeHandle(*in.Handle)
		if !ok {
			return userprofile.Profile{}, ErrInvalidInput
		}
		taken, err := h.Repo.HandleExistsExcept(ctx, norm, p.ID)
		if err != nil {
			return userprofile.Profile{}, err
		}
		if taken {
			return userprofile.Profile{}, ErrHandleTaken
		}
		p.Handle = handle
		p.HandleNormalized = norm
		changed = true
	}
	if in.Bio != nil {
		bio := strings.TrimSpace(*in.Bio)
		if len(bio) > 500 {
			return userprofile.Profile{}, ErrInvalidInput
		}
		if bio == "" {
			p.Bio = nil
		} else {
			p.Bio = &bio
		}
		changed = true
	}
	if in.Locale != nil {
		loc := strings.TrimSpace(*in.Locale)
		if loc == "" {
			p.Locale = nil
		} else if len(loc) > 16 {
			return userprofile.Profile{}, ErrInvalidInput
		} else {
			p.Locale = &loc
		}
		changed = true
	}
	if in.Timezone != nil {
		tz := strings.TrimSpace(*in.Timezone)
		if tz == "" {
			p.Timezone = nil
		} else if len(tz) > 64 {
			return userprofile.Profile{}, ErrInvalidInput
		} else {
			p.Timezone = &tz
		}
		changed = true
	}
	if in.Visibility != nil {
		v := userprofile.Visibility(strings.ToUpper(strings.TrimSpace(*in.Visibility)))
		if !v.Valid() {
			return userprofile.Profile{}, ErrInvalidInput
		}
		p.ProfileVisibility = v
		changed = true
	}
	if in.AvatarKind != nil {
		kind := userprofile.AvatarKind(strings.ToUpper(strings.TrimSpace(*in.AvatarKind)))
		switch kind {
		case userprofile.AvatarKindNone:
			p.AvatarKind = userprofile.AvatarKindNone
			p.AvatarStyle = nil
			p.AvatarSeed = nil
			// Keep object key if previously uploaded; kind NONE clears display preference only when explicit.
			changed = true
		case userprofile.AvatarKindDicebear:
			style := ""
			seed := ""
			if in.AvatarStyle != nil {
				style = strings.TrimSpace(*in.AvatarStyle)
			}
			if in.AvatarSeed != nil {
				seed = strings.TrimSpace(*in.AvatarSeed)
			}
			if !userprofile.ValidDiceBear(style, seed) {
				return userprofile.Profile{}, ErrInvalidInput
			}
			p.AvatarKind = userprofile.AvatarKindDicebear
			p.AvatarStyle = &style
			p.AvatarSeed = &seed
			p.AvatarObjectKey = nil
			changed = true
		default:
			// OBJECT must go through avatar complete.
			return userprofile.Profile{}, ErrInvalidInput
		}
	}

	if !changed {
		return p, nil
	}
	expected := p.Version
	now := h.now()
	p.UpdatedAt = now
	p.Version = expected + 1
	ok, err := h.Repo.UpdateIfVersion(ctx, p, expected)
	if err != nil {
		return userprofile.Profile{}, fmt.Errorf("updateprofile: %w", err)
	}
	if !ok {
		return userprofile.Profile{}, ErrConflict
	}
	return p, nil
}
