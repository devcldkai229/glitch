package subscription

// SubscriberType identifies the billing subject.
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

// Status is the subscription lifecycle state.
type Status string

const (
	StatusTrialing Status = "TRIALING"
	StatusActive   Status = "ACTIVE"
	StatusPastDue  Status = "PAST_DUE"
	StatusGrace    Status = "GRACE"
	StatusCanceled Status = "CANCELED"
	StatusExpired  Status = "EXPIRED"
)

func (s Status) Valid() bool {
	switch s {
	case StatusTrialing, StatusActive, StatusPastDue, StatusGrace, StatusCanceled, StatusExpired:
		return true
	default:
		return false
	}
}

// TransitionCause records why a status changed.
type TransitionCause string

const (
	TransitionCauseRenewal   TransitionCause = "RENEWAL"
	TransitionCauseCancel    TransitionCause = "CANCEL"
	TransitionCausePayment   TransitionCause = "PAYMENT"
	TransitionCauseUpgrade   TransitionCause = "UPGRADE"
	TransitionCauseDowngrade TransitionCause = "DOWNGRADE"
	TransitionCauseTrialEnd  TransitionCause = "TRIAL_END"
	TransitionCauseSubscribe TransitionCause = "SUBSCRIBE"
	TransitionCauseResume    TransitionCause = "RESUME"
	TransitionCauseDunning   TransitionCause = "DUNNING"
	TransitionCauseExpiry    TransitionCause = "EXPIRY"
)

func (c TransitionCause) Valid() bool {
	switch c {
	case TransitionCauseRenewal, TransitionCauseCancel, TransitionCausePayment,
		TransitionCauseUpgrade, TransitionCauseDowngrade, TransitionCauseTrialEnd,
		TransitionCauseSubscribe, TransitionCauseResume, TransitionCauseDunning, TransitionCauseExpiry:
		return true
	default:
		return false
	}
}
