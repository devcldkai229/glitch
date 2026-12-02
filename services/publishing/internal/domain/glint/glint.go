// Package glint holds the Glint rules (GL-ADR-038) with no I/O: origins and
// audiences, formats and their media shape, lifecycle transitions, reaction
// keys, comment and topic limits.
package glint

import (
	"errors"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
)

// Origins: immutable after the Glint is created.
const (
	OriginPersonal  = "PERSONAL"
	OriginCommunity = "COMMUNITY"
	OriginChannel   = "CHANNEL"
)

// Audiences per origin (CHECK chk_glints_audience).
const (
	AudienceOnlyMe    = "ONLY_ME"
	AudienceFollowers = "FOLLOWERS"
	AudienceFriends   = "FRIENDS"
	AudiencePublic    = "PUBLIC"
	AudienceMembers   = "MEMBERS"
	AudienceChannel   = "CHANNEL"
)

// Formats.
const (
	FormatText    = "TEXT"
	FormatPhoto   = "PHOTO"
	FormatGallery = "GALLERY"
	FormatVideo   = "VIDEO"
	FormatAudio   = "AUDIO"
	FormatPoll    = "POLL"
)

// Lifecycle states.
const (
	StateDraft            = "DRAFT"
	StateProcessing       = "PROCESSING" // publish requested, waiting for media READY
	StateFailedProcessing = "FAILED_PROCESSING"
	StatePublished        = "PUBLISHED"
	StateArchived         = "ARCHIVED"
	StateRemoved          = "REMOVED" // by a moderator (MANAGE_GLINTS)
	StateExpired          = "EXPIRED"
	StateDeleted          = "DELETED" // by the author
)

// Media kinds (publishing.media_assets.kind).
const (
	KindImage = "IMAGE"
	KindVideo = "VIDEO"
	KindAudio = "AUDIO"
)

// Limits.
const (
	MaxCaption       = 4000
	MaxTitle         = 200
	MaxAltText       = 1000
	MaxTopics        = 5
	MaxGallery       = 10
	MinPollOptions   = 2
	MaxPollOptions   = 4
	MaxPollLabel     = 120
	MaxComment       = 2000
	MaxPlacements    = 10
	MaxSignalHours   = 72
	MaxVideoSeconds  = 180
	MaxAudioSeconds  = 600
	MaxImageBytes    = 20 << 20
	MaxVideoBytes    = 500 << 20
	MaxAudioBytes    = 100 << 20
	DefaultPageLimit = 20
	MaxPageLimit     = 50
)

// Validation errors (mapped to 400 with a code by the HTTP adapter).
var (
	ErrOrigin   = errors.New("glint: invalid origin")
	ErrAudience = errors.New("glint: audience not allowed for this origin")
	ErrFormat   = errors.New("glint: invalid format")
	ErrMedia    = errors.New("glint: media does not match the format")
	ErrCaption  = errors.New("glint: caption or title too long, or empty text")
	ErrTopics   = errors.New("glint: invalid topics")
	ErrPoll     = errors.New("glint: invalid poll options")
	ErrExpiry   = errors.New("glint: invalid expiry")
	ErrState    = errors.New("glint: not allowed in the current state")
)

// AudienceAllowed reports whether audience fits origin.
func AudienceAllowed(origin, audience string) bool {
	switch origin {
	case OriginPersonal:
		return audience == AudienceOnlyMe || audience == AudienceFollowers || audience == AudienceFriends || audience == AudiencePublic
	case OriginCommunity:
		return audience == AudienceMembers || audience == AudiencePublic
	case OriginChannel:
		return audience == AudienceChannel
	}
	return false
}

// DefaultAudience is the audience when the composer sends none.
func DefaultAudience(origin string) string {
	switch origin {
	case OriginCommunity:
		return AudienceMembers
	case OriginChannel:
		return AudienceChannel
	}
	return AudiencePublic
}

// ValidFormat reports a known format.
func ValidFormat(f string) bool {
	switch f {
	case FormatText, FormatPhoto, FormatGallery, FormatVideo, FormatAudio, FormatPoll:
		return true
	}
	return false
}

// CheckMedia validates the media kinds a format needs.
func CheckMedia(format string, kinds []string) error {
	count := func(k string) int {
		n := 0
		for _, x := range kinds {
			if x == k {
				n++
			}
		}
		return n
	}
	ok := false
	switch format {
	case FormatText, FormatPoll:
		ok = len(kinds) == 0
	case FormatPhoto:
		ok = len(kinds) == 1 && count(KindImage) == 1
	case FormatGallery:
		ok = len(kinds) >= 2 && len(kinds) <= MaxGallery && count(KindImage) == len(kinds)
	case FormatVideo:
		ok = len(kinds) == 1 && count(KindVideo) == 1
	case FormatAudio:
		// An audio Glint may carry one cover image next to the track.
		ok = count(KindAudio) == 1 && len(kinds) <= 2 && count(KindImage) == len(kinds)-1
	}
	if !ok {
		return ErrMedia
	}
	return nil
}

// CheckText validates caption and title; a TEXT Glint needs a caption.
func CheckText(format, title, caption string) error {
	if utf8.RuneCountInString(caption) > MaxCaption || utf8.RuneCountInString(title) > MaxTitle {
		return ErrCaption
	}
	if format == FormatText && strings.TrimSpace(caption) == "" {
		return ErrCaption
	}
	return nil
}

