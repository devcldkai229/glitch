package retention

import (
	"time"

	"github.com/google/uuid"
)

// State is the retention sweep job lifecycle.
type State string

const (
	StatePending State = "PENDING"
	StateRunning State = "RUNNING"
	StateFailed  State = "FAILED"
	StateDone    State = "DONE"
)

// Valid reports whether s is an allowed State.
func (s State) Valid() bool {
	switch s {
	case StatePending, StateRunning, StateFailed, StateDone:
		return true
	default:
		return false
	}
}

// RetentionJob deletes or archives messages before a cutoff sequence.
type RetentionJob struct {
	ID            uuid.UUID
	CommunityID   uuid.UUID
	ChannelID     uuid.UUID
	CursorSeq     int64
	CutoffAt      time.Time
	State         State
	Attempts      int32
	LastErrorCode *string
	StartedAt     *time.Time
	CompletedAt   *time.Time
	CreatedAt     time.Time
	UpdatedAt     time.Time
	Version       int64
}
