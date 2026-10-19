package preference

import (
	"encoding/json"
	"time"

	"github.com/google/uuid"
)

// Preference is a scoped notification delivery preference for a user.
type Preference struct {
	ID           uuid.UUID
	UserID       uuid.UUID
	CommunityID  *uuid.UUID
	ChannelID    *uuid.UUID
	ScopeType    ScopeType
	MuteUntil    *time.Time
	MentionsOnly bool
	DeliverInApp bool
	DeliverEmail bool
	QuietHours   json.RawMessage
	DigestMode   DigestMode
	CreatedAt    time.Time
	UpdatedAt    time.Time
	Version      int64
}
