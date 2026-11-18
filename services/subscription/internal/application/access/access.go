// Package access decides who may read or change a subscriber's billing:
// a USER subscriber is only the caller themself; a COMMUNITY subscriber needs
// MANAGE_COMMUNITY to read and ownership to change paid state (Community #65).
// Denials look like "not found" so subscriber ids cannot be probed.
package access

import (
	"context"
	"errors"

	"github.com/devcldkai229/glitch/services/subscription/internal/adapters/outbound/identityclient"
	"github.com/devcldkai229/glitch/services/subscription/internal/application/apperrors"
	"github.com/devcldkai229/glitch/services/subscription/internal/ports"
	"github.com/google/uuid"
)

// Mode is the kind of access asked for.
type Mode int

const (
	// Read: view billing, invoices, usage, transitions.
	Read Mode = iota
	// Manage: subscribe, change plan, cancel, resume.
	Manage
)

// Actor resolves the verified principal to an ACTIVE Identity user id.
func Actor(ctx context.Context, users ports.UserResolver, issuer, subject string) (uuid.UUID, error) {
	id, _, err := users.Resolve(ctx, issuer, subject)
	switch {
	case err == nil:
		return id, nil
	case errors.Is(err, identityclient.ErrNotFound), errors.Is(err, identityclient.ErrInactive):
		return uuid.Nil, apperrors.ErrInactive
	case errors.Is(err, identityclient.ErrUnavailable):
		return uuid.Nil, apperrors.ErrUnavailable
	default:
		return uuid.Nil, err
	}
}

// Subscriber checks the actor against a subscriber.
func Subscriber(ctx context.Context, community ports.CommunityAuthz, actor uuid.UUID, subscriberType string, subscriberID uuid.UUID, mode Mode) error {
	switch subscriberType {
	case "USER":
		if subscriberID != actor {
			return apperrors.ErrNotFound
		}
		return nil
	case "COMMUNITY":
		d, err := community.CommunityCheck(ctx, actor, subscriberID, []string{"MANAGE_COMMUNITY"})
		if err != nil {
			return apperrors.ErrUnavailable // fail closed
		}
		if !d.Allowed {
			return apperrors.ErrNotFound
		}
		if mode == Manage && !d.IsOwner {
			return apperrors.ErrForbidden // a moderator sees billing but cannot pay or cancel
		}
		return nil
	default:
		return apperrors.ErrInvalidInput
	}
}
