// Package transition turns a domain lifecycle Step into the SubChange the
// store applies, so the API, the lifecycle worker and payment events build
// changes the same way (period math, invoice drafts, snapshot directives).
package transition

import (
	"fmt"
	"time"

	"github.com/devcldkai229/glitch/services/subscription/internal/domain/subscription"
	"github.com/devcldkai229/glitch/services/subscription/internal/ports"
	"github.com/google/uuid"
)

// PlanInvoice drafts an invoice billing one period of plan.
func PlanInvoice(plan ports.CatalogPlan, start, end time.Time) *ports.InvoiceDraft {
	period := "monthly"
	if !plan.Monthly() {
		period = "yearly"
	}
	return &ports.InvoiceDraft{
		PeriodStart: start, PeriodEnd: end, Currency: plan.Currency,
		Lines: []ports.InvoiceLine{{
			Description: fmt.Sprintf("%s — %s subscription", plan.Name, period),
			Quantity:    "1", UnitPriceMinor: plan.PriceMinor, AmountMinor: plan.PriceMinor,
		}},
	}
}

// FromStep builds the change for step on st at now.
func FromStep(st ports.SubState, step subscription.Step, now time.Time) ports.SubChange {
	ch := ports.SubChange{Status: step.To, Cause: step.Cause, EventID: uuid.Must(uuid.NewV7()), Now: now}
	plan := st.Plan
	if step.ApplyScheduledPlan && st.ScheduledPlan != nil {
		plan = *st.ScheduledPlan
		ch.PlanVersionID = &plan.VersionID
		ch.ClearScheduled = true
		ch.Snapshot = ports.SnapshotRebuild
	}
	if step.NewPeriodStart != nil {
		start := *step.NewPeriodStart
		end := subscription.PeriodEnd(start, plan.Monthly())
		ch.PeriodStart, ch.PeriodEnd = &start, &end
		if step.IssueInvoice && plan.PriceMinor > 0 {
			ch.IssueInvoice = PlanInvoice(plan, start, end)
		}
	}
	if step.NextTransitionAt != nil {
		ch.NextTransitionAt = step.NextTransitionAt
	} else {
		ch.ClearNextTransition = true
	}
	switch {
	case step.EndsEntitlements:
		ch.Snapshot = ports.SnapshotClear
		ch.VoidOpenInvoice = true
		if step.To == subscription.StatusCanceled {
			ch.CanceledAt = &now
		}
	case step.To == subscription.StatusGrace:
		// Entitlements end at grace_until even if the worker is late (F-038).
		ch.GraceUntil = step.GraceUntil
		ch.Snapshot = ports.SnapshotRebuild
		ch.SnapshotExpiresAt = step.GraceUntil
	case step.To == subscription.StatusActive && st.Sub.Status == subscription.StatusGrace:
		ch.ClearGrace = true
		ch.Snapshot = ports.SnapshotRebuild // lift the grace expiry
	}
	return ch
}
