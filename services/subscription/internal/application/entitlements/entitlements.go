// Package entitlements resolves what a subscriber may use (#13, plan §4.1).
// A materialized snapshot wins; without one (free = no row, S1) the FREE plan
// of the scope applies, read from the seeded catalogue and cached. A feature
// neither grants is denied (fail closed).
package entitlements

import (
	"context"
	"sync"
	"time"

	"github.com/devcldkai229/glitch/services/subscription/internal/application/apperrors"
	"github.com/devcldkai229/glitch/services/subscription/internal/ports"
	"github.com/google/uuid"
)

// MaxFeatures bounds one resolve call.
const MaxFeatures = 50

// FreePlanCode is the plan whose entitlements apply without a subscription.
func FreePlanCode(subscriberType string) string {
	if subscriberType == "COMMUNITY" {
		return "COMMUNITY_FREE"
	}
	return "FREE"
}

// Feature is one resolved entitlement.
type Feature struct {
	Allowed bool
	Limit   *int64 // nil = unlimited
}

// Result is the #13 response.
type Result struct {
	Features      map[string]Feature
	PolicyVersion int64
	Source        string // SNAPSHOT | FREE_DEFAULT | MIXED
}

// Catalog loads plans by code.
type Catalog interface {
	PlanByCode(ctx context.Context, code string) (ports.CatalogPlan, error)
}

// Resolver resolves entitlements.
type Resolver struct {
	Store    ports.EntitlementStore
	Catalog  Catalog
	CacheTTL time.Duration // FREE plan cache; 60s when zero
	Now      func() time.Time

	mu   sync.Mutex
	free map[string]cachedPlan
}

type cachedPlan struct {
	plan    ports.CatalogPlan
	expires time.Time
}

func (r *Resolver) now() time.Time {
	if r.Now != nil {
		return r.Now().UTC()
	}
	return time.Now().UTC()
}

func (r *Resolver) freePlan(ctx context.Context, subscriberType string) (ports.CatalogPlan, error) {
	code := FreePlanCode(subscriberType)
	ttl := r.CacheTTL
	if ttl <= 0 {
		ttl = time.Minute
	}
	now := r.now()
	r.mu.Lock()
	if c, ok := r.free[code]; ok && now.Before(c.expires) {
		r.mu.Unlock()
		return c.plan, nil
	}
	r.mu.Unlock()
	p, err := r.Catalog.PlanByCode(ctx, code)
	if err != nil {
		return ports.CatalogPlan{}, err
	}
	r.mu.Lock()
	if r.free == nil {
		r.free = map[string]cachedPlan{}
	}
	r.free[code] = cachedPlan{plan: p, expires: now.Add(ttl)}
	r.mu.Unlock()
	return p, nil
}

// Resolve returns every requested feature (de-duplicated).
func (r *Resolver) Resolve(ctx context.Context, subscriberType string, subscriberID uuid.UUID, features []string) (Result, error) {
	if (subscriberType != "USER" && subscriberType != "COMMUNITY") || subscriberID == uuid.Nil ||
		len(features) == 0 || len(features) > MaxFeatures {
		return Result{}, apperrors.ErrInvalidInput
	}
	uniq := make([]string, 0, len(features))
	seen := map[string]bool{}
	for _, f := range features {
		if f == "" || len(f) > 100 {
			return Result{}, apperrors.ErrInvalidInput
		}
		if !seen[f] {
			seen[f] = true
			uniq = append(uniq, f)
		}
	}
	snaps, err := r.Store.Snapshots(ctx, subscriberType, subscriberID, uniq, r.now())
	if err != nil {
		return Result{}, err
	}
	out := Result{Features: make(map[string]Feature, len(uniq))}
	for _, s := range snaps {
		out.Features[s.FeatureKey] = Feature{Allowed: s.Allowed, Limit: s.HardLimit}
		if s.PolicyVersion > out.PolicyVersion {
			out.PolicyVersion = s.PolicyVersion
		}
	}
	switch {
	case len(snaps) == len(uniq):
		out.Source = "SNAPSHOT"
		return out, nil
	case len(snaps) == 0:
		out.Source = "FREE_DEFAULT"
	default:
		out.Source = "MIXED"
	}
	free, err := r.freePlan(ctx, subscriberType)
	if err != nil {
		return Result{}, apperrors.ErrUnavailable
	}
	byKey := make(map[string]ports.PlanEntitlement, len(free.Entitlements))
	for _, e := range free.Entitlements {
		byKey[e.FeatureKey] = e
	}
	zero := int64(0)
	for _, f := range uniq {
		if _, ok := out.Features[f]; ok {
			continue
		}
		if e, ok := byKey[f]; ok {
			out.Features[f] = Feature{Allowed: e.Enabled, Limit: e.QuotaLimit}
		} else {
			out.Features[f] = Feature{Allowed: false, Limit: &zero}
		}
	}
	return out, nil
}
