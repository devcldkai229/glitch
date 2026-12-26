// Package friendship models identity.friendships (GL-ADR-031): one row per
// unordered pair of users, stored ordered (UserLowID < UserHighID by byte
// order, the same order PostgreSQL uses for uuid). A row is either a PENDING
// request or an ACCEPTED friendship; decline, cancel and unfriend delete it.
package friendship

import (
	"bytes"
	"time"

	"github.com/google/uuid"
)

// Status is the persisted state of a pair.
type Status string

const (
	StatusPending  Status = "PENDING"
	StatusAccepted Status = "ACCEPTED"
)

// Relation is how a pair looks from one side.
type Relation string

const (
	RelationNone     Relation = "NONE"
	RelationFriends  Relation = "FRIENDS"
	RelationIncoming Relation = "INCOMING" // the other user asked me
	RelationOutgoing Relation = "OUTGOING" // I asked the other user
	RelationSelf     Relation = "SELF"
)

// Friendship is one stored pair.
type Friendship struct {
	ID              uuid.UUID
	UserLowID       uuid.UUID
	UserHighID      uuid.UUID
	RequesterUserID uuid.UUID
	Status          Status
	RequestedAt     time.Time
	AcceptedAt      *time.Time
	CreatedAt       time.Time
	UpdatedAt       time.Time
	Version         int64
}

// Pair orders two distinct ids the way the table stores them.
func Pair(a, b uuid.UUID) (low, high uuid.UUID) {
	if bytes.Compare(a[:], b[:]) < 0 {
		return a, b
	}
	return b, a
}

// Other returns the side that is not me.
func (f Friendship) Other(me uuid.UUID) uuid.UUID {
	if f.UserLowID == me {
		return f.UserHighID
	}
	return f.UserLowID
}

// Involves reports whether me is one side of the pair.
func (f Friendship) Involves(me uuid.UUID) bool {
	return f.UserLowID == me || f.UserHighID == me
}

// RelationFor is the pair as seen by me.
func (f Friendship) RelationFor(me uuid.UUID) Relation {
	switch {
	case f.Status == StatusAccepted:
		return RelationFriends
	case f.RequesterUserID == me:
		return RelationOutgoing
	default:
		return RelationIncoming
	}
}

// Outcome is what a friend request did.
type Outcome string

const (
	OutcomeRequested      Outcome = "REQUESTED"       // new PENDING row
	OutcomeAccepted       Outcome = "ACCEPTED"        // the other side had already asked: now friends
	OutcomeAlreadyPending Outcome = "ALREADY_PENDING" // idempotent repeat
	OutcomeAlreadyFriends Outcome = "ALREADY_FRIENDS" // idempotent
)

// DMReason says whether a sender may open or write a DM to a recipient.
type DMReason string

const (
	DMAllowed DMReason = "OK"
	// DMBlocking: the sender has blocked the recipient (the sender can undo it).
	DMBlocking DMReason = "BLOCKING"
	// DMClosed: the recipient accepts DMs from friends only (allow_dm=false).
	DMClosed DMReason = "DM_CLOSED"
	// DMUnavailable: recipient blocked the sender, or one account is not ACTIVE.
	// One reason for both, so a block is never revealed.
	DMUnavailable DMReason = "UNAVAILABLE"
)

// DMFacts are the stored facts the DM rule reads (one round trip).
type DMFacts struct {
	SenderActive    bool
	RecipientActive bool
	RecipientAllow  bool // user_preferences.allow_dm (true when no row)
	SenderBlocks    bool // sender → recipient active block
	RecipientBlocks bool // recipient → sender active block
	Friends         bool
}

// DMRule decides a DM (GL-ADR-031): strangers may write unless blocked
// (either way) or the recipient turned DMs off; friends bypass allow_dm.
func DMRule(f DMFacts) DMReason {
	switch {
	case !f.SenderActive || !f.RecipientActive || f.RecipientBlocks:
		return DMUnavailable
	case f.SenderBlocks:
		return DMBlocking
	case !f.RecipientAllow && !f.Friends:
		return DMClosed
	default:
		return DMAllowed
	}
}
