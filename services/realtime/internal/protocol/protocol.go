// Package protocol defines WS protocol v1 frames (realtime-api-plan §3):
// every frame is {"op": "...", "d": {...}, "ref": "..."}.
package protocol

import (
	"encoding/json"
	"strings"

	"github.com/google/uuid"
)

// Client → server ops.
const (
	OpSub   = "sub"
	OpUnsub = "unsub"
	OpPing  = "ping"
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
	OpError     = "error"
)

// Close codes (4xxx = application).
const (
	CloseTokenExpired = 4401
	CloseSlowConsumer = 4008
)

// Error codes carried in OpError.
const (
	ErrBadFrame      = "bad_frame"
	ErrUnknownOp     = "unknown_op"
	ErrTooManySubs   = "too_many_subs"
	ErrAuthzDown     = "authz_unavailable"
	ErrBrokerDown    = "broker_unavailable"
	ErrInvalidChanID = "invalid_channel_id"
)

// ChannelPrefix is the Redis channel family for channel-scoped events (event-backbone §5).
const ChannelPrefix = "rt:ch:"

// Inbound is a decoded client frame; D stays raw until the op is known.
type Inbound struct {
	Op  string          `json:"op"`
	D   json.RawMessage `json:"d"`
	Ref string          `json:"ref,omitempty"`
}

// ChannelIDs is the payload of sub/unsub.
type ChannelIDs struct {
	ChannelIDs []string `json:"channel_ids"`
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
	ChannelID string          `json:"channel_id"`
	Seq       *int64          `json:"seq"`
	Payload   json.RawMessage `json:"payload"`
}

// EventFrame converts one relay envelope into an `ev` frame. It runs once per
// broker message; the resulting bytes are shared by every subscriber.
func EventFrame(raw []byte) (frame []byte, channelID uuid.UUID, err error) {
	var env envelope
	if err := json.Unmarshal(raw, &env); err != nil {
		return nil, uuid.Nil, err
	}
	channelID, err = uuid.Parse(env.ChannelID)
	if err != nil {
		return nil, uuid.Nil, err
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

// ParseChannelName is the inverse of ChannelName.
func ParseChannelName(name string) (uuid.UUID, bool) {
	rest, ok := strings.CutPrefix(name, ChannelPrefix)
	if !ok {
		return uuid.Nil, false
	}
	id, err := uuid.Parse(rest)
	return id, err == nil
}
