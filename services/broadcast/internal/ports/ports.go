// Package ports are the boundaries of Broadcast Control.
package ports

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"

	"github.com/devcldkai229/glitch/services/broadcast/internal/domain/live"
)

// Store errors.
var (
	ErrNotFound = errors.New("ports: not found")
	ErrConflict = errors.New("ports: conflict")
	// ErrHostBusy: the host already has an active broadcast (uq_broadcasts_host_active).
	ErrHostBusy = errors.New("ports: host already live")
	// ErrCapacity: the platform already runs its maximum of concurrent broadcasts.
	ErrCapacity    = errors.New("ports: broadcast capacity reached")
	ErrInactive    = errors.New("ports: account not active")
	ErrUnavailable = errors.New("ports: authority unavailable")
)

// Role is a stage or moderation role.
// Restriction is one viewer's active chat ban (Until nil), chat timeout
// (Until set) or removal from the live (Kind WATCH).
type Restriction struct {
	UserID uuid.UUID
	Kind   string // CHAT | WATCH
	Action string // BAN_CHAT | TIMEOUT_CHAT | BAN_WATCH
	Until  *time.Time
	By     uuid.UUID
	At     time.Time
}

type Role struct {
	UserID    uuid.UUID
	Role      string
	State     string
	GrantedBy uuid.UUID
	CreatedAt time.Time
}

// Store is the broadcast schema.
type Store interface {
	// RecordShare counts one share (per sharer and channel) and returns the total.
	RecordShare(ctx context.Context, id, user uuid.UUID, channel string, now time.Time) (int64, error)
	Create(ctx context.Context, b live.Broadcast) error
	Get(ctx context.Context, id uuid.UUID) (live.Broadcast, error)
	GetByStreamKey(ctx context.Context, key string) (live.Broadcast, error)
	// StartGeneration: DRAFT → STARTING with generation+1, a fresh stream key
	// and secret hash, the stage room, and the output row (REQUESTED).
	// maxActive > 0 caps concurrent STARTING/LIVE/RECONNECTING broadcasts (ErrCapacity).
	StartGeneration(ctx context.Context, id uuid.UUID, version int64, streamKey string, secretHash []byte, room string, maxActive int, now time.Time) (live.Broadcast, error)
	// SetEgress records the Egress id of the generation's output.
	SetEgress(ctx context.Context, id uuid.UUID, generation int, egressID, state string, now time.Time) error
	// EgressOf returns the output's Egress id ("" when none).
	EgressOf(ctx context.Context, id uuid.UUID, generation int) (string, error)
	// MarkLive: STARTING / RECONNECTING → LIVE, fenced by generation; writes broadcast.started once.
	MarkLive(ctx context.Context, id uuid.UUID, generation int, now time.Time) (live.Broadcast, bool, error)
	// Finish moves a non-terminal broadcast to ENDED / FAILED / CANCELLED with
	// a reason and writes broadcast.ended; false when already terminal.
	Finish(ctx context.Context, id uuid.UUID, to, reason string, now time.Time) (live.Broadcast, bool, error)
	// Running lists STARTING / LIVE / RECONNECTING broadcasts (watcher).
	Running(ctx context.Context, limit int) ([]live.Broadcast, error)
	// ListLive: watchable broadcasts, newest live first; community filter optional.
	ListLive(ctx context.Context, community *uuid.UUID, discoverableOnly bool, limit int) ([]live.Broadcast, error)
	ListHost(ctx context.Context, host uuid.UUID, limit int) ([]live.Broadcast, error)
	Roles(ctx context.Context, id uuid.UUID) ([]Role, error)
	SetRole(ctx context.Context, id, user uuid.UUID, role, state string, by uuid.UUID, now time.Time) error
	// SetGifts / SetChat change live settings and write a moderation action row.
	SetGifts(ctx context.Context, id, actor uuid.UUID, on bool, now time.Time) (live.Broadcast, error)
	SetSlowMode(ctx context.Context, id, actor uuid.UUID, seconds int, now time.Time) (live.Broadcast, error)
	// WatchBans lists viewers removed from the broadcast (BAN_WATCH not lifted).
	WatchBans(ctx context.Context, id uuid.UUID) ([]uuid.UUID, error)
	// Moderate writes a chat action (BAN_CHAT, UNBAN_CHAT, TIMEOUT_CHAT).
	Moderate(ctx context.Context, id, actor, target uuid.UUID, action string, until *time.Time, now time.Time) error
	// Restrictions lists the viewers whose latest chat or watch action still
	// restricts them (chat ban, running timeout, removal from the live).
	Restrictions(ctx context.Context, id uuid.UUID, now time.Time) ([]Restriction, error)
	// ChatBanned reports an active ban / timeout of user.
	ChatBanned(ctx context.Context, id, user uuid.UUID, now time.Time) (bool, error)
	BumpPeak(ctx context.Context, id uuid.UUID, viewers int) error
	// ClaimThumbnail reserves the next grab of a broadcast's thumbnail when
	// the last claim is older than every (false: another replica has it or
	// it is fresh enough).
	ClaimThumbnail(ctx context.Context, id uuid.UUID, generation int, every time.Duration, now time.Time) (bool, error)
	// SaveThumbnail stores the grabbed JPEG.
	SaveThumbnail(ctx context.Context, id uuid.UUID, generation int, jpeg []byte, now time.Time) error
	// ThumbnailAt is when the stored thumbnail was taken (nil: none).
	ThumbnailAt(ctx context.Context, id uuid.UUID) (*time.Time, error)
	// Thumbnail returns the JPEG and its time (ErrNotFound when none).
	Thumbnail(ctx context.Context, id uuid.UUID) ([]byte, time.Time, error)
}

