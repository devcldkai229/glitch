package cachedrepo

import (
	"context"

	"github.com/devcldkai229/glitch/services/identity/internal/domain/accountdeletion"
	"github.com/devcldkai229/glitch/services/identity/internal/ports"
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
	// Uncached read: the oidc pair is needed to name the by-oidc key.
	if pr, ferr := d.Profiles.ProfileRepository.FindByID(ctx, req.UserID); ferr == nil {
		d.Profiles.evict(ctx, pr, "")
	}
	return out, created, err
}
