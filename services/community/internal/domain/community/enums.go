package community

// Visibility controls community discoverability.
type Visibility string

const (
	VisibilityPublic   Visibility = "PUBLIC"
	VisibilityPrivate  Visibility = "PRIVATE"
	VisibilityUnlisted Visibility = "UNLISTED"
)

func (v Visibility) Valid() bool {
	switch v {
	case VisibilityPublic, VisibilityPrivate, VisibilityUnlisted:
		return true
	default:
		return false
	}
}

// JoinPolicy controls how users may join.
type JoinPolicy string

const (
	JoinPolicyOpen       JoinPolicy = "OPEN"
	JoinPolicyApproval   JoinPolicy = "APPROVAL"
	JoinPolicyInviteOnly JoinPolicy = "INVITE_ONLY"
)

func (j JoinPolicy) Valid() bool {
	switch j {
	case JoinPolicyOpen, JoinPolicyApproval, JoinPolicyInviteOnly:
		return true
	default:
		return false
	}
}

// State is the community lifecycle state.
type State string

const (
	StateActive   State = "ACTIVE"
	StateArchived State = "ARCHIVED"
	StateDeleting State = "DELETING"
	StateDeleted  State = "DELETED"
)

func (s State) Valid() bool {
	switch s {
	case StateActive, StateArchived, StateDeleting, StateDeleted:
		return true
	default:
		return false
	}
}

// TransferState is an ownership transfer workflow state.
type TransferState string

const (
	TransferStatePending   TransferState = "PENDING"
	TransferStateAccepted  TransferState = "ACCEPTED"
	TransferStateExpired   TransferState = "EXPIRED"
	TransferStateCancelled TransferState = "CANCELLED"
)

func (s TransferState) Valid() bool {
	switch s {
	case TransferStatePending, TransferStateAccepted, TransferStateExpired, TransferStateCancelled:
		return true
	default:
		return false
	}
}
