package usage

// SubscriberType identifies the usage meter owner.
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

// ReservationState is the lease lifecycle for quota claims.
type ReservationState string

const (
	ReservationStateReserved  ReservationState = "RESERVED"
	ReservationStateCommitted ReservationState = "COMMITTED"
	ReservationStateReleased  ReservationState = "RELEASED"
	ReservationStateExpired   ReservationState = "EXPIRED"
)

func (s ReservationState) Valid() bool {
	switch s {
	case ReservationStateReserved, ReservationStateCommitted, ReservationStateReleased, ReservationStateExpired:
		return true
	default:
		return false
	}
}
