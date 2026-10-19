package sequence

import (
	"time"

	"github.com/google/uuid"
)

// ChannelSequence tracks the last committed sequence for a channel.
type ChannelSequence struct {
	ID              uuid.UUID
	ChannelID       uuid.UUID
	CommunityID     uuid.UUID
	LastSeq         int64
	Epoch           int32
	UpdatedAtSource *time.Time
	CreatedAt       time.Time
	UpdatedAt       time.Time
	Version         int64
}
