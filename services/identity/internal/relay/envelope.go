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
	UserID           string          `json:"user_id,omitempty"`
	OccurredAt       string          `json:"occurred_at"`
	Traceparent      string          `json:"traceparent,omitempty"`
	Payload          json.RawMessage `json:"payload"`
}

// BuildEnvelope maps an outbox row to the wire envelope and Redis channel.
// Every Identity event is about one user: it goes to rt:user:{user_id}
// (that user's own sessions) and, when durable, to SNS.
func BuildEnvelope(e Event) (Envelope, string, error) {
	payload := e.Payload
	if len(payload) == 0 {
		payload = []byte("{}")
	}
	var meta struct {
		UserID string `json:"user_id"`
	}
	_ = json.Unmarshal(payload, &meta)
	if meta.UserID == "" {
		return Envelope{}, "", fmt.Errorf("no user_id in payload for %s", e.EventType)
	}
	env := Envelope{
		EventID:          e.EventID.String(),
		EventType:        e.EventType,
		SchemaVersion:    e.SchemaVersion,
		AggregateType:    e.AggregateType,
		AggregateID:      e.AggregateID.String(),
		AggregateVersion: e.AggregateVersion,
		UserID:           meta.UserID,
		OccurredAt:       e.OccurredAt.UTC().Format(time.RFC3339Nano),
		Payload:          payload,
	}
	if e.Traceparent != nil {
		env.Traceparent = *e.Traceparent
	}
	return env, "rt:user:" + meta.UserID, nil
}
