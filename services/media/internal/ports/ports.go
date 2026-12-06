// Package ports are the boundaries of Media Control.
package ports

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"
)

var (
	// ErrNotFound: no such row.
	ErrNotFound = errors.New("ports: not found")
	// ErrRoomFull: the voice channel has no free seat.
	ErrRoomFull = errors.New("ports: room full")
	// ErrInactive: the account is unknown or not ACTIVE.
	ErrInactive = errors.New("ports: inactive user")
	// ErrStaleIdempotency: the key was used for an admission that has ended.
	ErrStaleIdempotency = errors.New("ports: idempotency key already used")
	// ErrSourceFull: the room already has the maximum number of this video source.
	ErrSourceFull = errors.New("ports: video source full")
)

// UserResolver maps a verified (issuer, subject) to an ACTIVE Identity user.
type UserResolver interface {
	Resolve(ctx context.Context, issuer, subject string) (uuid.UUID, error)
}

// Decision is Community's authz answer for one channel.
type Decision struct {
	Allowed     bool
	CommunityID uuid.UUID
	ChannelType string
	State       string
	Missing     []string
}

// Authz asks Community (the ACL authority).
type Authz interface {
	Check(ctx context.Context, userID, channelID uuid.UUID, need []string) (Decision, error)
	CheckBatch(ctx context.Context, userID uuid.UUID, channelIDs []uuid.UUID, need []string) (map[uuid.UUID]bool, error)
	// UserLimit is the channel's seat cap (nil = default). fresh skips the
	// short cache (used once after a ROOM_FULL, so a raised limit applies at once).
	UserLimit(ctx context.Context, channelID uuid.UUID, fresh bool) (*int, error)
	// GuestVisible keeps the channels a guest of a PUBLIC community may see
	// (Discover "Live now"): channel id → community id in, visible ids out.
	GuestVisible(ctx context.Context, channels map[uuid.UUID]uuid.UUID) (map[uuid.UUID]bool, error)
	// CanModerate asks whether actor outranks target in the community's role
	// hierarchy (the owner outranks everyone and is outranked by nobody).
	CanModerate(ctx context.Context, actorID, targetID, communityID uuid.UUID) (bool, error)
}

// Occupancy is the live state of one voice room (counts only, no identities).
type Occupancy struct {
	ChannelID    uuid.UUID
	CommunityID  uuid.UUID
	Participants int
	Cameras      int
	Screens      int
	UserLimit    int
	ActiveSince  time.Time
}

// Session is an open room of a voice channel.
type Session struct {
	ID          uuid.UUID
	ChannelID   uuid.UUID
	CommunityID uuid.UUID
	Generation  int
	RoomName    string
	State       string
	UserLimit   int
	// ActiveSince: the current conversation started (call timer).
	ActiveSince time.Time
}

// Participant is one admission.
type Participant struct {
	ID         uuid.UUID
	SessionID  uuid.UUID
	ChannelID  uuid.UUID
	RoomName   string
	UserID     uuid.UUID
	Fence      int64
	Identity   string
	State      string
	CanSpeak   bool
	SelfMute   bool
	SelfDeaf   bool
	ServerMute bool
	ServerDeaf bool
	// Camera / Screen: the participant holds a publish slot for that source.
	Camera bool
	Screen bool
	// RoomActiveSince is the session's ActiveSince (carried for the call timer).
	RoomActiveSince time.Time
	JoinedAt        *time.Time
	CreatedAt       time.Time
	// ContextType: COMMUNITY_VOICE or BROADCAST_STAGE (Broadcast Control owns stage roles).
	ContextType string
}

// SlotRef is one publish slot with its participant (reconciler).
type SlotRef struct {
	Participant Participant
	Source      string
	CreatedAt   time.Time
}

// JoinInput is one admission request.
type JoinInput struct {
	// ContextType is COMMUNITY_VOICE (default) or BROADCAST_STAGE; ChannelID
	// is then the context id (the channel, or the broadcast).
	ContextType    string
	UserID         uuid.UUID
	ChannelID      uuid.UUID
	CommunityID    uuid.UUID
	UserLimit      int
	CanSpeak       bool
	IdempotencyKey uuid.UUID
	Now            time.Time
}

// JoinResult is a committed admission plus what changed around it.
type JoinResult struct {
	Session     Session
	Participant Participant
	// Replaced is the user's previous admission (another channel or tab), now REVOKED.
	Replaced *Participant
	// NewSession: the room was (re)opened by this join (create it at the SFU).
	NewSession bool
	Replayed   bool
}

