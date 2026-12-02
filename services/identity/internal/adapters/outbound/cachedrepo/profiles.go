// Package cachedrepo puts the Redis cache tier in front of Identity's hot
// profile reads: by-oidc resolution (every authenticated request of five
// services), profile by id, resolve-batch (every chat page) and by-handle.
// Every profile write goes through this decorator, which evicts the user's
// keys (old and new handle) right after the write commits.
package cachedrepo

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"time"

	"github.com/devcldkai229/glitch/services/identity/internal/adapters/outbound/postgres"
	"github.com/devcldkai229/glitch/services/identity/internal/domain/userprofile"
	"github.com/devcldkai229/glitch/services/identity/internal/platform/cachex"
	"github.com/devcldkai229/glitch/services/identity/internal/ports"
	"github.com/google/uuid"
)

// ProfileTTL is long because every write evicts; it only bounds drift if an
// eviction is lost (Redis blip during a write).
const ProfileTTL = 5 * time.Minute

// BloomHandles: handles are unique and only ever added or renamed; a renamed
// handle stays "possibly present" (falls through to cache/DB, never a false 404).
var BloomHandles = cachex.BloomKey("identity-handles")

// Profiles decorates a ProfileRepository.
type Profiles struct {
	ports.ProfileRepository
	Cache *cachex.Cache
}

var _ ports.ProfileRepository = (*Profiles)(nil)

func oidcKey(issuer, subject string) string {
	sum := sha256.Sum256([]byte(issuer + "\x00" + subject))
	return "idn:oidc:" + hex.EncodeToString(sum[:16])
}
func idKey(id uuid.UUID) string  { return "idn:prof:" + id.String() }
func intKey(id uuid.UUID) string { return "idn:int:" + id.String() }
func handleKey(h string) string  { return "idn:handle:" + h }

func toCache(err error) error {
	if errors.Is(err, postgres.ErrNotFound) {
		return cachex.ErrNotFound
	}
	return err
}

func fromCache(err error) error {
	if errors.Is(err, cachex.ErrNotFound) {
		return postgres.ErrNotFound
	}
	return err
}

// FindByOIDCProjected is the by-oidc hot path.
func (p *Profiles) FindByOIDCProjected(ctx context.Context, issuer, subject string) (userprofile.Profile, error) {
	v, err := cachex.Get(ctx, p.Cache, oidcKey(issuer, subject), cachex.Options{TTL: ProfileTTL, NegativeTTL: 30 * time.Second},
		func(ctx context.Context) (userprofile.Profile, error) {
			pr, err := p.ProfileRepository.FindByOIDCProjected(ctx, issuer, subject)
			return pr, toCache(err)
		})
	return v, fromCache(err)
}

// FindByIDProjected caches one public profile.
func (p *Profiles) FindByIDProjected(ctx context.Context, id uuid.UUID) (userprofile.Profile, error) {
	v, err := cachex.Get(ctx, p.Cache, idKey(id), cachex.Options{TTL: ProfileTTL},
		func(ctx context.Context) (userprofile.Profile, error) {
			pr, err := p.ProfileRepository.FindByIDProjected(ctx, id)
			return pr, toCache(err)
		})
	return v, fromCache(err)
}

// FindByHandleNormalized: Bloom (layer 3) then negative cache (layer 2).
func (p *Profiles) FindByHandleNormalized(ctx context.Context, h string) (userprofile.Profile, error) {
	v, err := cachex.Get(ctx, p.Cache, handleKey(h), cachex.Options{TTL: ProfileTTL, Bloom: BloomHandles, BloomItem: h},
		func(ctx context.Context) (userprofile.Profile, error) {
			pr, err := p.ProfileRepository.FindByHandleNormalized(ctx, h)
			return pr, toCache(err)
		})
	return v, fromCache(err)
}

