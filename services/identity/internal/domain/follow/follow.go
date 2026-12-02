// Package follow models identity.user_follows (GL-ADR-039): a one-way edge
// follower -> followee. A PUBLIC or UNLISTED account is followed at once; a
// PRIVATE account approves each request. A block in either direction always
// wins over a follow.
package follow

import (
	"time"

	"github.com/google/uuid"
)

// State is the persisted state of an edge.
type State string

const (
	StatePending  State = "PENDING"
	StateAccepted State = "ACCEPTED"
)

// Follow is one stored edge.
type Follow struct {
	FollowerID uuid.UUID
	FolloweeID uuid.UUID
	State      State
	CreatedAt  time.Time
	AcceptedAt *time.Time
	UpdatedAt  time.Time
	Version    int64
}

// Outcome is what a follow call did.
type Outcome string

const (
	OutcomeFollowed         Outcome = "FOLLOWED"  // new ACCEPTED edge
	OutcomeRequested        Outcome = "REQUESTED" // new PENDING edge (private account)
	OutcomeAlreadyFollowing Outcome = "ALREADY_FOLLOWING"
	OutcomeAlreadyPending   Outcome = "ALREADY_PENDING"
)

// Relation is both directions between me and another user.
type Relation struct {
	Following  State // my edge to them ("" when none)
	FollowedBy State // their edge to me ("" when none)
}

// Stats are the profile header counters (ACCEPTED edges only).
type Stats struct {
	Followers int64
	Following int64
}

// InitialState decides a new edge's state from the followee's visibility.
func InitialState(followeePrivate bool) State {
	if followeePrivate {
		return StatePending
	}
	return StateAccepted
}
