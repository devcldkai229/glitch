package thread

import (
	"time"

	"github.com/google/uuid"
)

// State is the thread lifecycle.
type State string

const (
	StateOpen     State = "OPEN"
	StateLocked   State = "LOCKED"
	StateArchived State = "ARCHIVED"
)

// Valid reports whether s is an allowed State.
func (s State) Valid() bool {
	switch s {
	case StateOpen, StateLocked, StateArchived:
		return true
	default:
		return false
	}
}

// Thread is a reply thread rooted at a channel message.
type Thread struct {
	ID              uuid.UUID
	CommunityID     uuid.UUID
	ChannelID       uuid.UUID
	RootMessageID   uuid.UUID
	CreatedByUserID uuid.UUID
	Name            *string
	State           State
	ReplyCount      int64
	LastReplySeq    *int64
	ArchivedAt      *time.Time
	LockedAt        *time.Time
	CreatedAt       time.Time
	UpdatedAt       time.Time
	Version         int64
}