// Store is the media schema.
type Store interface {
	Join(ctx context.Context, in JoinInput) (JoinResult, error)
	// Leave ends the user's active admission (if any) with reason.
	Leave(ctx context.Context, userID uuid.UUID, state, reason string, now time.Time) (*Participant, error)
	// EndByIdentity ends one admission named by its LiveKit identity when it is
	// still the active one (webhook participant_left, reconcile, moderation).
	EndByIdentity(ctx context.Context, sessionRoom, identity, state, reason string, now time.Time) (*Participant, error)
	MarkConnected(ctx context.Context, room, identity, sid string, now time.Time) (*Participant, error)
	SetSelfState(ctx context.Context, userID uuid.UUID, selfMute, selfDeaf bool) (*Participant, error)
	SetServerState(ctx context.Context, sessionID, actorID, targetID uuid.UUID, mute, deaf *bool, action string, now time.Time) (*Participant, error)
	ActiveByUser(ctx context.Context, userID uuid.UUID) (*Participant, error)
	// AdmissionValid: identity is the user's current lease fence and still active.
	AdmissionValid(ctx context.Context, userID uuid.UUID, fence int64, room string) (bool, error)
	OpenSession(ctx context.Context, channelID uuid.UUID) (*Session, error)
	Rosters(ctx context.Context, channelIDs []uuid.UUID) (map[uuid.UUID][]Participant, error)
	// StageParticipants lists the active seats of a broadcast's open stage.
	StageParticipants(ctx context.Context, broadcastID uuid.UUID) ([]Participant, error)
	// Reconciler.
	StaleConnecting(ctx context.Context, olderThan time.Time, limit int) ([]Participant, error)
	ConnectedSample(ctx context.Context, limit int) ([]Participant, error)
	CloseEmpty(ctx context.Context, emptySince time.Time, limit int, now time.Time) ([]Session, error)
	RecordWebhook(ctx context.Context, eventID, eventType string) (bool, error)
	RecordDisconnect(ctx context.Context, sessionID, actorID, targetID uuid.UUID, now time.Time) error

	// Video publish slots (Phase 2). ReservePublish is idempotent and counts
	// the room's slots of that source under the session lock (ErrSourceFull).
	ReservePublish(ctx context.Context, userID uuid.UUID, source string, limit int, now time.Time) (*Participant, error)
	// ReleasePublish drops the caller's slot; released=false when there was none.
	ReleasePublish(ctx context.Context, userID uuid.UUID, source string) (p *Participant, released bool, err error)
	// ReleaseByIdentity drops a slot created before `before` (webhook track_unpublished).
	ReleaseByIdentity(ctx context.Context, room, identity, source string, before time.Time) (*Participant, error)
	// StopSource is a moderator's stop-camera / stop-screen plus its audit row.
	StopSource(ctx context.Context, sessionID, actorID, targetID uuid.UUID, source, action string, now time.Time) (*Participant, error)
	// ParticipantByIdentity is the active admission behind a LiveKit identity (nil when none).
	ParticipantByIdentity(ctx context.Context, room, identity string) (*Participant, error)
	// OldSlots are slots created before olderThan (checked against the SFU).
	OldSlots(ctx context.Context, olderThan time.Time, limit int) ([]SlotRef, error)

	// Occupancy of open rooms: for these channels, or (channelIDs nil) the
	// busiest open rooms platform-wide, at most limit.
	Occupancy(ctx context.Context, channelIDs []uuid.UUID, limit int) ([]Occupancy, error)
}

// Grants is what the SFU lets one participant do (LiveKit permissions).
type Grants struct {
	Speak  bool // microphone
	Hear   bool // subscribe
	Camera bool
	Screen bool // screen share video + audio
}

// Rooms is the SFU (LiveKit RoomService), always called outside transactions.
type Rooms interface {
	EnsureRoom(ctx context.Context, room string, maxParticipants int) error
	RemoveParticipant(ctx context.Context, room, identity string) error
	// SetPermission applies the full grant set at the SFU: removing a source
	// stops it (LiveKit unpublishes it; a live mic is muted).
	SetPermission(ctx context.Context, room, identity string, g Grants) error
	DeleteRoom(ctx context.Context, room string) error
	ListIdentities(ctx context.Context, room string) (map[string]string, error) // identity → sid
	// ListVideo is identity → published video sources ("CAMERA", "SCREEN").
	ListVideo(ctx context.Context, room string) (map[string]map[string]bool, error)
}

// Tokens signs participant tokens and verifies them at the RTC edge.
type Tokens interface {
	Participant(room, identity, name string, canSpeak bool, ttl time.Duration) (string, error)
	// Stage mints a Live stage token: microphone, camera and screen share.
	Stage(room, identity, name string, ttl time.Duration) (string, error)
	// Viewer mints a hidden, subscribe-only Live viewer token (no publish, no data).
	Viewer(room, identity string, ttl time.Duration) (string, error)
	// Verify checks signature and expiry and returns identity + room.
	Verify(token string) (identity, room string, err error)
}

// RosterEvent is one voice.state change for rt:ch:{channel}.
type RosterEvent struct {
	ChannelID  uuid.UUID
	UserID     uuid.UUID
	State      string
	SelfMute   bool
	SelfDeaf   bool
	ServerMute bool
	ServerDeaf bool
	CanSpeak   bool
	Camera     bool
	Screen     bool
	// RoomActiveSince is when the room's current conversation started.
	RoomActiveSince time.Time
	// Fence orders a user's admissions: a late event of an older connection
	// (lower fence) must not remove the newer one from a roster.
	Fence int64
}

// Publisher pushes ephemeral roster deltas to Realtime (Redis PUBLISH).
type Publisher interface {
	Publish(ctx context.Context, ev RosterEvent)
}