var topicRE = regexp.MustCompile(`^[a-z0-9][a-z0-9_-]{0,63}$`)

// NormalizeTopics lowercases, dedupes and validates topic keys.
func NormalizeTopics(in []string) ([]string, error) {
	if len(in) > MaxTopics {
		return nil, ErrTopics
	}
	seen := map[string]bool{}
	out := make([]string, 0, len(in))
	for _, t := range in {
		t = strings.ToLower(strings.TrimSpace(strings.TrimPrefix(t, "#")))
		if !topicRE.MatchString(t) {
			return nil, ErrTopics
		}
		if !seen[t] {
			seen[t] = true
			out = append(out, t)
		}
	}
	return out, nil
}

// CheckPoll validates poll labels.
func CheckPoll(format string, labels []string) error {
	if format != FormatPoll {
		if len(labels) != 0 {
			return ErrPoll
		}
		return nil
	}
	if len(labels) < MinPollOptions || len(labels) > MaxPollOptions {
		return ErrPoll
	}
	for _, l := range labels {
		n := utf8.RuneCountInString(strings.TrimSpace(l))
		if n < 1 || n > MaxPollLabel {
			return ErrPoll
		}
	}
	return nil
}

// CheckExpiry: a Signal expires 1 h..72 h after now.
func CheckExpiry(expiresAt *time.Time, now time.Time) error {
	if expiresAt == nil {
		return nil
	}
	d := expiresAt.Sub(now)
	if d < time.Hour || d > MaxSignalHours*time.Hour {
		return ErrExpiry
	}
	return nil
}

// Editable reports whether the author may still edit a Glint.
func Editable(state string) bool {
	return state == StateDraft || state == StateFailedProcessing || state == StatePublished || state == StateProcessing
}

// Publishable reports whether publish may be requested.
func Publishable(state string) bool {
	return state == StateDraft || state == StateFailedProcessing
}

// Gone reports a terminal state that hides the Glint from everyone.
func Gone(state string) bool {
	return state == StateRemoved || state == StateDeleted || state == StateExpired
}

// Reaction keys (whitelist; a free-form key would be an injection vector in
// counters and UI).
var reactionKeys = map[string]bool{"like": true, "fire": true, "laugh": true, "wow": true, "sad": true, "clap": true}

// ValidReaction reports a known reaction key.
func ValidReaction(k string) bool { return reactionKeys[k] }

// ReactionKeys lists the whitelist in display order.
func ReactionKeys() []string { return []string{"like", "fire", "laugh", "wow", "sad", "clap"} }

// CheckComment validates a comment body.
func CheckComment(body string) error {
	n := utf8.RuneCountInString(strings.TrimSpace(body))
	if n < 1 || n > MaxComment {
		return ErrCaption
	}
	return nil
}

// Glint is one stored Glint.
type Glint struct {
	ID              uuid.UUID
	AuthorID        uuid.UUID
	Origin          string
	CommunityID     *uuid.UUID
	ChannelID       *uuid.UUID
	Format          string
	Title           *string
	Caption         string
	Audience        string
	Discoverable    bool
	AllowComments   bool
	State           string
	ModerationState string
	PublishedAt     *time.Time
	ExpiresAt       *time.Time
	ReactionCount   int64
	CommentCount    int64
	CreatedAt       time.Time
	UpdatedAt       time.Time
	Version         int64
	Topics          []string
	Media           []Media
	Poll            []PollOption
	// Relay (M4): immutable link to the Glint this one answers.
	ParentID   *uuid.UUID
	RootID     *uuid.UUID
	RelayKind  *string
	RelayDepth int
	AllowRelay bool
	AllowRemix bool
	// Drop-In call to action (M4): a voice room of the Glint's community.
	CTAType   *string
	CTATarget *uuid.UUID
}

// Relay kinds and limits (design §3.3).
const (
	RelayKindRelay = "RELAY" // an answer: own media only, links the parent
	RelayKindRemix = "REMIX" // may show the parent's media; needs allow_remix
	MaxRelayDepth  = 5
	CTAVoice       = "VOICE_CHANNEL"
	CTABroadcast   = "BROADCAST"
)

// ValidRelayKind reports a known relay kind.
func ValidRelayKind(k string) bool { return k == RelayKindRelay || k == RelayKindRemix }

// Media is one attached asset as stored on the Glint.
type Media struct {
	Position   int
	AssetID    uuid.UUID
	Kind       string
	State      string
	AltText    *string
	Width      *int
	Height     *int
	DurationMS *int
	PosterKey  *string
	Renditions []Rendition
}

// Rendition is one READY output of an asset.
type Rendition struct {
	Profile     string
	ObjectKey   string
	ContentType string
	Width       *int
	Height      *int
}

// PollOption is one poll answer with its vote count.
type PollOption struct {
	Position int
	Label    string
	Votes    int64
}

// Comment is one stored comment.
type Comment struct {
	ID         uuid.UUID
	GlintID    uuid.UUID
	AuthorID   uuid.UUID
	ParentID   *uuid.UUID
	Body       string
	State      string
	ReplyCount int
	CreatedAt  time.Time
	UpdatedAt  time.Time
	Version    int64
}
