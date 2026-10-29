package lifecycle

import (
	"context"
	"errors"
	"time"

	"github.com/devcldkai229/glitch/services/community/internal/adapters/outbound/identityclient"
	"github.com/devcldkai229/glitch/services/community/internal/adapters/outbound/postgres"
	"github.com/devcldkai229/glitch/services/community/internal/application/apperrors"
	"github.com/devcldkai229/glitch/services/community/internal/ports"
	"github.com/google/uuid"
)

// Run resolves the actor, checks ownership, then applies a lifecycle transition.
func Run(
	ctx context.Context,
	users ports.UserResolver,
	repo ports.CommunityRepository,
	issuer, subject string,
	communityID uuid.UUID,
	expectedVersion int64,
	action ports.LifecycleAction,
) (ports.CommunityHeader, error) {
	userID, _, err := users.Resolve(ctx, issuer, subject)
	if err != nil {
		return ports.CommunityHeader{}, mapResolveErr(err)
	}
	if communityID == uuid.Nil || expectedVersion < 1 {
		return ports.CommunityHeader{}, apperrors.ErrInvalidInput
	}
	header, err := repo.GetHeaderByID(ctx, communityID)
	if err != nil {
		if errors.Is(err, postgres.ErrNotFound) {
			return ports.CommunityHeader{}, apperrors.ErrNotFound
		}
		return ports.CommunityHeader{}, err
	}
	if header.OwnerUserID != userID {
		return ports.CommunityHeader{}, apperrors.ErrForbidden
	}
	out, err := repo.TransitionLifecycle(ctx, ports.LifecycleInput{
		ID: communityID, ExpectedVersion: expectedVersion, Action: action,
		ActorUserID: userID, AuditID: uuid.Must(uuid.NewV7()), OutboxID: uuid.Must(uuid.NewV7()),
		Now: time.Now().UTC(),
	})
	if err != nil {
		return ports.CommunityHeader{}, mapLifecycleErr(err)
	}
	return out, nil
}

func mapLifecycleErr(err error) error {
	switch {
	case errors.Is(err, postgres.ErrVersionConflict):
		return apperrors.ErrVersionConflict
	case errors.Is(err, postgres.ErrInvalidState):
		return apperrors.ErrInvalidState
	case errors.Is(err, postgres.ErrNotFound):
		return apperrors.ErrNotFound
	default:
		return err
	}
}

func mapResolveErr(err error) error {
	switch {
	case errors.Is(err, identityclient.ErrNotFound), errors.Is(err, identityclient.ErrInactive):
		return apperrors.ErrInactive
	case errors.Is(err, identityclient.ErrUnavailable):
		return apperrors.ErrUnavailable
	default:
		return err
	}
}
