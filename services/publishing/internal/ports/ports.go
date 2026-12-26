// Package ports are Publishing's boundaries: its own store, the authorities
// it asks (Identity, Community) and object storage.
package ports

import (
	"context"
	"errors"
	"time"

	"github.com/devcldkai229/glitch/services/publishing/internal/domain/glint"
	"github.com/google/uuid"
)

// Store sentinels.
var (
	ErrNotFound = errors.New("ports: not found")
	ErrConflict = errors.New("ports: version conflict")
	ErrLimit    = errors.New("ports: limit reached")
	ErrInactive = errors.New("ports: account not active")
	// ErrUnavailable: an authority could not answer; callers fail closed.
	ErrUnavailable = errors.New("ports: authority unavailable")
)

// NewGlint is a draft to create.
type NewGlint struct {
	ID            uuid.UUID
	AuthorID      uuid.UUID
	Origin        string
	CommunityID   *uuid.UUID
	ChannelID     *uuid.UUID
	Format        string
	Title         *string
	Caption       string
	Audience      string
	Discoverable  bool
	AllowComments bool
	ExpiresAt     *time.Time
	Topics        []string
	Media         []NewMedia
	Poll          []string
	Now           time.Time
	ParentID      *uuid.UUID
	RootID        *uuid.UUID
	RelayKind     *string
	RelayDepth    int
	AllowRelay    bool
	AllowRemix    bool
	CTAType       *string
	CTATarget     *uuid.UUID
}

// NewMedia attaches an owned asset at a position.
type NewMedia struct {
	AssetID uuid.UUID
	AltText *string
}

// GlintPatch edits caption/title/topics/discoverable (optimistic version).
type GlintPatch struct {
	Title         *string
	Caption       *string
	Topics        []string // nil: unchanged
	Discoverable  *bool
	AllowComments *bool
	AllowRelay    *bool
	AllowRemix    *bool
	ClearTitle    bool
}

// Mine is what one viewer did on a page of Glints.
type Mine struct {
	Reactions map[uuid.UUID][]string
	Bookmarks map[uuid.UUID]bool
	Votes     map[uuid.UUID]int
}

// ListQuery is one surface list, keyset on (published_at DESC, id DESC).
type ListQuery struct {
	Limit  int
	Before *Cursor
}

// Cursor is a keyset position.
type Cursor struct {
	At time.Time
	ID uuid.UUID
}

// Asset is one uploaded source file.
type Asset struct {
	ID            uuid.UUID
	OwnerID       uuid.UUID
	Kind          string
	State         string
	ContentType   string
	SizeBytes     int64
	QuarantineKey string
	Revision      int
	Width         *int
	Height        *int
	DurationMS    *int
	PosterKey     *string
	FailureCode   *string
	CreatedAt     time.Time
}

// Job is one leased processing job.
type Job struct {
	ID       uuid.UUID
	AssetID  uuid.UUID
	Revision int
	Type     string
	Attempts int
	Fence    int64
}

// ProbeResult is what the scan step learned about a file.
type ProbeResult struct {
	ContentType string
	Width       *int
	Height      *int
	DurationMS  *int
}

// RenditionOut is one transcoder output to record.
type RenditionOut struct {
	Profile     string
	Codec       string
	ObjectKey   string
	ContentType string
	Width       *int
	Height      *int
	DurationMS  *int
	Bitrate     *int
	SizeBytes   int64
	SHA256      string
}

// Placement is one active pin / feature.
type Placement struct {
	ID          uuid.UUID
	GlintID     uuid.UUID
	SurfaceType string
	SurfaceID   uuid.UUID
	PlacedBy    uuid.UUID
	Rank        int
	PlacedAt    time.Time
}

