package listsessions

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"time"

	"github.com/devcldkai229/glitch/services/identity/internal/adapters/outbound/postgres"
	"github.com/devcldkai229/glitch/services/identity/internal/domain/session"
	"github.com/devcldkai229/glitch/services/identity/internal/domain/userprofile"
	"github.com/devcldkai229/glitch/services/identity/internal/ports"
	"github.com/google/uuid"
)

var (
	ErrNotFound     = errors.New("listsessions: not found")
	ErrForbidden    = errors.New("listsessions: forbidden")
	ErrInvalidInput = errors.New("listsessions: invalid input")
)

const (
	defaultLimit = 20
	maxLimit     = 50
)

// SessionStatus is a privacy-safe display status derived from audit columns only.
type SessionStatus string

const (
	SessionStatusActive  SessionStatus = "active"
	SessionStatusRevoked SessionStatus = "revoked"
)

// Input lists the caller's application session audits.
type Input struct {
	Issuer  string
	Subject string
	Limit   int
	Cursor  string
	// CurrentID is the caller's own session row (uuid.Nil when unknown).
	CurrentID uuid.UUID
}

// Item is one safe session row for the API response.
type Item struct {
	ID               uuid.UUID
	DeviceLabel      *string
	StartedAt        time.Time
	LastActiveAt     *time.Time
	RevokedAt        *time.Time
	RevocationReason *string
	SessionStatus    SessionStatus
	CurrentSession   bool
}

// Result is a page of sessions.
type Result struct {
	Items      []Item
	NextCursor string
}

type cursorPayload struct {
	StartedAt time.Time `json:"started_at"`
	ID        uuid.UUID `json:"id"`
}

// Handler lists session audits for the authenticated principal.
type Handler struct {
	Profiles ports.ProfileRepository
	Sessions ports.SessionAuditRepository
}

// Handle returns session audits owned by the caller (empty when none recorded).
func (h *Handler) Handle(ctx context.Context, in Input) (Result, error) {
	if in.Issuer == "" || in.Subject == "" {
		return Result{}, ErrInvalidInput
	}
	limit := in.Limit
	if limit <= 0 {
		limit = defaultLimit
	}
	if limit > maxLimit {
		return Result{}, ErrInvalidInput
	}

	caller, err := h.Profiles.FindByOIDCProjected(ctx, in.Issuer, in.Subject)
	if err != nil {
		if errors.Is(err, postgres.ErrNotFound) {
			return Result{}, ErrNotFound
		}
		return Result{}, err
	}
	if caller.Status != userprofile.UserStatusActive {
		return Result{}, ErrForbidden
	}

	var cursor *ports.SessionListCursor
	if in.Cursor != "" {
		raw, err := base64.RawURLEncoding.DecodeString(in.Cursor)
		if err != nil {
			return Result{}, ErrInvalidInput
		}
		var c cursorPayload
		if err := json.Unmarshal(raw, &c); err != nil || c.ID == uuid.Nil || c.StartedAt.IsZero() {
			return Result{}, ErrInvalidInput
		}
		cursor = &ports.SessionListCursor{StartedAt: c.StartedAt.UTC(), ID: c.ID}
	}

	rows, err := h.Sessions.ListByUser(ctx, caller.ID, cursor, limit)
	if err != nil {
		return Result{}, err
	}

	items := make([]Item, 0, len(rows))
	for _, a := range rows {
		it := toItem(a)
		it.CurrentSession = in.CurrentID != uuid.Nil && a.ID == in.CurrentID
		items = append(items, it)
	}

	var next string
	if len(rows) == limit {
		last := rows[len(rows)-1]
		raw, err := json.Marshal(cursorPayload{StartedAt: last.StartedAt.UTC(), ID: last.ID})
		if err != nil {
			return Result{}, err
		}
		next = base64.RawURLEncoding.EncodeToString(raw)
	}
	return Result{Items: items, NextCursor: next}, nil
}

func toItem(a session.Audit) Item {
	status := SessionStatusActive
	if a.RevokedAt != nil {
		status = SessionStatusRevoked
	}
	return Item{
		ID:               a.ID,
		DeviceLabel:      a.DeviceLabel,
		StartedAt:        a.StartedAt,
		LastActiveAt:     a.LastActiveAt,
		RevokedAt:        a.RevokedAt,
		RevocationReason: a.RevocationReason,
		SessionStatus:    status,
		// No trusted app session identifier exists end-to-end yet.
		CurrentSession: false,
	}
}
