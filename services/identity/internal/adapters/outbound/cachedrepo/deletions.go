package cachedrepo

import (
	"context"
	"time"

	"github.com/devcldkai229/glitch/services/identity/internal/domain/accountdeletion"
	"github.com/devcldkai229/glitch/services/identity/internal/ports"
	"github.com/google/uuid"
)

// Deletions decorates the deletion repository. CreateOrGet flips the profile
// to DELETION_PENDING inside its own transaction, outside Profiles, so it
// evicts the user's profile keys here; otherwise by-oidc callers in five
// services would keep seeing ACTIVE for up to ProfileTTL.
type Deletions struct {
	ports.DeletionRequestRepository
	Profiles *Profiles
}

var _ ports.DeletionRequestRepository = (*Deletions)(nil)

// CreateOrGet evicts after the commit, also on the idempotent replay path
// (a replay after a lost eviction repairs the cache).
func (d *Deletions) CreateOrGet(ctx context.Context, req accountdeletion.Request, event *ports.DeletionRequestedPayload) (accountdeletion.Request, bool, error) {
	out, created, err := d.DeletionRequestRepository.CreateOrGet(ctx, req, event)
	if err != nil || d.Profiles == nil || d.Profiles.Cache == nil {
		return out, created, err
	}
	d.Profiles.EvictUser(ctx, req.UserID)
	return out, created, err
}

// Cancel restores the profile to ACTIVE outside Profiles, so it evicts too.
func (d *Deletions) Cancel(ctx context.Context, userID uuid.UUID, now time.Time) (accountdeletion.Request, error) {
	out, err := d.DeletionRequestRepository.Cancel(ctx, userID, now)
	if err == nil {
		d.Profiles.EvictUser(ctx, userID)
	}
	return out, err
}
