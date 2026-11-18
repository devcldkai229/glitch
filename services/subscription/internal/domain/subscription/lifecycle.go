package subscription

import (
	"errors"
	"time"
)

// Lifecycle policy (subscription-api-plan §3.3, §4.2). Placeholder durations
// until product decides (D-S1); grace keeps entitlements while dunning (FR-101).
const (
	// DunningPeriod: PAST_DUE lasts this long before GRACE.
	DunningPeriod = 3 * 24 * time.Hour
	// GracePeriod: GRACE lasts this long before EXPIRED.
	GracePeriod = 7 * 24 * time.Hour
	// InvoiceDue: an issued invoice is due this long after issue.
	InvoiceDue = 3 * 24 * time.Hour
)

// EntitlementDeadline is the latest instant snapshots of a period ending at
// periodEnd may stay valid: the period, dunning and grace. Snapshots carry it
// so entitlements lapse on time even when the lifecycle worker is down.
func EntitlementDeadline(periodEnd time.Time) time.Time {
	return periodEnd.Add(DunningPeriod + GracePeriod)
}

// ErrNoChange means the state does not need (or allow) a transition now.
var ErrNoChange = errors.New("subscription: no transition due")

// Current reports whether a status holds the subscriber's single current
// subscription (uq_subscriptions_current) and grants entitlements.
func (s Status) Current() bool {
	switch s {
	case StatusTrialing, StatusActive, StatusPastDue, StatusGrace:
		return true
	}
	return false
}

// PeriodEnd returns the end of a billing period that starts at start.
func PeriodEnd(start time.Time, monthly bool) time.Time {
	if monthly {
		return start.AddDate(0, 1, 0)
	}
	return start.AddDate(1, 0, 0)
}

// Step is a lifecycle decision: the target state and what else must happen in
// the same transaction. The repository applies it; this package only decides.
type Step struct {
	To    Status
	Cause TransitionCause
	// NewPeriodStart starts a new billing period at that instant.
	NewPeriodStart *time.Time
	// IssueInvoice bills the (new) period at the plan price.
	IssueInvoice bool
	// ApplyScheduledPlan switches to the scheduled (downgrade) plan version.
	ApplyScheduledPlan bool
	// GraceUntil is set when entering GRACE.
	GraceUntil *time.Time
	// NextTransitionAt is recomputed for the target state (nil = none).
	NextTransitionAt *time.Time
	// EndsEntitlements: CANCELED/EXPIRED drop to the FREE default.
	EndsEntitlements bool
}

func ptr(t time.Time) *time.Time { return &t }

// Due decides the scheduled transition of s at now (worker, SX-5).
// hasOpenInvoice is true when the subscription still owes an ISSUED invoice.
func Due(s Subscription, monthly, hasOpenInvoice bool, now time.Time) (Step, error) {
	switch s.Status {
	case StatusTrialing:
		if s.TrialEnd == nil || now.Before(*s.TrialEnd) {
			return Step{}, ErrNoChange
		}
		if s.CancelAtPeriodEnd {
			// Canceled during the trial: it ends with the trial, nothing is billed.
			return Step{To: StatusCanceled, Cause: TransitionCauseCancel, EndsEntitlements: true}, nil
		}
		start := *s.TrialEnd
		end := PeriodEnd(start, monthly)
		step := Step{To: StatusActive, Cause: TransitionCauseTrialEnd, NewPeriodStart: &start,
			IssueInvoice: true, NextTransitionAt: ptr(end)}
		if s.ScheduledPlanVersionID != nil {
			// Downgraded during the trial: the first billed period is the lower plan.
			step.ApplyScheduledPlan = true
		}
		return step, nil
	case StatusActive:
		if now.Before(s.CurrentPeriodEnd) {
			return Step{}, ErrNoChange
		}
		if s.CancelAtPeriodEnd {
			return Step{To: StatusCanceled, Cause: TransitionCauseCancel, EndsEntitlements: true}, nil
		}
		if hasOpenInvoice {
			// The period ended unpaid: no new invoice on top of the debt.
			return Step{To: StatusPastDue, Cause: TransitionCauseDunning, NextTransitionAt: ptr(now.Add(DunningPeriod))}, nil
		}
		start := s.CurrentPeriodEnd
		end := PeriodEnd(start, monthly)
		step := Step{To: StatusActive, Cause: TransitionCauseRenewal, NewPeriodStart: &start,
			IssueInvoice: true, NextTransitionAt: ptr(end)}
		if s.ScheduledPlanVersionID != nil {
			step.Cause, step.ApplyScheduledPlan = TransitionCauseDowngrade, true
		}
		return step, nil
	case StatusPastDue:
		if s.NextTransitionAt == nil || now.Before(*s.NextTransitionAt) {
			return Step{}, ErrNoChange
		}
		until := now.Add(GracePeriod)
		return Step{To: StatusGrace, Cause: TransitionCauseDunning, GraceUntil: &until, NextTransitionAt: &until}, nil
	case StatusGrace:
		if s.GraceUntil == nil || now.Before(*s.GraceUntil) {
			return Step{}, ErrNoChange
		}
		return Step{To: StatusExpired, Cause: TransitionCauseExpiry, EndsEntitlements: true}, nil
	}
	return Step{}, ErrNoChange
}

// PaymentSucceeded decides what a paid open invoice does to s.
func PaymentSucceeded(s Subscription, monthly bool, now time.Time) (Step, error) {
	switch s.Status {
	case StatusPastDue, StatusGrace:
		if now.Before(s.CurrentPeriodEnd) {
			// Paid within the period it billed: back to normal until the period ends.
			return Step{To: StatusActive, Cause: TransitionCausePayment, NextTransitionAt: ptr(s.CurrentPeriodEnd)}, nil
		}
		// The billed period is over: start the next one now and bill it.
		end := PeriodEnd(now, monthly)
		return Step{To: StatusActive, Cause: TransitionCausePayment, NewPeriodStart: &now,
			IssueInvoice: true, NextTransitionAt: ptr(end)}, nil
	}
	return Step{}, ErrNoChange // ACTIVE/TRIALING: invoice is marked paid, no transition
}

// PaymentFailed decides what a failed payment of the open invoice does to s.
func PaymentFailed(s Subscription, now time.Time) (Step, error) {
	if s.Status != StatusActive {
		return Step{}, ErrNoChange // already dunning, or not billable
	}
	return Step{To: StatusPastDue, Cause: TransitionCauseDunning, NextTransitionAt: ptr(now.Add(DunningPeriod))}, nil
}

// Prorate returns the charge for moving from oldPrice to newPrice with the
// given time left in a period: difference × remaining / period, rounded down
// (D-S5, simulated billing). Never negative.
func Prorate(oldPrice, newPrice int64, periodStart, periodEnd, now time.Time) int64 {
	total := periodEnd.Sub(periodStart)
	left := periodEnd.Sub(now)
	if total <= 0 || left <= 0 || newPrice <= oldPrice {
		return 0
	}
	if left > total {
		left = total
	}
	return (newPrice - oldPrice) * int64(left/time.Second) / int64(total/time.Second)
}
