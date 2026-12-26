// Package voice is the Media Control domain for community voice channels
// (GL-ADR-032). Rooms run on LiveKit; this package holds the rules LiveKit
// cannot: one interactive connection per user (fenced lease), seat caps, and
// the identity format that binds a LiveKit participant to an admission.
package voice

import (
	"errors"
	"fmt"
	"strconv"
	"strings"

	"github.com/google/uuid"
)

// Participant states.
const (
	StateConnecting = "CONNECTING"
	StateConnected  = "CONNECTED"
	StateLeft       = "LEFT"
	StateExpired    = "EXPIRED"
	StateRevoked    = "REVOKED"
)

// Active reports whether a participant holds a seat.
func Active(state string) bool { return state == StateConnecting || state == StateConnected }

// ContextCommunityVoice is a voice channel's room (Phase 1).
const ContextCommunityVoice = "COMMUNITY_VOICE"

// ContextBroadcastStage is a Live broadcast's host + cohost stage
// (GL-ADR-040, migration 00005); context_id is the broadcast id. Viewers watch
// HLS and never take a seat here.
const ContextBroadcastStage = "BROADCAST_STAGE"

// MaxStageSize caps stage publishers (CHECK chk_media_sessions_stage_limit).
const MaxStageSize = 8

// MaxStageViewers caps low-latency (WebRTC) viewers inside one stage room.
// Above it, Broadcast Control hands out LL-HLS only (the SFU is not a CDN).
const MaxStageViewers = 100

// StageRoomSize is the SFU room cap of a stage: seats, viewers, the Egress
// recorder and a little headroom for reconnects.
const StageRoomSize = MaxStageSize + MaxStageViewers + 4

// DefaultUserLimit applies when the channel has no user_limit (Community).
const DefaultUserLimit = 25

// Video sources (publish slots) and their default per-room caps (Rev3 §1:
// 8 camera publishers, 2 screen shares; owner-approved 2026-11-28).
const (
	SourceCamera     = "CAMERA"
	SourceScreen     = "SCREEN"
	DefaultMaxCamera = 8
	DefaultMaxScreen = 2
)

// ValidSource reports whether s is a video publish source.
func ValidSource(s string) bool { return s == SourceCamera || s == SourceScreen }

// MaxUserLimit is the absolute ceiling (Community CHECK 1..25). The SFU room
// is created with this cap; the channel's own limit is enforced by Media's
// seat count, which can change while a room is open.
const MaxUserLimit = 25

// RoomName is the opaque LiveKit room of one session generation. It never
// repeats: a closed room reopens with generation+1.
func RoomName(channelID uuid.UUID, generation int) string {
	return fmt.Sprintf("v-%s-%d", channelID, generation)
}

// Identity binds a LiveKit participant to one admission: the user and the
// lease fence it was issued under. A refreshed LiveKit token keeps the same
// identity, so the fence check survives token refresh (design Rev3 §5.4).
func Identity(userID uuid.UUID, fence int64) string {
	return "u:" + userID.String() + ":f:" + strconv.FormatInt(fence, 10)
}

// ErrBadIdentity is a malformed participant identity.
var ErrBadIdentity = errors.New("voice: bad identity")

// ParseIdentity reverses Identity.
func ParseIdentity(s string) (uuid.UUID, int64, error) {
	rest, ok := strings.CutPrefix(s, "u:")
	if !ok {
		return uuid.Nil, 0, ErrBadIdentity
	}
	user, fence, ok := strings.Cut(rest, ":f:")
	if !ok {
		return uuid.Nil, 0, ErrBadIdentity
	}
	id, err := uuid.Parse(user)
	if err != nil {
		return uuid.Nil, 0, ErrBadIdentity
	}
	n, err := strconv.ParseInt(fence, 10, 64)
	if err != nil || n < 1 {
		return uuid.Nil, 0, ErrBadIdentity
	}
	return id, n, nil
}

// EffectiveLimit is the seat cap of a channel.
func EffectiveLimit(userLimit *int) int {
	if userLimit == nil || *userLimit < 1 {
		return DefaultUserLimit
	}
	return *userLimit
}

// ViewerIdentity names a subscribe-only Live viewer in a stage room:
// "vw:<broadcast>:<user>:<nonce>". It never parses as a user identity
// ("u:…"), so the voice lease / fence rules never apply to it.
func ViewerIdentity(broadcastID, userID uuid.UUID, nonce string) string {
	return "vw:" + broadcastID.String() + ":" + userID.String() + ":" + nonce
}

// ParseViewerIdentity reverses ViewerIdentity.
func ParseViewerIdentity(s string) (broadcastID, userID uuid.UUID, err error) {
	rest, ok := strings.CutPrefix(s, "vw:")
	if !ok {
		return uuid.Nil, uuid.Nil, ErrBadIdentity
	}
	parts := strings.Split(rest, ":")
	if len(parts) != 3 || parts[2] == "" {
		return uuid.Nil, uuid.Nil, ErrBadIdentity
	}
	b, err1 := uuid.Parse(parts[0])
	u, err2 := uuid.Parse(parts[1])
	if err1 != nil || err2 != nil {
		return uuid.Nil, uuid.Nil, ErrBadIdentity
	}
	return b, u, nil
}

// AI purposes that may hold a capture identity (GL-ADR-062/064). Each
// purpose is a separate service with its own consent; one never reuses the
// other's grant.
const (
	AIPurposeInterpreter = "interpreter"
	AIPurposeVoiceMemory = "voice-memory"
)

// KnownAIPurpose reports a purpose Media mints capture tokens for.
func KnownAIPurpose(p string) bool {
	return p == AIPurposeInterpreter || p == AIPurposeVoiceMemory
}

// AIIdentity names a hidden, subscribe-only AI capture participant:
// "ai:<purpose>:<speech session id>". It never parses as a user or viewer
// identity, so no voice lease, seat or fence applies to it, and the RTC edge
// never admits it (the worker connects to the SFU on loopback).
func AIIdentity(purpose string, sessionID uuid.UUID) string {
	return "ai:" + purpose + ":" + sessionID.String()
}

// ParseAIIdentity reverses AIIdentity.
func ParseAIIdentity(s string) (purpose string, sessionID uuid.UUID, err error) {
	rest, ok := strings.CutPrefix(s, "ai:")
	if !ok {
		return "", uuid.Nil, ErrBadIdentity
	}
	purpose, id, ok := strings.Cut(rest, ":")
	if !ok || !KnownAIPurpose(purpose) {
		return "", uuid.Nil, ErrBadIdentity
	}
	sid, err := uuid.Parse(id)
	if err != nil {
		return "", uuid.Nil, ErrBadIdentity
	}
	return purpose, sid, nil
}
