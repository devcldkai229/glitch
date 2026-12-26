// Package managesessions is the write side of application session audits
// (SESSIONS.md): register at sign-in, touch (+ revoked check) from the BFF,
// revoke one device, sign out everywhere else, and sign out this session.
// The session hash is SHA-256 of an opaque id the BFF mints; Identity never
// sees the id itself or any access token.
package managesessions

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/devcldkai229/glitch/services/identity/internal/adapters/outbound/postgres"
	"github.com/devcldkai229/glitch/services/identity/internal/domain/userprofile"
	"github.com/devcldkai229/glitch/services/identity/internal/ports"
	"github.com/google/uuid"
)

var (
	ErrInvalidInput = errors.New("managesessions: invalid input")
	ErrNotFound     = errors.New("managesessions: not found")
	ErrForbidden    = errors.New("managesessions: forbidden")
)

// TouchEvery bounds last_active_at writes per session.
const TouchEvery = 5 * time.Minute

// Principal is the verified caller and the hash of its current app session.
// Family is the access token's "sid" claim (refresh-token family), if any.
type Principal struct {
	Issuer, Subject string
	Hash            []byte // 32 bytes
	Family          string
}

// family parses the sid claim; nil when absent or not a UUID.
func (p Principal) family() *uuid.UUID {
	id, err := uuid.Parse(p.Family)
	if err != nil || id == uuid.Nil {
		return nil
	}
	return &id
}

// account is the local auth account (subject = account id for tokens Identity issues).
func (p Principal) account() *uuid.UUID {
	id, err := uuid.Parse(p.Subject)
	if err != nil || id == uuid.Nil {
		return nil
	}
	return &id
}

// Handler implements the session commands.
type Handler struct {
	Profiles ports.ProfileRepository
	Sessions ports.SessionAuditRepository
	Now      func() time.Time
}

func (h *Handler) now() time.Time {
	if h.Now != nil {
		return h.Now().UTC()
	}
	return time.Now().UTC()
}

func (h *Handler) caller(ctx context.Context, p Principal, needHash bool) (userprofile.Profile, error) {
	if p.Issuer == "" || p.Subject == "" || (needHash && len(p.Hash) != 32) {
		return userprofile.Profile{}, ErrInvalidInput
	}
	prof, err := h.Profiles.FindByOIDCProjected(ctx, p.Issuer, p.Subject)
	if errors.Is(err, postgres.ErrNotFound) {
		return userprofile.Profile{}, ErrNotFound
	}
	return prof, err
}

// usable: ACTIVE, or DELETION_PENDING (the user may still sign in to cancel).
func usable(s userprofile.UserStatus) bool {
	return s == userprofile.UserStatusActive || s == userprofile.UserStatusDeletionPending
}

// Register records a new sign-in (idempotent on the hash).
func (h *Handler) Register(ctx context.Context, p Principal, deviceLabel string) error {
	prof, err := h.caller(ctx, p, true)
	if err != nil {
		return err
	}
	if !usable(prof.Status) {
		return ErrForbidden
	}
	var label *string
	if d := strings.TrimSpace(deviceLabel); d != "" {
		if len([]rune(d)) > 80 {
			d = string([]rune(d)[:80])
		}
		label = &d
	}
	return h.Sessions.RegisterSession(ctx, prof.ID, p.Hash, p.family(), label, h.now())
}

// Touch says whether this session must end (revoked, or the account can no
// longer sign in) and refreshes its activity time.
func (h *Handler) Touch(ctx context.Context, p Principal) (revoked bool, err error) {
	prof, err := h.caller(ctx, p, true)
	if errors.Is(err, ErrNotFound) {
		return true, nil
	}
	if err != nil {
		return false, err
	}
	if !usable(prof.Status) {
		return true, nil
	}
	revoked, _, err = h.Sessions.TouchSession(ctx, prof.ID, p.Hash, h.now(), TouchEvery)
	return revoked, err
}

// Revoke signs one of the caller's devices out (404 for other users' ids).
func (h *Handler) Revoke(ctx context.Context, p Principal, id uuid.UUID) error {
	prof, err := h.caller(ctx, p, false)
	if err != nil {
		return err
	}
	if id == uuid.Nil {
		return ErrInvalidInput
	}
	ok, err := h.Sessions.RevokeSession(ctx, prof.ID, id, "revoked_by_user", h.now())
	if err != nil {
		return err
	}
	if !ok {
		return ErrNotFound
	}
	return nil
}

// RevokeOthers signs out every other device and ends their refresh tokens;
// returns how many device sessions were revoked.
func (h *Handler) RevokeOthers(ctx context.Context, p Principal) (int64, error) {
	prof, err := h.caller(ctx, p, true)
	if err != nil {
		return 0, err
	}
	return h.Sessions.RevokeOtherSessions(ctx, prof.ID, p.Hash, p.account(), p.family(), h.now())
}

// SignOut ends the current session (logout).
func (h *Handler) SignOut(ctx context.Context, p Principal) error {
	prof, err := h.caller(ctx, p, true)
	if err != nil {
		return err
	}
	return h.Sessions.RevokeSessionByHash(ctx, prof.ID, p.Hash, "signed_out", h.now())
}

// CurrentID is the row of the caller's session (uuid.Nil when unknown).
func (h *Handler) CurrentID(ctx context.Context, p Principal) uuid.UUID {
	prof, err := h.caller(ctx, p, true)
	if err != nil {
		return uuid.Nil
	}
	id, _ := h.Sessions.CurrentSessionID(ctx, prof.ID, p.Hash)
	return id
}
