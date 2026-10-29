package notification

// Type is the business category of a notification.
type Type string

const (
	TypeMention Type = "MENTION"
	TypeReply   Type = "REPLY"
	TypeInvite  Type = "INVITE"
	TypeSystem  Type = "SYSTEM"
)

// Valid reports whether t is an allowed Type.
func (t Type) Valid() bool {
	switch t {
	case TypeMention, TypeReply, TypeInvite, TypeSystem:
		return true
	default:
		return false
	}
}

// State is the in-app lifecycle of a notification.
type State string

const (
	StatePending   State = "PENDING"
	StateDelivered State = "DELIVERED"
	StateRead      State = "READ"
	StateCancelled State = "CANCELLED"
)

// Valid reports whether s is an allowed State.
func (s State) Valid() bool {
	switch s {
	case StatePending, StateDelivered, StateRead, StateCancelled:
		return true
	default:
		return false
	}
}

// Transport is a delivery channel for a notification.
type Transport string

const (
	TransportInApp   Transport = "IN_APP"
	TransportWebPush Transport = "WEB_PUSH"
	TransportEmail   Transport = "EMAIL"
)

// Valid reports whether t is an allowed Transport.
func (t Transport) Valid() bool {
	switch t {
	case TransportInApp, TransportWebPush, TransportEmail:
		return true
	default:
		return false
	}
}

// DeliveryState is the per-transport delivery lifecycle.
type DeliveryState string

const (
	DeliveryPending   DeliveryState = "PENDING"
	DeliveryRetrying  DeliveryState = "RETRYING"
	DeliveryDelivered DeliveryState = "DELIVERED"
	DeliveryFailed    DeliveryState = "FAILED"
)

// Valid reports whether s is an allowed DeliveryState.
func (s DeliveryState) Valid() bool {
	switch s {
	case DeliveryPending, DeliveryRetrying, DeliveryDelivered, DeliveryFailed:
		return true
	default:
		return false
	}
}
