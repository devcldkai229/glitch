package models

import (
	"time"

	"github.com/google/uuid"
)

// NotificationPreference maps notification.notification_preferences.
type NotificationPreference struct {
	ID           uuid.UUID  `gorm:"column:id;type:uuid;primaryKey"`
	UserID       uuid.UUID  `gorm:"column:user_id;type:uuid"`
	CommunityID  *uuid.UUID `gorm:"column:community_id;type:uuid"`
	ChannelID    *uuid.UUID `gorm:"column:channel_id;type:uuid"`
	ScopeType    string     `gorm:"column:scope_type"`
	MuteUntil    *time.Time `gorm:"column:mute_until"`
	MentionsOnly bool       `gorm:"column:mentions_only"`
	DeliverInApp bool       `gorm:"column:deliver_in_app"`
	DeliverEmail bool       `gorm:"column:deliver_email"`
	QuietHours   []byte     `gorm:"column:quiet_hours;type:jsonb"`
	DigestMode   string     `gorm:"column:digest_mode"`
	CreatedAt    time.Time  `gorm:"column:created_at"`
	UpdatedAt    time.Time  `gorm:"column:updated_at"`
	Version      int64      `gorm:"column:version"`
}

func (NotificationPreference) TableName() string {
	return "notification.notification_preferences"
}

// Notification maps notification.notifications.
type Notification struct {
	ID               uuid.UUID  `gorm:"column:id;type:uuid;primaryKey"`
	RecipientUserID  uuid.UUID  `gorm:"column:recipient_user_id;type:uuid"`
	CommunityID      *uuid.UUID `gorm:"column:community_id;type:uuid"`
	ChannelID        *uuid.UUID `gorm:"column:channel_id;type:uuid"`
	SourceEventID    uuid.UUID  `gorm:"column:source_event_id;type:uuid"`
	NotificationType string     `gorm:"column:notification_type"`
	ActorUserID      *uuid.UUID `gorm:"column:actor_user_id;type:uuid"`
	ObjectType       *string    `gorm:"column:object_type"`
	ObjectID         *uuid.UUID `gorm:"column:object_id;type:uuid"`
	ObjectSeq        *int64     `gorm:"column:object_seq"`
	ThreadID         *uuid.UUID `gorm:"column:thread_id;type:uuid"`
	Title            *string    `gorm:"column:title"`
	BodyPreview      *string    `gorm:"column:body_preview"`
	Priority         int16      `gorm:"column:priority"`
	State            string     `gorm:"column:state"`
	DeliveredAt      *time.Time `gorm:"column:delivered_at"`
	ReadAt           *time.Time `gorm:"column:read_at"`
	ExpiresAt        *time.Time `gorm:"column:expires_at"`
	CreatedAt        time.Time  `gorm:"column:created_at"`
	UpdatedAt        time.Time  `gorm:"column:updated_at"`
	Version          int64      `gorm:"column:version"`
}

func (Notification) TableName() string { return "notification.notifications" }

// NotificationDelivery maps notification.notification_deliveries.
type NotificationDelivery struct {
	ID             uuid.UUID  `gorm:"column:id;type:uuid;primaryKey"`
	NotificationID uuid.UUID  `gorm:"column:notification_id;type:uuid"`
	Transport      string     `gorm:"column:transport"`
	ProviderRef    *string    `gorm:"column:provider_ref"`
	State          string     `gorm:"column:state"`
	AttemptCount   int        `gorm:"column:attempt_count"`
	NextAttemptAt  *time.Time `gorm:"column:next_attempt_at"`
	LastErrorCode  *string    `gorm:"column:last_error_code"`
	SentAt         *time.Time `gorm:"column:sent_at"`
	DeliveredAt    *time.Time `gorm:"column:delivered_at"`
	CreatedAt      time.Time  `gorm:"column:created_at"`
	UpdatedAt      time.Time  `gorm:"column:updated_at"`
	Version        int64      `gorm:"column:version"`
}

func (NotificationDelivery) TableName() string {
	return "notification.notification_deliveries"
}

// OutboxEvent maps notification.outbox_events.
type OutboxEvent struct {
	EventID          uuid.UUID  `gorm:"column:event_id;type:uuid;primaryKey"`
	AggregateType    string     `gorm:"column:aggregate_type"`
	AggregateID      uuid.UUID  `gorm:"column:aggregate_id;type:uuid"`
	AggregateVersion *int64     `gorm:"column:aggregate_version"`
	EventType        string     `gorm:"column:event_type"`
	SchemaVersion    int        `gorm:"column:schema_version"`
	OccurredAt       time.Time  `gorm:"column:occurred_at"`
	CreatedAt        time.Time  `gorm:"column:created_at"`
	Payload          []byte     `gorm:"column:payload;type:jsonb"`
	Headers          []byte     `gorm:"column:headers;type:jsonb"`
	Traceparent      *string    `gorm:"column:traceparent"`
	CausalEventID    *uuid.UUID `gorm:"column:causal_event_id;type:uuid"`
	PublishedAt      *time.Time `gorm:"column:published_at"`
	Attempts         int        `gorm:"column:attempts"`
	NextAttemptAt    *time.Time `gorm:"column:next_attempt_at"`
	LeaseOwner       *string    `gorm:"column:lease_owner"`
	LeaseUntil       *time.Time `gorm:"column:lease_until"`
	FailureCode      *string    `gorm:"column:failure_code"`
}

func (OutboxEvent) TableName() string { return "notification.outbox_events" }

// ConsumerInbox maps notification.consumer_inbox.
type ConsumerInbox struct {
	ConsumerName    string     `gorm:"column:consumer_name;primaryKey"`
	SourceEventID   uuid.UUID  `gorm:"column:source_event_id;type:uuid;primaryKey"`
	FirstReceivedAt time.Time  `gorm:"column:first_received_at"`
	ProcessedAt     *time.Time `gorm:"column:processed_at"`
	ResultHash      []byte     `gorm:"column:result_hash"`
	Attempts        int        `gorm:"column:attempts"`
	State           string     `gorm:"column:state"`
	NextAttemptAt   *time.Time `gorm:"column:next_attempt_at"`
	LeaseUntil      *time.Time `gorm:"column:lease_until"`
}

func (ConsumerInbox) TableName() string { return "notification.consumer_inbox" }

// PushDevice maps notification.push_devices (GL-ADR-069).
type PushDevice struct {
	ID          uuid.UUID `gorm:"column:id;type:uuid;primaryKey"`
	UserID      uuid.UUID `gorm:"column:user_id;type:uuid"`
	Platform    string    `gorm:"column:platform"`
	ExpoToken   string    `gorm:"column:expo_token"`
	DeviceLabel string    `gorm:"column:device_label"`
	Locale      string    `gorm:"column:locale"`
	LastSeenAt  time.Time `gorm:"column:last_seen_at"`
	CreatedAt   time.Time `gorm:"column:created_at"`
	UpdatedAt   time.Time `gorm:"column:updated_at"`
	Version     int64     `gorm:"column:version"`
}

func (PushDevice) TableName() string { return "notification.push_devices" }

// PushTicket maps notification.push_tickets (append-only, deleted once checked).
type PushTicket struct {
	TicketID   string    `gorm:"column:ticket_id;primaryKey"`
	DeviceID   uuid.UUID `gorm:"column:device_id;type:uuid"`
	CheckAfter time.Time `gorm:"column:check_after"`
	CreatedAt  time.Time `gorm:"column:created_at"`
}

func (PushTicket) TableName() string { return "notification.push_tickets" }
