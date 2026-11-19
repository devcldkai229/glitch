package notification

import (
	"time"

	"github.com/google/uuid"
)

// Notification is an in-app notification for a recipient user.
type Notification struct {
	ID               uuid.UUID
	RecipientUserID  uuid.UUID
	CommunityID      *uuid.UUID
	ChannelID        *uuid.UUID
	SourceEventID    uuid.UUID
	NotificationType Type
	ActorUserID      *uuid.UUID
	ObjectType       *string
	ObjectID         *uuid.UUID
	ObjectSeq        *int64     // channel seq of the message (click-through)
	ThreadID         *uuid.UUID // thread of the message, if any
	Title            *string
	BodyPreview      *string
	Priority         int16
	State            State
	DeliveredAt      *time.Time
	ReadAt           *time.Time
	ExpiresAt        *time.Time
	CreatedAt        time.Time
	UpdatedAt        time.Time
	Version          int64
}

// Delivery tracks outbound delivery attempts for one transport.
type Delivery struct {
	ID             uuid.UUID
	NotificationID uuid.UUID
	Transport      Transport
	ProviderRef    *string
	State          DeliveryState
	AttemptCount   int
	NextAttemptAt  *time.Time
	LastErrorCode  *string
	SentAt         *time.Time
	DeliveredAt    *time.Time
	CreatedAt      time.Time
	UpdatedAt      time.Time
	Version        int64
}
