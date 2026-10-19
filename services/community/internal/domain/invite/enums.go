package invite

// State is the invite lifecycle.
type State string

const (
	StateActive  State = "ACTIVE"
	StateRevoked State = "REVOKED"
	StateExpired State = "EXPIRED"
)

func (s State) Valid() bool {
	switch s {
	case StateActive, StateRevoked, StateExpired:
		return true
	default:
		return false
	}
}

// RedemptionResult is the outcome of an invite redemption attempt.
type RedemptionResult string

const (
	RedemptionAccepted RedemptionResult = "ACCEPTED"
	RedemptionDenied   RedemptionResult = "DENIED"
)

func (r RedemptionResult) Valid() bool {
	switch r {
	case RedemptionAccepted, RedemptionDenied:
		return true
	default:
		return false
	}
}