// Snapshots grabs one frame of a live stream from the origin (ffmpeg).
type Snapshots interface {
	// Frame returns a small JPEG of the stream at /live/<streamKey>/ read with grant.
	Frame(ctx context.Context, streamKey, grant string) ([]byte, error)
}

// Users is Identity.
type Users interface {
	Resolve(ctx context.Context, issuer, subject string) (uuid.UUID, error)
	Blocked(ctx context.Context, actor uuid.UUID, users []uuid.UUID) (map[uuid.UUID]bool, error)
	Following(ctx context.Context, viewer uuid.UUID, authors []uuid.UUID) (map[uuid.UUID]bool, error)
	Friends(ctx context.Context, a, b uuid.UUID) (bool, error)
}

// ChannelDecision is Community's answer for one channel.
type ChannelDecision struct {
	Allowed     bool
	CommunityID uuid.UUID
}

// Communities is Community, the authority for community and channel decisions.
type Communities interface {
	Channels(ctx context.Context, user uuid.UUID, channels []uuid.UUID, need []string) (map[uuid.UUID]ChannelDecision, error)
	Community(ctx context.Context, user, community uuid.UUID, need []string) (bool, error)
	Public(ctx context.Context, communities []uuid.UUID) (map[uuid.UUID]bool, error)
}

// StageSeat is what a host / cohost needs to publish to the stage.
type StageSeat struct {
	Token, URL, Room, Identity string
}

// Stage is Media Control's BROADCAST_STAGE session.
type Stage interface {
	Join(ctx context.Context, broadcast, user uuid.UUID, displayName string, idem uuid.UUID) (StageSeat, error)
	// Room returns the open stage room and how many are seated.
	Room(ctx context.Context, broadcast uuid.UUID) (string, int, error)
	Close(ctx context.Context, broadcast uuid.UUID) error
	// Watch mints a hidden, subscribe-only WebRTC viewer token for the open
	// stage room (ErrNotFound: no open stage).
	Watch(ctx context.Context, broadcast, user uuid.UUID) (url, token string, err error)
	// Kick drops a viewer's WebRTC connections and refuses its open tokens.
	Kick(ctx context.Context, broadcast, user uuid.UUID) error
}

// EgressStatus of a composite.
type EgressStatus struct {
	ID     string
	Active bool // starting or active
	Ended  bool // complete, failed or aborted
	Error  string
}

// Egress is LiveKit Egress (RoomComposite → RTMP).
type Egress interface {
	// portrait composites a 720x1280 frame (vertical broadcasts) instead of 1280x720.
	StartComposite(ctx context.Context, room, rtmpURL, layout string, portrait bool) (string, error)
	Stop(ctx context.Context, egressID string) error
	Status(ctx context.Context, egressID string) (EgressStatus, error)
}

// Origin probes the local HLS origin through the edge.
type Origin interface {
	// Playable reports whether the manifest of live/<key> serves media.
	Playable(ctx context.Context, streamKey, grant string) (bool, error)
	// Playlist reads one playlist through the edge (path like /live/<key>/540p/index.m3u8).
	Playlist(ctx context.Context, path, grant string) (string, int, error)
}

// LiveBus publishes control frames to the live lane (rt:live:{broadcast}).
type LiveBus interface {
	Publish(ctx context.Context, broadcast uuid.UUID, frame map[string]any) error
	// Viewers sums the live lane's per-node viewer counters.
	Viewers(ctx context.Context, broadcast uuid.UUID) (int, error)
}
