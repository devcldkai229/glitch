// Package cachedstore caches Subscription's hot reads in the Redis cache
// tier: the plan catalogue (#1) and entitlement snapshots (#13, called by
// every metered feature check). Snapshot keys embed a per-subscriber epoch
// that the outbox relay bumps on entitlement.changed / subscription.changed
// before publishing, so a consumer reacting to the event reads fresh data.
// Paid writes never read through this cache (manage/billing use the store).
package cachedstore

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/devcldkai229/glitch/services/subscription/internal/platform/cachex"
	"github.com/devcldkai229/glitch/services/subscription/internal/ports"
	"github.com/google/uuid"
)

// TTLs: entitlement display 10–30s (GLITCH_01 §cache); catalogue 5 min
// (it only changes through migrations, matching the public max-age=300).
const (
	EntitlementTTL = 30 * time.Second
	PlansTTL       = 5 * time.Minute
)

// EpochKey is bumped by the relay when the subscriber's entitlements change.
func EpochKey(subscriberType string, id uuid.UUID) string {
	return "s:{" + subscriberType + ":" + id.String() + "}:ep"
}

// Entitlements decorates the #13 snapshot store.
type Entitlements struct {
	ports.EntitlementStore
	Cache *cachex.Cache
}

// Snapshots caches the subscriber's snapshots for this feature set and
// re-applies expiry at read time (a cached row past expires_at is dropped).
func (e *Entitlements) Snapshots(ctx context.Context, subscriberType string, subscriberID uuid.UUID, features []string, now time.Time) ([]ports.Snapshot, error) {
	if e.Cache == nil {
		return e.EntitlementStore.Snapshots(ctx, subscriberType, subscriberID, features, now)
	}
	sorted := append([]string(nil), features...)
	sort.Strings(sorted)
	sum := sha256.Sum256([]byte(strings.Join(sorted, ",")))
	ep, verr := e.Cache.Version(ctx, EpochKey(subscriberType, subscriberID))
	key := fmt.Sprintf("s:{%s:%s}:e%d:ent:%s", subscriberType, subscriberID, ep, hex.EncodeToString(sum[:12]))
	snaps, err := cachex.Get(ctx, e.Cache, key, cachex.Options{Bypass: verr != nil, TTL: EntitlementTTL, NegativeTTL: -1},
		func(ctx context.Context) ([]ports.Snapshot, error) {
			return e.EntitlementStore.Snapshots(ctx, subscriberType, subscriberID, features, now)
		})
	if err != nil {
		return nil, err
	}
	out := snaps[:0:0]
	for _, s := range snaps {
		if s.ExpiresAt == nil || s.ExpiresAt.After(now) {
			out = append(out, s)
		}
	}
	return out, nil
}

// Catalog decorates the subscription store's catalogue reads.
type Catalog struct {
	ports.SubscriptionStore
	Cache *cachex.Cache
}

// ListPlans caches the catalogue per scope.
func (c *Catalog) ListPlans(ctx context.Context, scope string) ([]ports.CatalogPlan, error) {
	return cachex.Get(ctx, c.Cache, "s:plans:"+scope, cachex.Options{TTL: PlansTTL, NegativeTTL: -1},
		func(ctx context.Context) ([]ports.CatalogPlan, error) {
			return c.SubscriptionStore.ListPlans(ctx, scope)
		})
}

// Invalidate is called by the outbox relay before publishing; an error makes
// the relay retry the event instead of publishing it.
func Invalidate(ctx context.Context, c *cachex.Cache, eventType, subscriberType string, subscriberID uuid.UUID) error {
	if c == nil || subscriberID == uuid.Nil || subscriberType == "" {
		return nil
	}
	if eventType == "entitlement.changed" || eventType == "subscription.changed" {
		return c.Bump(ctx, EpochKey(subscriberType, subscriberID))
	}
	return nil
}
