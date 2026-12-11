// Package protocol defines WS protocol v1 frames (realtime-api-plan §3):
// every frame is {"op": "...", "d": {...}, "ref": "..."}.
package protocol

import (
	"bytes"
	"encoding/json"
	"errors"
	"strings"

	"github.com/google/uuid"
)

// Client → server ops.
const (
	OpSub   = "sub"
	OpUnsub = "unsub"
	OpPing  = "ping"
	// OpReauth carries a fresh ticket before the token expires ({"ticket": "…"}).
	OpReauth = "reauth"
	// OpTyping announces typing in a subscribed channel ({"channel_id": "…"}).
	OpTyping = "typing"
)

// Server → client ops.
const (
	OpHello     = "hello"
	OpPong      = "pong"
	OpSubOK     = "sub_ok"
	OpUnsubOK   = "unsub_ok"
	OpEvent     = "ev"
	OpResync    = "resync"
	OpReconnect = "reconnect"
	// OpRevoked lists subscriptions the server removed after a permission change.
	OpRevoked = "revoked"
	OpError   = "error"
	// OpReauthRequired: the token expires at deadline; send reauth before it.
	OpReauthRequired = "reauth_required"
	// OpReauthOK confirms the new expiry.
	OpReauthOK = "reauth_ok"
)

// Close codes (4xxx = application).
const (
	CloseTokenExpired = 4401
	CloseSlowConsumer = 4008
	// CloseOverloaded: the node is over its admission rate; the reason is
	// "retry_after=<seconds>" and the ticket was not consumed.
	CloseOverloaded = 4429
)

// Error codes carried in OpError.
const (
	ErrBadFrame      = "bad_frame"
	ErrUnknownOp     = "unknown_op"
	ErrTooManySubs   = "too_many_subs"
	ErrAuthzDown     = "authz_unavailable"
	ErrBrokerDown    = "broker_unavailable"
	ErrInvalidChanID = "invalid_channel_id"
	ErrReauthFailed  = "reauth_failed"
	ErrNotSubscribed = "not_subscribed"
)

// EventTyping is the ephemeral channel event (never stored, never on SNS).
const EventTyping = "typing"

// Broker channel families (event-backbone §5): channel-scoped events and the
// per-user stream (read_cursor.advanced, unattached upload verdicts, …).
const (
	ChannelPrefix   = "rt:ch:"
	UserPrefix      = "rt:user:"
	CommunityPrefix = "rt:comm:"
)

// Kind is the broker channel family a name belongs to.
type Kind int

// Broker channel kinds.
const (
	KindChannel Kind = iota + 1
	KindUser
	KindCommunity
)

// Inbound is a decoded client frame; D stays raw until the op is known.
type Inbound struct {
	Op  string          `json:"op"`
	D   json.RawMessage `json:"d"`
	Ref string          `json:"ref,omitempty"`
}

// ChannelIDs is the payload of sub/unsub.
type ChannelIDs struct {
	ChannelIDs   []string `json:"channel_ids"`
	CommunityIDs []string `json:"community_ids,omitempty"`
}

type outbound struct {
	Op  string `json:"op"`
	D   any    `json:"d"`
	Ref string `json:"ref,omitempty"`
}

// Encode marshals a server frame. Values are server-built, so a failure is a programming error.
func Encode(op string, d any, ref string) []byte {
	b, err := json.Marshal(outbound{Op: op, D: d, Ref: ref})
	if err != nil {
		panic("protocol: encode " + op + ": " + err.Error())
	}
	return b
}

// Hello is the first server frame.
func Hello(connID string, heartbeatMS, maxSubs int) []byte {
	return Encode(OpHello, map[string]any{"conn_id": connID, "heartbeat_ms": heartbeatMS, "max_subs": maxSubs}, "")
}

// Error is a protocol error frame.
func Error(code, ref string) []byte {
	return Encode(OpError, map[string]string{"code": code}, ref)
}

// Resync tells the client to backfill a channel with after_seq.
func Resync(channelID uuid.UUID) []byte {
	return Encode(OpResync, map[string]string{"channel_id": channelID.String()}, "")
}

// ResyncUser tells the client its per-user stream lost events (refetch read states).
func ResyncUser() []byte {
	return Encode(OpResync, map[string]string{"scope": "user"}, "")
}

// ResyncCommunity tells the client a community stream lost events (refetch the
// channel tree / members).
func ResyncCommunity(id uuid.UUID) []byte {
	return Encode(OpResync, map[string]string{"scope": "community", "community_id": id.String()}, "")
}

// Revoked lists channels and communities the server unsubscribed.
func Revoked(channelIDs, communityIDs []uuid.UUID) []byte {
	return Encode(OpRevoked, map[string][]string{"channel_ids": strs(channelIDs), "community_ids": strs(communityIDs)}, "")
}

