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
		UserID      string `json:"user_id"`
		OwnerUserID string `json:"owner_user_id"`
	}
	_ = json.Unmarshal(payload, &meta)
	target := Target{EventType: e.EventType, ChannelID: meta.ChannelID, CommunityID: meta.CommunityID, UserID: meta.UserID}
	if target.UserID == "" {
		target.UserID = meta.OwnerUserID
	}
	channel, ok := RedisChannelFor(target)
	if !ok {
		return Envelope{}, "", fmt.Errorf("no routing target in payload for %s", e.EventType)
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
	return env, channel, nil
}

// Target is the routing metadata read from an event payload.
type Target struct {
	EventType   string
	ChannelID   string
	CommunityID string
	// UserID is payload user_id (or owner_user_id) for user-scoped events.
	UserID string
}

// RedisChannelFor picks rt:ch / rt:user / rt:comm (event-backbone §5). ok=false
// means the payload lacks the id its event type routes on (the row is parked).
func RedisChannelFor(t Target) (string, bool) {
	switch t.EventType {
	case "messaging.user_erasure_completed":
		// Saga answer to Identity; on Redis only the erased user's own sessions see it.
		return userChannel(t.UserID)
	case "message.report_resolved":
		// Moderation feedback for the bus; on Redis only the deciding moderator sees it.
		return userChannel(t.UserID)
	case "read_cursor.advanced":
		// Private to the reader: never fanned out on the channel.
		return userChannel(t.UserID)
	case "attachment.scanned":
		// Attached → everyone in the channel sees the verdict; unattached → uploader only.
		if t.ChannelID != "" {
			return "rt:ch:" + t.ChannelID, true
		}
		return userChannel(t.UserID)
	default:
		if t.ChannelID != "" {
			return "rt:ch:" + t.ChannelID, true
		}
		if t.CommunityID != "" {
			return "rt:comm:" + t.CommunityID, true
		}
		return "", false
	}
}

func userChannel(userID string) (string, bool) {
	if userID == "" {
		return "", false
	}
	return "rt:user:" + userID, true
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