// Store is publishing.* (pgx). Every state change commits its outbox row in
// the same transaction.
type Store interface {
	CreateGlint(ctx context.Context, g NewGlint) (glint.Glint, error)
	GetGlint(ctx context.Context, id uuid.UUID) (glint.Glint, error)
	GetGlints(ctx context.Context, ids []uuid.UUID) ([]glint.Glint, error)
	PatchGlint(ctx context.Context, id uuid.UUID, version int64, p GlintPatch, now time.Time) (glint.Glint, error)
	// RequestPublish moves DRAFT/FAILED_PROCESSING to PUBLISHED when every
	// asset is READY, else to PROCESSING (the worker publishes later).
	RequestPublish(ctx context.Context, id uuid.UUID, version int64, now time.Time) (glint.Glint, error)
	SetGone(ctx context.Context, id uuid.UUID, state string, actor uuid.UUID, now time.Time) (glint.Glint, error)

	ListPersonal(ctx context.Context, author uuid.UUID, audiences []string, q ListQuery) ([]uuid.UUID, error)
	ListCommunity(ctx context.Context, community uuid.UUID, audiences []string, q ListQuery) ([]uuid.UUID, error)
	// ListChannels merges per-channel keyset reads (one LATERAL per channel).
	ListChannels(ctx context.Context, channels []uuid.UUID, q ListQuery) ([]uuid.UUID, error)
	ListDiscoverable(ctx context.Context, q ListQuery) ([]uuid.UUID, error)
	// ListRelays: published children of a Glint (idx_glints_parent_published).
	ListRelays(ctx context.Context, parent uuid.UUID, q ListQuery) ([]uuid.UUID, error)
	// ListByAuthors: published PERSONAL Glints of authors (Following Flow).
	ListByAuthors(ctx context.Context, authors []uuid.UUID, q ListQuery) ([]uuid.UUID, error)
	// ExpireSignals moves due Signals to EXPIRED with an outbox event; returns how many.
	ExpireSignals(ctx context.Context, now time.Time, limit int) (int, error)
	ListAuthorStudio(ctx context.Context, author uuid.UUID, states []string, q ListQuery) ([]uuid.UUID, error)

	CreateAsset(ctx context.Context, a Asset) error
	GetAsset(ctx context.Context, id uuid.UUID) (Asset, error)
	// CompleteUpload marks an owned PENDING_UPLOAD asset UPLOADED and queues its SCAN job.
	CompleteUpload(ctx context.Context, id, owner uuid.UUID, size int64, now time.Time) (Asset, error)

	ClaimJob(ctx context.Context, worker string, lease time.Duration, now time.Time) (Job, bool, error)
	// ScanDone records the probe and queues TRANSCODE (fenced).
	ScanDone(ctx context.Context, j Job, p ProbeResult, now time.Time) error
	// TranscodeDone stores renditions, marks the asset READY and publishes
	// every PROCESSING Glint whose assets are now all READY (fenced).
	TranscodeDone(ctx context.Context, j Job, outs []RenditionOut, posterKey *string, now time.Time) error
	// JobFailed retries with backoff or fails the asset (and its waiting Glints).
	JobFailed(ctx context.Context, j Job, code string, retry bool, now time.Time) error

	SetReaction(ctx context.Context, glintID, user uuid.UUID, key string, on bool) (int64, error)
	// Mine is the viewer's own reactions, bookmarks and poll votes on ids.
	Mine(ctx context.Context, user uuid.UUID, ids []uuid.UUID) (Mine, error)
	SetBookmark(ctx context.Context, glintID, user uuid.UUID, on bool) error
	ListBookmarks(ctx context.Context, user uuid.UUID, q ListQuery) ([]uuid.UUID, error)
	Vote(ctx context.Context, glintID, user uuid.UUID, position int) error

	AddComment(ctx context.Context, c glint.Comment) (glint.Comment, error)
	GetComment(ctx context.Context, id uuid.UUID) (glint.Comment, error)
	ListComments(ctx context.Context, glintID uuid.UUID, parent *uuid.UUID, q ListQuery) ([]glint.Comment, error)
	DeleteComment(ctx context.Context, id uuid.UUID, state string, now time.Time) error

	Place(ctx context.Context, p Placement, now time.Time) (Placement, bool, error)
	Unplace(ctx context.Context, surfaceType string, surfaceID, glintID, actor uuid.UUID, now time.Time) error
	Placements(ctx context.Context, surfaceType string, surfaceID uuid.UUID) ([]Placement, error)

	Hide(ctx context.Context, user uuid.UUID, targetType string, target uuid.UUID) error
	Hidden(ctx context.Context, user uuid.UUID) (glints, authors map[uuid.UUID]bool, err error)
}

// Users is Identity: who the caller is and the social graph.
type Users interface {
	Resolve(ctx context.Context, issuer, subject string) (uuid.UUID, error)
	// Blocked returns users blocked in either direction with actor.
	Blocked(ctx context.Context, actor uuid.UUID, users []uuid.UUID) (map[uuid.UUID]bool, error)
	// Following filters authors to those viewer follows (ACCEPTED).
	Following(ctx context.Context, viewer uuid.UUID, authors []uuid.UUID) (map[uuid.UUID]bool, error)
	Friends(ctx context.Context, a, b uuid.UUID) (bool, error)
	// FollowingIDs lists up to MaxFollowees users viewer follows (ACCEPTED).
	FollowingIDs(ctx context.Context, viewer uuid.UUID) ([]uuid.UUID, error)
}

