package syncprofile

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"strings"
	"time"
	"unicode"

	"github.com/devcldkai229/glitch/services/identity/internal/adapters/outbound/postgres"
	"github.com/devcldkai229/glitch/services/identity/internal/domain/userprofile"
	"github.com/devcldkai229/glitch/services/identity/internal/ports"
	"github.com/google/uuid"
)

// Errors returned to the HTTP layer.
var (
	ErrForbidden = errors.New("syncprofile: account not allowed")
	ErrConflict  = errors.New("syncprofile: handle conflict")
)

// Input is the verified OIDC principal (and optional Cognito username hint).
type Input struct {
	Issuer          string
	Subject         string
	Username        string // optional cognito:username / preferred_username
	PreferredHandle string // optional preferred handle for first-time provision
}

// Handler upserts a user profile for the Cognito principal.
type Handler struct {
	Repo        ports.ProfileRepository
	Preferences ports.PreferencesRepository // optional; creates defaults on first provision
	Now         func() time.Time
}

// Handle creates or refreshes the profile for issuer+subject.
func (h *Handler) Handle(ctx context.Context, in Input) (userprofile.Profile, error) {
	if in.Issuer == "" || in.Subject == "" {
		return userprofile.Profile{}, fmt.Errorf("syncprofile: issuer and subject required")
	}
	now := h.now()

	existing, err := h.Repo.FindByOIDC(ctx, in.Issuer, in.Subject)
	if err == nil {
		if blocked(existing.Status) {
			return userprofile.Profile{}, ErrForbidden
		}
		existing.LastSeenAt = &now
		existing.UpdatedAt = now
		existing.Version++
		if err := h.Repo.Update(ctx, existing); err != nil {
			return userprofile.Profile{}, err
		}
		return existing, nil
	}
	if !errors.Is(err, postgres.ErrNotFound) {
		return userprofile.Profile{}, err
	}

	id, err := uuid.NewV7()
	if err != nil {
		return userprofile.Profile{}, fmt.Errorf("syncprofile: uuid: %w", err)
	}

	handle, handleNorm, err := h.allocateHandle(ctx, in)
	if err != nil {
		return userprofile.Profile{}, err
	}

	display := strings.TrimSpace(in.Username)
	if display == "" {
		display = handle
	}
	if len(display) > 100 {
		display = display[:100]
	}

	p := userprofile.Profile{
		ID:                id,
		OIDCIssuer:        in.Issuer,
		OIDCSubject:       in.Subject,
		Handle:            handle,
		HandleNormalized:  handleNorm,
		DisplayName:       display,
		AvatarKind:        userprofile.AvatarKindNone,
		Status:            userprofile.UserStatusActive,
		ProfileVisibility: userprofile.VisibilityPublic,
		LastSeenAt:        &now,
		CreatedAt:         now,
		UpdatedAt:         now,
		Version:           1,
	}
	if err := h.Repo.Create(ctx, p); err != nil {
		return userprofile.Profile{}, err
	}
	if h.Preferences != nil {
		if err := h.Preferences.CreateDefaults(ctx, p.ID); err != nil {
			return userprofile.Profile{}, fmt.Errorf("syncprofile: preferences: %w", err)
		}
	}
	return p, nil
}

func (h *Handler) allocateHandle(ctx context.Context, in Input) (string, string, error) {
	if pref := strings.TrimSpace(in.PreferredHandle); pref != "" {
		handle, norm, ok := userprofile.NormalizeHandle(pref)
		if ok {
			exists, err := h.Repo.HandleExists(ctx, norm)
			if err != nil {
				return "", "", err
			}
			if !exists {
				return handle, norm, nil
			}
		}
	}
	base := deriveHandleBase(in.Username, in.Subject)
	for attempt := 0; attempt < 8; attempt++ {
		candidate := base
		if attempt > 0 {
			suffix, err := randomSuffix(3)
			if err != nil {
				return "", "", err
			}
			candidate = base + "-" + suffix
		}
		norm := normalizeHandle(candidate)
		exists, err := h.Repo.HandleExists(ctx, norm)
		if err != nil {
			return "", "", err
		}
		if !exists {
			return candidate, norm, nil
		}
	}
	return "", "", ErrConflict
}

func (h *Handler) now() time.Time {
	if h.Now != nil {
		return h.Now()
	}
	return time.Now().UTC()
}

func blocked(s userprofile.UserStatus) bool {
	switch s {
	case userprofile.UserStatusSuspended, userprofile.UserStatusDeactivated,
		userprofile.UserStatusDeletionPending, userprofile.UserStatusDeleted:
		return true
	default:
		return false
	}
}

func deriveHandleBase(username, subject string) string {
	raw := strings.TrimSpace(username)
	if raw == "" {
		raw = subject
	}
	var b strings.Builder
	for _, r := range strings.ToLower(raw) {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			b.WriteRune(r)
		} else if r == '-' || r == '_' {
			b.WriteRune('-')
		}
		if b.Len() >= 24 {
			break
		}
	}
	out := strings.Trim(b.String(), "-")
	if out == "" {
		out = "user"
	}
	if len(out) < 3 {
		out = out + "usr"
	}
	return out
}

func normalizeHandle(h string) string {
	return strings.ToLower(strings.TrimSpace(h))
}

func randomSuffix(nBytes int) (string, error) {
	buf := make([]byte, nBytes)
	if _, err := rand.Read(buf); err != nil {
		return "", err
	}
	return hex.EncodeToString(buf), nil
}
