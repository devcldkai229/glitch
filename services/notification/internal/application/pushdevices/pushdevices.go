// Package pushdevices registers, lists and removes the caller's phones for
// mobile push (GL-ADR-069). The actor is always the verified principal; a
// device of another user is ErrNotFound (its existence stays hidden).
package pushdevices

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/devcldkai229/glitch/services/notification/internal/application/inbox"
	"github.com/devcldkai229/glitch/services/notification/internal/domain/push"
	"github.com/devcldkai229/glitch/services/notification/internal/ports"
	"github.com/google/uuid"
)

// Use-case errors mapped to HTTP by the adapter.
var (
	ErrInvalidInput = errors.New("pushdevices: invalid input")
	ErrNotFound     = errors.New("pushdevices: not found")
	// ErrTokenInUse: the token is in active use by another account.
	ErrTokenInUse = errors.New("pushdevices: token in use")
)

// Handler holds the ports.
type Handler struct {
	Users ports.UserResolver
	Store ports.PushStore
	Now   func() time.Time
}

func (h *Handler) now() time.Time {
	if h.Now != nil {
		return h.Now().UTC()
	}
	return time.Now().UTC()
}

// RegisterInput is PUT /v1/push-devices.
type RegisterInput struct {
	inbox.Who
	Token    string
	Platform string
	Label    string
	Locale   string
}

// Register upserts the device for the caller (idempotent per token).
func (h *Handler) Register(ctx context.Context, in RegisterInput) (ports.PushDevice, error) {
	if !push.ValidToken(in.Token) || !push.ValidPlatform(in.Platform) {
		return ports.PushDevice{}, ErrInvalidInput
	}
	actor, err := inbox.Actor(ctx, h.Users, in.Issuer, in.Subject)
	if err != nil {
		return ports.PushDevice{}, err
	}
	d, err := h.Store.RegisterDevice(ctx, ports.NewPushDevice{
		ID: uuid.Must(uuid.NewV7()), UserID: actor, Platform: in.Platform, Token: in.Token,
		Label: push.CleanLabel(in.Label), Locale: push.NormalizeLocale(in.Locale),
	}, push.MaxActiveDevices, push.TakeoverAfter, h.now())
	if errors.Is(err, ports.ErrConflict) {
		return ports.PushDevice{}, ErrTokenInUse
	}
	if err != nil {
		return ports.PushDevice{}, fmt.Errorf("pushdevices: register: %w", err)
	}
	return d, nil
}

// List returns the caller's active devices (no tokens).
func (h *Handler) List(ctx context.Context, who inbox.Who) ([]ports.PushDevice, error) {
	actor, err := inbox.Actor(ctx, h.Users, who.Issuer, who.Subject)
	if err != nil {
		return nil, err
	}
	out, err := h.Store.ListDevices(ctx, actor)
	if err != nil {
		return nil, fmt.Errorf("pushdevices: list: %w", err)
	}
	return out, nil
}

// Remove deletes one of the caller's devices (sign-out on the phone).
func (h *Handler) Remove(ctx context.Context, who inbox.Who, id uuid.UUID) error {
	actor, err := inbox.Actor(ctx, h.Users, who.Issuer, who.Subject)
	if err != nil {
		return err
	}
	if err := h.Store.RemoveDevice(ctx, actor, id); err != nil {
		if errors.Is(err, ports.ErrNotFound) {
			return ErrNotFound
		}
		return fmt.Errorf("pushdevices: remove: %w", err)
	}
	return nil
}
