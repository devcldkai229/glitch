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
	JoinedAt   *time.Time
	CreatedAt  time.Time
}

// JoinInput is one admission request.
type JoinInput struct {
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
	// Reconciler.
	StaleConnecting(ctx context.Context, olderThan time.Time, limit int) ([]Participant, error)
	ConnectedSample(ctx context.Context, limit int) ([]Participant, error)
	CloseEmpty(ctx context.Context, emptySince time.Time, limit int, now time.Time) ([]Session, error)
	RecordWebhook(ctx context.Context, eventID, eventType string) (bool, error)
	RecordDisconnect(ctx context.Context, sessionID, actorID, targetID uuid.UUID, now time.Time) error
}

// Rooms is the SFU (LiveKit RoomService), always called outside transactions.
type Rooms interface {
	EnsureRoom(ctx context.Context, room string, maxParticipants int) error
	RemoveParticipant(ctx context.Context, room, identity string) error
	// SetPermission applies server mute/deafen at the SFU: canSpeak gates the
	// microphone source, canHear gates subscribing (and mutes the live mic track).
	SetPermission(ctx context.Context, room, identity string, canSpeak, canHear bool) error
	DeleteRoom(ctx context.Context, room string) error
	ListIdentities(ctx context.Context, room string) (map[string]string, error) // identity → sid
}

// Tokens signs participant tokens and verifies them at the RTC edge.
type Tokens interface {
	Participant(room, identity, name string, canSpeak bool, ttl time.Duration) (string, error)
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
	// Fence orders a user's admissions: a late event of an older connection
	// (lower fence) must not remove the newer one from a roster.
	Fence int64
}

// Publisher pushes ephemeral roster deltas to Realtime (Redis PUBLISH).
type Publisher interface {
	Publish(ctx context.Context, ev RosterEvent)
}