func strs(ids []uuid.UUID) []string {
	out := make([]string, len(ids))
	for i, id := range ids {
		out[i] = id.String()
	}
	return out
}

// Reconnect asks the client to reconnect after a jittered delay (graceful drain).
func Reconnect(afterMS int) []byte {
	return Encode(OpReconnect, map[string]int{"after_ms": afterMS}, "")
}

// envelope is the subset of the outbox relay envelope that fan-out needs.
type envelope struct {
	EventID   string          `json:"event_id"`
	EventType string          `json:"event_type"`
	ChannelID string          `json:"channel_id"`
	Payload   json.RawMessage `json:"payload"`
}

type seqProbe struct {
	Seq *int64 `json:"seq"`
}

type eventData struct {
	EventID   string          `json:"event_id"`
	Type      string          `json:"type"`
	ChannelID string          `json:"channel_id,omitempty"`
	Seq       *int64          `json:"seq"`
	Payload   json.RawMessage `json:"payload"`
}

// EventMeta is what the gateway itself reads from an event (revocation).
type EventMeta struct {
	Type   string
	UserID uuid.UUID // payload user_id, uuid.Nil when absent
}

// UserStatus reads an identity.user.status_changed envelope; ok is false for
// any other event. It is never shown to clients. An unreadable status is
// "", which closes the sockets (fail closed).
func UserStatus(raw []byte) (status string, ok bool) {
	if !bytes.Contains(raw, []byte("identity.user.status_changed")) {
		return "", false
	}
	var env struct {
		EventType string `json:"event_type"`
		Payload   struct {
			Status string `json:"status"`
		} `json:"payload"`
	}
	if json.Unmarshal(raw, &env) != nil || env.EventType != "identity.user.status_changed" {
		return "", false
	}
	return env.Payload.Status, true
}

// Meta extracts EventMeta from a relay envelope.
func Meta(raw []byte) EventMeta {
	var env struct {
		EventType string `json:"event_type"`
		Payload   struct {
			UserID string `json:"user_id"`
		} `json:"payload"`
	}
	_ = json.Unmarshal(raw, &env)
	m := EventMeta{Type: env.EventType}
	if id, err := uuid.Parse(env.Payload.UserID); err == nil {
		m.UserID = id
	}
	return m
}

// EventFrame converts one relay envelope into an `ev` frame. It runs once per
// broker message; the resulting bytes are shared by every subscriber.
// channelID is uuid.Nil for user-scoped events that carry no channel.
func EventFrame(raw []byte) (frame []byte, channelID uuid.UUID, err error) {
	var env envelope
	if err := json.Unmarshal(raw, &env); err != nil {
		return nil, uuid.Nil, err
	}
	if env.EventType == "" {
		return nil, uuid.Nil, errMissingType
	}
	if env.ChannelID != "" {
		if channelID, err = uuid.Parse(env.ChannelID); err != nil {
			return nil, uuid.Nil, err
		}
	}
	var probe seqProbe
	if len(env.Payload) > 0 {
		_ = json.Unmarshal(env.Payload, &probe)
	}
	if len(env.Payload) == 0 {
		env.Payload = json.RawMessage("null")
	}
	return Encode(OpEvent, eventData{
		EventID: env.EventID, Type: env.EventType, ChannelID: env.ChannelID, Seq: probe.Seq, Payload: env.Payload,
	}, ""), channelID, nil
}

// ChannelName is the broker channel for a channel id.
func ChannelName(id uuid.UUID) string { return ChannelPrefix + id.String() }

// UserChannelName is the broker channel of a user's private stream.
func UserChannelName(id uuid.UUID) string { return UserPrefix + id.String() }

// CommunityChannelName is the broker channel of a community stream.
func CommunityChannelName(id uuid.UUID) string { return CommunityPrefix + id.String() }

// ParseName maps a broker channel name back to its family and id.
func ParseName(name string) (Kind, uuid.UUID, bool) {
	var kind Kind
	var rest string
	for _, f := range []struct {
		prefix string
		kind   Kind
	}{{ChannelPrefix, KindChannel}, {UserPrefix, KindUser}, {CommunityPrefix, KindCommunity}} {
		if r, ok := strings.CutPrefix(name, f.prefix); ok {
			rest, kind = r, f.kind
			break
		}
	}
	if kind == 0 {
		return 0, uuid.Nil, false
	}
	id, err := uuid.Parse(rest)
	if err != nil {
		return 0, uuid.Nil, false
	}
	return kind, id, true
}

var errMissingType = errors.New("protocol: event_type missing")
