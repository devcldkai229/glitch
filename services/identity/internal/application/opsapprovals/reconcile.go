package opsapprovals

import (
	"context"
	"fmt"
	"time"

	"github.com/devcldkai229/glitch/services/identity/internal/domain/staff"
	"github.com/google/uuid"
)

// ExecutionLookup asks an owning service whether it executed an approval:
// GET /internal/v1/ops/audit/by-approval/{id} (ops-approvals.md, step 6).
// found=false with a nil error means the service has no such audit row.
type ExecutionLookup interface {
	Execution(ctx context.Context, approvalID uuid.UUID) (auditID uuid.UUID, found bool, err error)
}

// Stats is one reconciler pass, for the metrics.
type Stats struct {
	Expired  int
	Resolved int
	// Stuck: claims older than staff.ExecutingStale that could not be
	// resolved (no lookup for the service, or the service did not answer).
	Stuck   int
	Pending map[string]int       // domain → PENDING approvals
	Oldest  map[string]time.Time // domain → oldest PENDING approval
}

// Reconciler expires approvals and resolves claims that were never
// completed, once a minute.
type Reconciler struct {
	Service *Service
	// Lookups by service; Identity's own executions are found locally.
	Lookups map[string]ExecutionLookup
}

// RunOnce makes one pass.
func (r *Reconciler) RunOnce(ctx context.Context) (Stats, error) {
	s := r.Service
	now := s.now()
	st := Stats{Pending: map[string]int{}, Oldest: map[string]time.Time{}}
	for range 10 {
		n, err := s.Store.ExpireApprovals(ctx, now, 200)
		if err != nil {
			return st, fmt.Errorf("opsapprovals: expire: %w", err)
		}
		st.Expired += n
		if n < 200 {
			break
		}
	}
	stale, err := s.Store.StaleExecuting(ctx, now.Add(-staff.ExecutingStale), 100)
	if err != nil {
		return st, fmt.Errorf("opsapprovals: stale: %w", err)
	}
	for _, ap := range stale {
		auditID, found, ok := r.lookup(ctx, ap)
		if !ok {
			st.Stuck++
			continue
		}
		if err := s.Complete(ctx, ap.ID, ap.ExecutingService, found, auditID); err != nil {
			st.Stuck++
			continue
		}
		st.Resolved++
	}
	pending, err := s.Store.PendingByDomain(ctx)
	if err != nil {
		return st, fmt.Errorf("opsapprovals: pending: %w", err)
	}
	for _, p := range pending {
		st.Pending[p.Domain], st.Oldest[p.Domain] = p.Count, p.Oldest
	}
	return st, nil
}

// lookup asks who executed ap; ok=false when nobody can answer now.
func (r *Reconciler) lookup(ctx context.Context, ap staff.Approval) (uuid.UUID, bool, bool) {
	if ap.ExecutingService == "identity" {
		id, err := r.Service.Store.LocalExecution(ctx, ap.ID)
		if err != nil {
			return uuid.Nil, false, false
		}
		if id == nil {
			return uuid.Nil, false, true
		}
		return *id, true, true
	}
	l, ok := r.Lookups[ap.ExecutingService]
	if !ok || l == nil {
		return uuid.Nil, false, false
	}
	id, found, err := l.Execution(ctx, ap.ID)
	if err != nil {
		return uuid.Nil, false, false
	}
	return id, found, true
}
