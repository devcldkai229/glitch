package plan

// Scope is whether the plan applies to a user or a community.
type Scope string

const (
	ScopeUser      Scope = "USER"
	ScopeCommunity Scope = "COMMUNITY"
)

func (s Scope) Valid() bool {
	switch s {
	case ScopeUser, ScopeCommunity:
		return true
	default:
		return false
	}
}

// State is the plan catalogue lifecycle state.
type State string

const (
	StateDraft   State = "DRAFT"
	StateActive  State = "ACTIVE"
	StateRetired State = "RETIRED"
)

func (s State) Valid() bool {
	switch s {
	case StateDraft, StateActive, StateRetired:
		return true
	default:
		return false
	}
}

// BillingPeriod is the recurring charge interval.
type BillingPeriod string

const (
	BillingPeriodMonthly BillingPeriod = "MONTHLY"
	BillingPeriodYearly  BillingPeriod = "YEARLY"
)

func (p BillingPeriod) Valid() bool {
	switch p {
	case BillingPeriodMonthly, BillingPeriodYearly:
		return true
	default:
		return false
	}
}

// QuotaPeriod buckets metered usage.
type QuotaPeriod string

const (
	QuotaPeriodDay        QuotaPeriod = "DAY"
	QuotaPeriodMonth      QuotaPeriod = "MONTH"
	QuotaPeriodConcurrent QuotaPeriod = "CONCURRENT"
)

func (p QuotaPeriod) Valid() bool {
	switch p {
	case QuotaPeriodDay, QuotaPeriodMonth, QuotaPeriodConcurrent:
		return true
	default:
		return false
	}
}

// OveragePolicy controls behavior when quota is exceeded.
type OveragePolicy string

const (
	OveragePolicyReject   OveragePolicy = "REJECT"
	OveragePolicyThrottle OveragePolicy = "THROTTLE"
	OveragePolicyBill     OveragePolicy = "BILL"
)

func (p OveragePolicy) Valid() bool {
	switch p {
	case OveragePolicyReject, OveragePolicyThrottle, OveragePolicyBill:
		return true
	default:
		return false
	}
}
