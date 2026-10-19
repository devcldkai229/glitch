package accountdeletion

import (
	"time"

	"github.com/google/uuid"
)

// State is the deletion request lifecycle.
type State string

const (
	StateRequested       State = "REQUESTED"
	StateScheduled       State = "SCHEDULED"
	StateProcessing      State = "PROCESSING"
	StatePausedLegalHold State = "PAUSED_LEGAL_HOLD"
	StateCompleted       State = "COMPLETED"
	StateFailed          State = "FAILED"
)

// Valid reports whether s is an allowed State.
func (s State) Valid() bool {
	switch s {
	case StateRequested, StateScheduled, StateProcessing,
		StatePausedLegalHold, StateCompleted, StateFailed:
		return true
	default:
		return false
	}
}

// Request orchestrates account erasure across services.
type Request struct {
	ID             uuid.UUID
	UserID         uuid.UUID
	RequestedAt    time.Time
	ScheduledFor   *time.Time
	State          State
	LegalHold      bool
	ProcessedAt    *time.Time
	FailureCode    *string
	IdempotencyKey uuid.UUID
	CreatedAt      time.Time
	UpdatedAt      time.Time
	Version        int64
}
