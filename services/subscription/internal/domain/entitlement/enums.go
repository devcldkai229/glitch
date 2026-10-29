package entitlement

// SubscriberType identifies the entitlement owner.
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
