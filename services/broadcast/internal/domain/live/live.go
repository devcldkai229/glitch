// Package live is the GLITCH Live broadcast model (GL-ADR-040): lifecycle,
// generation fence, audience rules and the origin credentials.
package live

import (
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"errors"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
)

// States (CHECK chk_broadcasts_state).
const (
	StateDraft        = "DRAFT"
	StateStarting     = "STARTING"
	StateLive         = "LIVE"
	StateReconnecting = "RECONNECTING"
	StateEnding       = "ENDING"
	StateEnded        = "ENDED"
	StateFailed       = "FAILED"
	StateCancelled    = "CANCELLED"
)

// Origins and audiences (CHECK chk_broadcasts_audience).
const (
	OriginPersonal  = "PERSONAL"
	OriginCommunity = "COMMUNITY"
	OriginChannel   = "CHANNEL"

	AudiencePublic    = "PUBLIC"
	AudienceFollowers = "FOLLOWERS"
	AudienceFriends   = "FRIENDS"
	AudienceMembers   = "MEMBERS"
	AudienceChannel   = "CHANNEL"
)

// Timings of the start sequence and the grants.
const (
	// StartTimeout: no playable manifest by then → FAILED (Egress or the origin is down).
	StartTimeout = 90 * time.Second
	// GrantTTL: a playback grant opens the HLS reads for this long; the player renews it.
	GrantTTL = 10 * time.Minute
	// TicketTTL: a live-lane ticket must be used this soon.
	TicketTTL = 60 * time.Second
	MaxTitle  = 140
	MaxStage  = 8
)

// Errors of the model.
var (
	ErrTransition = errors.New("live: transition not allowed")
	ErrOrigin     = errors.New("live: origin and its ids do not match")
	ErrAudience   = errors.New("live: audience not allowed for this origin")
	ErrTitle      = errors.New("live: title must be 1..140 characters")
)

// Broadcast is one Live, as stored.
type Broadcast struct {
	ID                uuid.UUID
	HostID            uuid.UUID
	Origin            string
	CommunityID       *uuid.UUID
	ChannelID         *uuid.UUID
	Title             string
	TopicKey          *string
	Orientation       string
	Audience          string
	Discoverable      bool
	GiftsEnabled      bool
	ChatMode          string
	SlowModeSeconds   int
	State             string
	RecordingPolicy   string
	Generation        int
	StreamKey         string
	PublishSecretHash []byte
	StageRoom         *string
	StartedAt         *time.Time
	LiveAt            *time.Time
	EndedAt           *time.Time
	EndReason         *string
	FailureCode       *string
	PeakViewers       int
	ShareCount        int64
	CreatedAt         time.Time
	UpdatedAt         time.Time
	Version           int64
}

// GiftsAllowed: only a vertical (PORTRAIT) live takes gifts; a landscape
// live never shows the gift tray and Commerce refuses gifts to it.
func GiftsAllowed(orientation string) bool { return orientation == "PORTRAIT" }

// GiftsOn is whether viewers can send gifts now (host switch and orientation).
func (b Broadcast) GiftsOn() bool { return b.GiftsEnabled && GiftsAllowed(b.Orientation) }

// Active reports a broadcast that holds the host's single active slot.
func Active(state string) bool {
	return state == StateStarting || state == StateLive || state == StateReconnecting || state == StateEnding
}

// Watchable reports a broadcast viewers can play.
func Watchable(state string) bool { return state == StateLive || state == StateReconnecting }

// Terminal reports a finished broadcast.
func Terminal(state string) bool {
	return state == StateEnded || state == StateFailed || state == StateCancelled
}

var transitions = map[string][]string{
	StateDraft:        {StateStarting, StateCancelled},
	StateStarting:     {StateLive, StateEnding, StateFailed},
	StateLive:         {StateReconnecting, StateEnding, StateFailed},
	StateReconnecting: {StateLive, StateEnding, StateFailed},
	StateEnding:       {StateEnded, StateFailed},
}

// CanTransition is the lifecycle (design §7): DRAFT → STARTING → LIVE ↔
// RECONNECTING → ENDING → ENDED; FAILED from any running state; a DRAFT may
// be CANCELLED. Terminal states never move.
func CanTransition(from, to string) bool {
	for _, s := range transitions[from] {
		if s == to {
			return true
		}
	}
	return false
}

// AudienceAllowed mirrors chk_broadcasts_audience.
func AudienceAllowed(origin, audience string) bool {
	switch origin {
	case OriginPersonal:
		return audience == AudienceFollowers || audience == AudienceFriends || audience == AudiencePublic
	case OriginCommunity:
		return audience == AudienceMembers || audience == AudiencePublic
	case OriginChannel:
		return audience == AudienceChannel
	}
	return false
}

// MaxTopic bounds a topic key ("gaming", "gaming.rpg", "learning.astronomy").
const MaxTopic = 48

var topicKey = regexp.MustCompile(`^[a-z]+(\.[a-z0-9-]+)?$`)

// ErrTopic: not a taxonomy key.
var ErrTopic = errors.New("live: topic must be a taxonomy key like gaming or gaming.rpg")

// CheckTopic validates an optional topic key (nil when empty). Keys follow
// the GLITCH topic taxonomy: a category, optionally ".<topic>".
func CheckTopic(s string) (*string, error) {
	s = strings.TrimSpace(s)
	if s == "" {
		return nil, nil
	}
	if len(s) > MaxTopic || !topicKey.MatchString(s) {
		return nil, ErrTopic
	}
	return &s, nil
}

// ThumbnailEvery is how often a live broadcast's discovery thumbnail is refreshed.
const ThumbnailEvery = 30 * time.Second

// CheckTitle trims and validates a title.
func CheckTitle(title string) (string, error) {
	t := strings.TrimSpace(title)
	if t == "" || utf8.RuneCountInString(t) > MaxTitle {
		return "", ErrTitle
	}
	return t, nil
}

func random(n int) string {
	b := make([]byte, n)
	if _, err := rand.Read(b); err != nil {
		panic(err)
	}
	return base64.RawURLEncoding.EncodeToString(b)
}

// NewStreamKey is the origin path segment (live/<key>): random, never the
// broadcast id, rotated every generation. Matches the MediaMTX path regex.
func NewStreamKey() string { return random(24) }

// NewPublishSecret returns the encoder's secret and its SHA-256 (only the
// hash is stored).
func NewPublishSecret() (string, []byte) {
	s := random(32)
	h := sha256.Sum256([]byte(s))
	return s, h[:]
}

// SecretMatches compares a presented secret with the stored hash in constant time.
func SecretMatches(secret string, hash []byte) bool {
	if secret == "" || len(hash) != sha256.Size {
		return false
	}
	h := sha256.Sum256([]byte(secret))
	return subtle.ConstantTimeCompare(h[:], hash) == 1
}
