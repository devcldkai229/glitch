package billing

// SubscriberType identifies the invoice subject.
type SubscriberType string

const (
	SubscriberTypeUser      SubscriberType = "USER"
	SubscriberTypeCommunity SubscriberType = "COMMUNITY"
)

func (t SubscriberType) Valid() bool {
	switch t {
	case SubscriberTypeUser, SubscriberTypeCommunity:
		return true
	default:
		return false
	}
}

// InvoiceStatus is the simulated invoice lifecycle.
type InvoiceStatus string

const (
	InvoiceStatusDraft  InvoiceStatus = "DRAFT"
	InvoiceStatusIssued InvoiceStatus = "ISSUED"
	InvoiceStatusPaid   InvoiceStatus = "PAID"
	InvoiceStatusVoid   InvoiceStatus = "VOID"
)

func (s InvoiceStatus) Valid() bool {
	switch s {
	case InvoiceStatusDraft, InvoiceStatusIssued, InvoiceStatusPaid, InvoiceStatusVoid:
		return true
	default:
		return false
	}
}

// SimulatedPaymentStatus is the payment simulator outcome.
type SimulatedPaymentStatus string

const (
	SimulatedPaymentStatusPending   SimulatedPaymentStatus = "PENDING"
	SimulatedPaymentStatusSucceeded SimulatedPaymentStatus = "SUCCEEDED"
	SimulatedPaymentStatusFailed    SimulatedPaymentStatus = "FAILED"
)

func (s SimulatedPaymentStatus) Valid() bool {
	switch s {
	case SimulatedPaymentStatusPending, SimulatedPaymentStatusSucceeded, SimulatedPaymentStatusFailed:
		return true
	default:
		return false
	}
}