// FindByIDsInternal (resolve-batch) reads every id in one pipeline and loads
// only the misses with one query.
func (p *Profiles) FindByIDsInternal(ctx context.Context, ids []uuid.UUID) ([]userprofile.Profile, error) {
	if p.Cache == nil {
		return p.ProfileRepository.FindByIDsInternal(ctx, ids)
	}
	keys := make([]string, len(ids))
	for i, id := range ids {
		keys[i] = intKey(id)
	}
	vals, found, err := cachex.GetMany(ctx, p.Cache, keys, cachex.Options{TTL: ProfileTTL},
		func(ctx context.Context, missing []int) (map[int]userprofile.Profile, error) {
			want := make([]uuid.UUID, len(missing))
			at := make(map[uuid.UUID]int, len(missing))
			for j, i := range missing {
				want[j] = ids[i]
				at[ids[i]] = i
			}
			rows, err := p.ProfileRepository.FindByIDsInternal(ctx, want)
			if err != nil {
				return nil, err
			}
			out := make(map[int]userprofile.Profile, len(rows))
			for _, r := range rows {
				if i, ok := at[r.ID]; ok {
					out[i] = r
				}
			}
			return out, nil
		})
	if err != nil {
		return nil, err
	}
	res := make([]userprofile.Profile, 0, len(ids))
	for i, ok := range found {
		if ok {
			res = append(res, vals[i])
		}
	}
	return res, nil
}

// evict drops every key of a profile (and the previous handle if it changed).
func (p *Profiles) evict(ctx context.Context, pr userprofile.Profile, oldHandle string) {
	keys := []string{oidcKey(pr.OIDCIssuer, pr.OIDCSubject), idKey(pr.ID), intKey(pr.ID)}
	if pr.HandleNormalized != "" {
		keys = append(keys, handleKey(pr.HandleNormalized))
		p.Cache.BloomAdd(ctx, BloomHandles, pr.HandleNormalized)
	}
	if oldHandle != "" && oldHandle != pr.HandleNormalized {
		keys = append(keys, handleKey(oldHandle))
	}
	p.Cache.Evict(ctx, keys...)
}

// EvictUser drops every cached key of a user whose row changed outside this
// decorator (deletion request, cancel). The uncached read names the oidc key.
func (p *Profiles) EvictUser(ctx context.Context, id uuid.UUID) {
	if p == nil || p.Cache == nil {
		return
	}
	if pr, err := p.ProfileRepository.FindByID(ctx, id); err == nil {
		p.evict(ctx, pr, "")
	}
}

// EvictProfile drops the keys of a profile as it was before an outside
// change (erasure frees the handle, so the old handle key must go too).
func (p *Profiles) EvictProfile(ctx context.Context, before userprofile.Profile) {
	if p == nil || p.Cache == nil {
		return
	}
	p.evict(ctx, before, before.HandleNormalized)
}

func (p *Profiles) previousHandle(ctx context.Context, id uuid.UUID) string {
	if p.Cache == nil {
		return ""
	}
	old, err := p.ProfileRepository.FindByID(ctx, id)
	if err != nil {
		return ""
	}
	return old.HandleNormalized
}

// Create evicts the negative entries cached for this user's oidc pair and handle.
func (p *Profiles) Create(ctx context.Context, pr userprofile.Profile) error {
	if err := p.ProfileRepository.Create(ctx, pr); err != nil {
		return err
	}
	p.evict(ctx, pr, "")
	return nil
}

// Update evicts after the write.
func (p *Profiles) Update(ctx context.Context, pr userprofile.Profile) error {
	old := p.previousHandle(ctx, pr.ID)
	if err := p.ProfileRepository.Update(ctx, pr); err != nil {
		return err
	}
	p.evict(ctx, pr, old)
	return nil
}

// UpdateIfVersion evicts after a successful write.
func (p *Profiles) UpdateIfVersion(ctx context.Context, pr userprofile.Profile, expected int64) (bool, error) {
	old := p.previousHandle(ctx, pr.ID)
	ok, err := p.ProfileRepository.UpdateIfVersion(ctx, pr, expected)
	if err == nil && ok {
		p.evict(ctx, pr, old)
	}
	return ok, err
}

// EachHandle streams handles for the Bloom rebuild.
type HandleSource interface {
	EachHandle(ctx context.Context, yield func(string) error) error
	CountProfiles(ctx context.Context) (int64, error)
}