// MaxFollowees bounds the Following Flow's author set.
const MaxFollowees = 500

// ChannelDecision is Community's answer for one channel.
type ChannelDecision struct {
	Allowed     bool
	CommunityID uuid.UUID
}

// Communities is Community: the authority for every community/channel decision.
type Communities interface {
	// Channels evaluates need on up to 100 channels for user.
	Channels(ctx context.Context, user uuid.UUID, channels []uuid.UUID, need []string) (map[uuid.UUID]ChannelDecision, error)
	// Community evaluates need at community level (need empty: active member).
	Community(ctx context.Context, user, community uuid.UUID, need []string) (bool, error)
	// Readable lists channels of a community (optionally one category) user may read.
	Readable(ctx context.Context, user, community uuid.UUID, category *uuid.UUID) ([]uuid.UUID, error)
	// Public filters to ACTIVE, PUBLIC communities.
	Public(ctx context.Context, communities []uuid.UUID) (map[uuid.UUID]bool, error)
}

// Collection is a Collab or a Trail (design §3.3).
type Collection struct {
	ID          uuid.UUID
	OwnerID     uuid.UUID
	Kind        string
	Title       string
	Description string
	Visibility  string
	State       string
	CreatedAt   time.Time
	UpdatedAt   time.Time
	Version     int64
}

// Contributor of a Collab.
type Contributor struct {
	UserID    uuid.UUID
	State     string
	InvitedBy uuid.UUID
	CreatedAt time.Time
}

// CollectionItem is one Glint in a collection.
type CollectionItem struct {
	GlintID   uuid.UUID
	Position  int
	State     string
	AddedBy   uuid.UUID
	Milestone *string
	CreatedAt time.Time
}

// Collection limits.
const (
	MaxCollectionItems   = 50
	MaxCollectionPeople  = 20
	MaxCollectionsListed = 50
)

// Collections stores Collabs and Trails. Writes that count (items,
// contributors) lock the collection row first, so caps hold under concurrency.
type Collections interface {
	CreateCollection(ctx context.Context, c Collection) error
	// GetCollection returns an ACTIVE collection (ErrNotFound otherwise).
	GetCollection(ctx context.Context, id uuid.UUID) (Collection, error)
	ListCollections(ctx context.Context, owner uuid.UUID) ([]Collection, error)
	// Joined lists ACTIVE collections where user is a contributor in one of states.
	Joined(ctx context.Context, user uuid.UUID, states []string) ([]Collection, error)
	PatchCollection(ctx context.Context, id uuid.UUID, version int64, title, description, visibility *string, now time.Time) (Collection, error)
	DeleteCollection(ctx context.Context, id uuid.UUID, now time.Time) error
	Contributors(ctx context.Context, id uuid.UUID) ([]Contributor, error)
	// Invite adds or re-invites user (cap MaxCollectionPeople INVITED+ACTIVE).
	Invite(ctx context.Context, id, user, by uuid.UUID, now time.Time) error
	// SetContributor moves user from one of from to to; false when no row matched.
	SetContributor(ctx context.Context, id, user uuid.UUID, from []string, to string, now time.Time) (bool, error)
	Items(ctx context.Context, id uuid.UUID) ([]CollectionItem, error)
	// AddItem appends (cap MaxCollectionItems); ErrConflict when already in.
	AddItem(ctx context.Context, id uuid.UUID, it CollectionItem, now time.Time) error
	// UpdateItem sets any of state / milestone / position (nil: unchanged).
	UpdateItem(ctx context.Context, id, glintID uuid.UUID, state *string, milestone *string, clearMilestone bool, position *int, now time.Time) error
	RemoveItem(ctx context.Context, id, glintID uuid.UUID) error
	// RemoveItemsBy drops every item user added (they left the Collab).
	RemoveItemsBy(ctx context.Context, id, user uuid.UUID) error
}

// Discovery ranks Glints (Community discovery read model). Ids only: the
// caller re-checks every one against the viewer.
type Discovery interface {
	TrendingGlints(ctx context.Context, limit int) ([]uuid.UUID, error)
}

// Objects is LocalStack S3 (quarantine + assets buckets).
type Objects interface {
	PresignUpload(ctx context.Context, key, contentType string, size int64) (string, error)
	HeadUpload(ctx context.Context, key string) (int64, error)
	PresignAsset(ctx context.Context, key, contentType string, ttl time.Duration) (string, error)
}
