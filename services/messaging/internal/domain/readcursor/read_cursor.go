package readcursor

import (
	"time"

	"github.com/google/uuid"
)

// ReadCursor tracks per-user read/delivery progress in a channel.
type ReadCursor struct {
	ID                uuid.UUID
	UserID            uuid.UUID
	ChannelID         uuid.UUID
	LastReadSeq       int64
	LastDeliveredSeq  *int64
	ReadAt            *time.Time
	DeviceSyncVersion int64
	CreatedAt         time.Time
	UpdatedAt         time.Time
	Version           int64
}
