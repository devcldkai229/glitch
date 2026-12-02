// Package access holds the actor/channel checks every Messaging use case runs
// first: resolve the verified principal to a user id, then ask Community.
package access

import (
	"context"
	"errors"

	"github.com/devcldkai229/glitch/services/messaging/internal/adapters/outbound/communityclient"
	"github.com/devcldkai229/glitch/services/messaging/internal/adapters/outbound/identityclient"
	"github.com/devcldkai229/glitch/services/messaging/internal/application/apperrors"
	"github.com/devcldkai229/glitch/services/messaging/internal/ports"
	"github.com/google/uuid"
)

// Actor resolves (issuer, subject) to an ACTIVE Identity user id.
func Actor(ctx context.Context, users ports.UserResolver, issuer, subject string) (uuid.UUID, error) {
	id, _, err := users.Resolve(ctx, issuer, subject)
	if err != nil {
		return uuid.Nil, MapResolveErr(err)
	}
	return id, nil
}

// Channel requires need on a channel. A denial is ErrNotFound so a channel the
// caller cannot see is indistinguishable from one that does not exist.
func Channel(ctx context.Context, authz ports.AuthzChecker, userID, channelID uuid.UUID, need ...string) (ports.AuthzResult, error) {
	az, err := authz.Check(ctx, userID, channelID, need)
	if err != nil {
		return ports.AuthzResult{}, MapAuthzErr(err)
	}
	if az.DenyReason != "" {
		return ports.AuthzResult{}, &apperrors.DMDeniedError{Reason: az.DenyReason}
	}
	if !az.Allowed || !az.Scoped() {
		return ports.AuthzResult{}, apperrors.ErrNotFound
	}
	return az, nil
}

// MapResolveErr maps Identity client errors to application errors.
func MapResolveErr(err error) error {
	switch {
	case errors.Is(err, identityclient.ErrNotFound), errors.Is(err, identityclient.ErrInactive):
		return apperrors.ErrInactive
	case errors.Is(err, identityclient.ErrUnavailable):
		return apperrors.ErrUnavailable
	default:
		return err
	}
}

// MapAuthzErr maps Community client errors to application errors (fail closed).
func MapAuthzErr(err error) error {
	if errors.Is(err, communityclient.ErrUnavailable) {
		return apperrors.ErrUnavailable
	}
	return err
}
