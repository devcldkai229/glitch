package relay

import (
	"encoding/json"
	"fmt"
	"time"

	"github.com/google/uuid"
)

// Event is a claimed outbox row.
type Event struct {
	EventID          uuid.UUID
	AggregateType    string
	AggregateID      uuid.UUID
	AggregateVersion *int64
	EventType        string
	SchemaVersion    int
	OccurredAt       time.Time
	Payload          []byte
	Headers          []byte
	Traceparent      *string
	Attempts         int
}

// Envelope is the Redis/SNS payload (event-backbone §2.5).
type Envelope struct {
	EventID          string          `json:"event_id"`
	EventType        string          `json:"event_type"`
	SchemaVersion    int             `json:"schema_version"`
	AggregateType    string          `json:"aggregate_type"`
	AggregateID      string          `json:"aggregate_id"`
	AggregateVersion *int64          `json:"aggregate_version,omitempty"`
	CommunityID      string          `json:"community_id,omitempty"`
	ChannelID        string          `json:"channel_id,omitempty"`
	OccurredAt       string          `json:"occurred_at"`
	Traceparent      string          `json:"traceparent,omitempty"`
	Payload          json.RawMessage `json:"payload"`
}

// BuildEnvelope maps an outbox row to the wire envelope and Redis channel.
func BuildEnvelope(e Event) (Envelope, string, error) {
	payload := e.Payload
	if len(payload) == 0 {
		payload = []byte("{}")
	}
	var meta struct {
		CommunityID string `json:"community_id"`
		ChannelID   string `json:"channel_id"`
	}
	_ = json.Unmarshal(payload, &meta)
	if meta.ChannelID == "" {
		return Envelope{}, "", fmt.Errorf("missing channel_id in payload")
	}
	env := Envelope{
		EventID:          e.EventID.String(),
		EventType:        e.EventType,
		SchemaVersion:    e.SchemaVersion,
		AggregateType:    e.AggregateType,
		AggregateID:      e.AggregateID.String(),
		AggregateVersion: e.AggregateVersion,
		CommunityID:      meta.CommunityID,
		ChannelID:        meta.ChannelID,
		OccurredAt:       e.OccurredAt.UTC().Format(time.RFC3339Nano),
		Payload:          payload,
	}
	if e.Traceparent != nil {
		env.Traceparent = *e.Traceparent
	}
	channel := RedisChannelFor(e.EventType, meta.ChannelID, meta.CommunityID, e.AggregateID.String())
	return env, channel, nil
}

// RedisChannelFor picks rt:ch / rt:user / rt:comm from event type.
func RedisChannelFor(eventType, channelID, communityID, aggregateID string) string {
	switch eventType {
	case "read_cursor.advanced":
		return "rt:user:" + aggregateID
	case "message.created", "message.edited", "message.deleted",
		"reaction.changed", "thread.created", "thread.updated",
		"message.pinned", "message.unpinned":
		return "rt:ch:" + channelID
	default:
		if channelID != "" {
			return "rt:ch:" + channelID
		}
		if communityID != "" {
			return "rt:comm:" + communityID
		}
		return "rt:ch:" + channelID
	}
}

// BackoffDuration returns next_attempt delay from attempt count (plan §2.1).
func BackoffDuration(attempts int) time.Duration {
	if attempts < 0 {
		attempts = 0
	}
	exp := attempts
	if exp > 8 {
		exp = 8
	}
	d := time.Second * time.Duration(1<<uint(exp))
	if d > 5*time.Minute {
		return 5 * time.Minute
	}
	return d
}
