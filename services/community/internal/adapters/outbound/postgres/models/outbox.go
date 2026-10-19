package models

import (
	"time"

	"github.com/google/uuid"
)

// OutboxEvent maps community.outbox_events.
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

func (OutboxEvent) TableName() string { return "community.outbox_events" }

// ConsumerInbox maps community.consumer_inbox.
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

func (ConsumerInbox) TableName() string { return "community.consumer_inbox" }
