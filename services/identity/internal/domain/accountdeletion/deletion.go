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

// IsOpen reports whether the request still blocks a new deletion request.
func (s State) IsOpen() bool {
	switch s {
	case StateRequested, StateScheduled, StateProcessing, StatePausedLegalHold:
		return true
	default:
		return false
	}
}

// CanTransition reports whether from→to is an allowed lifecycle edge.
func CanTransition(from, to State) bool {
	if !from.Valid() || !to.Valid() || from == to {
		return false
	}
	switch from {
	case StateRequested:
		return to == StateScheduled || to == StatePausedLegalHold || to == StateFailed
	case StateScheduled:
		return to == StateProcessing || to == StatePausedLegalHold || to == StateFailed
	case StateProcessing:
		return to == StateCompleted || to == StatePausedLegalHold || to == StateFailed
	case StatePausedLegalHold:
		return to == StateScheduled || to == StateProcessing || to == StateFailed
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
