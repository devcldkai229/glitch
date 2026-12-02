// Package ports declares what the cosmetics use cases need from the outside.
package ports

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"time"

	"github.com/devcldkai229/glitch/services/cosmetics/internal/catalog"
	domain "github.com/devcldkai229/glitch/services/cosmetics/internal/domain/cosmetics"
	"github.com/google/uuid"
)

var (
	// ErrNotFound: no such row.
	ErrNotFound = errors.New("ports: not found")
	// ErrInactive: the account is unknown or not ACTIVE.
	ErrInactive = errors.New("ports: inactive user")
	// ErrConflict: optimistic version mismatch.
	ErrConflict = errors.New("ports: version conflict")
	// ErrInvalid: stored rows reject a designer change (unknown slug, wrong
	// state, asset no longer in the library).
	ErrInvalid = errors.New("ports: invalid change")
)

// UserResolver maps a verified (issuer, subject) to an ACTIVE Identity user.
type UserResolver interface {
	Resolve(ctx context.Context, issuer, subject string) (uuid.UUID, error)
}

// CatalogItem is one published item with its current revision.
type CatalogItem struct {
	ID         uuid.UUID
	Slug       string
	Kind       string
	Collection string
	Rarity     string
	NameEN     string
	NameVI     string
	Status     string
	Revision   int
	Render     json.RawMessage
	Slots      []string
	SortOrder  int
	Origin     string
}

// CatalogCollection is a themed group of items.
type CatalogCollection struct {
	Slug          string
	Theme         string
	NameEN        string
	NameVI        string
	DescriptionEN string
	DescriptionVI string
	Colors        []string
	SortOrder     int
	Origin        string
}

// CatalogSet is a GLITCH Decorated preset.
type CatalogSet struct {
	Slug       string
	Collection string
	NameEN     string
	NameVI     string
	Slots      map[string]string // slot → item slug
	Origin     string
	// Price is the pack's list price (nil or 0: free). Commerce is not live yet.
	Price *domain.Price
}

// CatalogView is the readable catalog.
type CatalogView struct {
	Collections []CatalogCollection
	Items       []CatalogItem
	Sets        []CatalogSet
}

// Owned is one inventory row.
type Owned struct {
	Item       string
	AcquiredAt time.Time
}

// Equipped is one equipped slot with the pinned revision's render spec.
type Equipped struct {
	Slot     string
	Item     string
	Kind     string
	Revision int
	Render   json.RawMessage
}

// Loadout is a user's GLOBAL loadout (Version 0: never saved).
type Loadout struct {
	UserID  uuid.UUID
	Version int64
	Slots   []Equipped
}

// Store is the cosmetics schema.
type Store interface {
	SyncCatalog(ctx context.Context, c catalog.Catalog) (changed int, err error)
	Catalog(ctx context.Context) (CatalogView, error)
	Inventory(ctx context.Context, userID uuid.UUID) ([]Owned, error)
	// PackOffer is a pack as Commerce sells it (GL-ADR-057): its price and how
	// many of its items the user already owns. ErrNotFound for an unknown slug.
	PackOffer(ctx context.Context, slug string, userID uuid.UUID) (PackOffer, error)
	// GrantPack grants every item of a PUBLISHED priced pack for a paid order,
	// idempotently (grant_key order:{order}:{item}); ErrNotFound for an unknown
	// pack, ErrInvalid when it is not on sale. It returns the items newly granted.
	GrantPack(ctx context.Context, slug string, userID, orderID uuid.UUID) (int, error)
	// RevokeOrder undoes an order's grants (saga compensation, GL-ADR-058):
	// its ACTIVE grants become REVOKED, an item no other grant covers leaves
	// the inventory and any loadout. Idempotent; returns the items revoked.
	RevokeOrder(ctx context.Context, userID, orderID uuid.UUID, reason string) (int, error)
	// GrantLaunchGifts grants the items idempotently; it returns the slugs newly granted.
	GrantLaunchGifts(ctx context.Context, userID uuid.UUID, itemSlugs []string) ([]string, error)
	Loadout(ctx context.Context, userID uuid.UUID) (Loadout, error)
	Loadouts(ctx context.Context, userIDs []uuid.UUID) ([]Loadout, error)
	// ApplyLoadout validates ownership and compatibility inside the transaction
	// (rows locked) with plan, then writes all changes or none.
	ApplyLoadout(ctx context.Context, userID uuid.UUID, expectedVersion int64, changes []domain.Change, action string,
		plan func(items map[string]domain.Item, owned map[string]bool) ([]domain.Change, error)) (Loadout, error)
	GiftEffects(ctx context.Context) ([]GiftEffect, error)
	GiftEffectRevisions(ctx context.Context, refs []GiftEffectRef) ([]GiftEffect, error)
}

// GiftEffectRef pins one revision of a gift effect (GL-ADR-042).
type GiftEffectRef struct {
	ItemID   uuid.UUID
	Revision int
}

// GiftEffect is a Live gift visual at one revision.
type GiftEffect struct {
	ItemID   uuid.UUID
	Slug     string
	Revision int
	Rarity   string
	NameEN   string
	NameVI   string
	Render   json.RawMessage
	// Origin CATALOG (priced by Commerce's own list) or DESIGNER (priced by
	// its listing: Price and Tier are set).
	Origin string
	Price  *int
	Tier   *string
}

// ChannelInfo is Community's view of a channel (internal read).
type ChannelInfo struct {
	CommunityID uuid.UUID
	Type        string
	State       string
}

// Community is the ACL authority.
type Community interface {
	// IsMember reports whether the user is an active member of the community.
	IsMember(ctx context.Context, userID, communityID uuid.UUID) (bool, error)
	// Channel returns a community channel; ErrNotFound for DMs and unknown ids.
	Channel(ctx context.Context, channelID uuid.UUID) (ChannelInfo, error)
}

// MessageInfo is the part of a committed message the first-message rule needs.
type MessageInfo struct {
	ID        uuid.UUID
	ChannelID uuid.UUID
	AuthorID  uuid.UUID
	CreatedAt time.Time
	Deleted   bool
}

// Messages reads committed messages (Messaging internal #27).
type Messages interface {
	Get(ctx context.Context, messageID uuid.UUID) (MessageInfo, error)
}

// Trigger is one effect playback request fanned out by Realtime.
type Trigger struct {
	ID          uuid.UUID
	Kind        string // entrance | first_message | voice_join
	UserID      uuid.UUID
	CommunityID uuid.UUID
	ChannelID   uuid.UUID // first_message only
	MessageID   uuid.UUID // first_message only
	Item        string
	Revision    int
	Render      json.RawMessage
	ExpiresAt   time.Time
}

// Effects claims trigger opportunities and publishes them.
type Effects interface {
	// Claim sets key with ttl if absent; false when already claimed. Errors fail closed.
	Claim(ctx context.Context, key string, ttl time.Duration) (bool, error)
	// Publish sends the trigger on the Realtime stream (rt:comm:{id} or rt:ch:{id}).
	Publish(ctx context.Context, stream string, t Trigger) error
}

// ---- Designer Studio (GL-ADR-035) ----

// Asset is one uploaded sprite sheet (bytes in object storage).
type Asset struct {
	ID          uuid.UUID
	OwnerID     uuid.UUID
	Name        string
	Family      string
	PNGSHA256   []byte
	ContentHash []byte
	ObjectKey   string
	Bytes       int64
	Width       int
	Height      int
	FrameW      int
	FrameH      int
	FrameCount  int
	Loop        bool
	Sheet       json.RawMessage
	SourcePath  string
	License     string
	Attribution string
	State       string
	CreatedAt   time.Time
}

// AssetQuery pages the asset library newest first (keyset on created_at, id).
type AssetQuery struct {
	Search    string
	Family    string
	AfterTime *time.Time
	AfterID   uuid.UUID
	Limit     int
}

// DesignerItem is a designer-authored item with its current revision.
type DesignerItem struct {
	CatalogItem
	Origin    string
	Version   int64
	UpdatedAt time.Time
}

// DesignerCollection is a designer theme with its status.
type DesignerCollection struct {
	CatalogCollection
	Status  string
	Version int64
}

// DesignerSet is a pack (decorated set) with its list price.
type DesignerSet struct {
	CatalogSet
	DescriptionEN string
	DescriptionVI string
	Status        string
	Version       int64
}

// Workspace is everything the Designer Studio edits.
type Workspace struct {
	Collections []DesignerCollection
	Items       []DesignerItem
	Sets        []DesignerSet
}

// ItemInput creates or edits a designer item.
type ItemInput struct {
	Slug       string // "" creates
	Slot       string
	Collection string // optional collection slug
	Rarity     string
	NameEN     string
	NameVI     string
	Render     domain.RenderSpec
	Expected   int64 // optimistic version on edit
}

// CollectionInput creates or edits a designer collection.
type CollectionInput struct {
	Slug          string
	Theme         string
	NameEN        string
	NameVI        string
	DescriptionEN string
	DescriptionVI string
	Colors        []string
	Expected      int64
}

// SetInput creates or edits a pack.
type SetInput struct {
	Slug          string
	Collection    string
	NameEN        string
	NameVI        string
	DescriptionEN string
	DescriptionVI string
	Slots         map[string]string
	Price         *domain.Price
	Expected      int64
}

// PublishResult counts what a publish made visible.
type PublishResult struct {
	Items int
	Sets  int
}

// DesignerStore is the designer side of the cosmetics schema.
type DesignerStore interface {
	IsDesigner(ctx context.Context, userID uuid.UUID) (bool, error)
	// CreateAsset inserts the asset or returns the existing one with the same content hash.
	CreateAsset(ctx context.Context, a Asset) (Asset, bool, error)
	Assets(ctx context.Context, q AssetQuery) ([]Asset, error)
	Asset(ctx context.Context, id uuid.UUID) (Asset, error)
	// AssetPublished reports whether a published or retired item revision uses the asset.
	AssetPublished(ctx context.Context, id uuid.UUID) (bool, error)
	Workspace(ctx context.Context) (Workspace, error)
	SaveItem(ctx context.Context, actor uuid.UUID, in ItemInput) (DesignerItem, error)
	SaveCollection(ctx context.Context, actor uuid.UUID, in CollectionInput) (DesignerCollection, error)
	SaveSet(ctx context.Context, actor uuid.UUID, in SetInput) (DesignerSet, error)
	// Publish makes a collection, its packs and their items visible in one transaction.
	Publish(ctx context.Context, actor uuid.UUID, collection string, expected int64) (PublishResult, error)
	// Retire stops offering a collection and its packs; owners keep their items.
	Retire(ctx context.Context, actor uuid.UUID, collection string, expected int64) error
	// UnpublishSet takes one published or retired pack back to a draft so it can be edited
	// and published again; owners keep their items.
	UnpublishSet(ctx context.Context, actor uuid.UUID, set string, expected int64) (DesignerSet, error)
	// Live gift effects authored by designers, each listed for a Flares price.
	DesignerGiftEffects(ctx context.Context) ([]DesignerGiftEffect, error)
	SaveGiftEffect(ctx context.Context, actor uuid.UUID, in GiftEffectInput) (DesignerGiftEffect, error)
	SetGiftEffectStatus(ctx context.Context, actor uuid.UUID, slug, status string, expected int64) (DesignerGiftEffect, error)
	// SVGA animations (Live gift effects).
	CreateAnimation(ctx context.Context, a Animation) (Animation, bool, error)
	Animations(ctx context.Context, limit int) ([]Animation, error)
	Animation(ctx context.Context, id uuid.UUID) (Animation, error)
	// AnimationBySHA finds the animation made from these upload bytes (ErrNotFound).
	AnimationBySHA(ctx context.Context, sum []byte) (Animation, error)
	// SetVideoVariants records re-encoded files of a VIDEO animation.
	SetVideoVariants(ctx context.Context, id uuid.UUID, bytes int64, variants map[string]any) (Animation, error)
	AnimationPublished(ctx context.Context, id uuid.UUID) (bool, error)
	// SetAnimationAudio records the sounds of an animation stored before they were kept.
	SetAnimationAudio(ctx context.Context, id uuid.UUID, audio []AnimationAudio) (Animation, error)
}

// AnimationAudio is one sound of an SVGA: start_ms on the movie timeline,
// offset_ms inside the MP3.
type AnimationAudio struct {
	N         int    `json:"n"`
	StartMs   int    `json:"start_ms"`
	OffsetMs  int    `json:"offset_ms"`
	Bytes     int64  `json:"bytes"`
	ObjectKey string `json:"object_key"`
}

// Animation is an uploaded SVGA movie (render key "svga/<id>").
type Animation struct {
	ID        uuid.UUID
	OwnerID   uuid.UUID
	Name      string
	Format    string
	SHA256    []byte
	ObjectKey string
	Bytes     int64
	Width     int
	Height    int
	FPS       int
	Frames    int
	HasAudio  bool
	// Audio lists the movie's sounds, stored as separate MP3 objects.
	Audio []AnimationAudio
	// Variants of a VIDEO: object keys of the stacked MP4 and the poster, and
	// the duration ({"mp4": key, "poster": key, "duration_ms": n}).
	Variants    map[string]any
	License     string
	Attribution string
	State       string
	CreatedAt   time.Time
}

// VideoResult is a transcoded transparent video gift.
type VideoResult struct {
	WebM, MP4, Poster  []byte
	Width, Height, FPS int
	Frames, DurationMs int
	HasAudio           bool
}

// VideoTranscoder checks a designer's transparent WebM and makes the variants
// players need (domain.ErrInvalidVideo for a file it refuses).
type VideoTranscoder interface {
	Transcode(ctx context.Context, src []byte) (VideoResult, error)
}

// GiftEffectInput creates or edits a designer gift effect and its listing.
type GiftEffectInput struct {
	Slug     string // "" creates
	Rarity   string
	NameEN   string
	NameVI   string
	Render   domain.RenderSpec
	Price    int    // simulated Flares credits, 1..100000
	Tier     string // SMALL | MEDIUM | LARGE | EPIC
	Expected int64  // optimistic version on edit
}

// DesignerGiftEffect is a designer gift effect with its listing.
type DesignerGiftEffect struct {
	ItemID    uuid.UUID
	Slug      string
	Status    string
	Rarity    string
	NameEN    string
	NameVI    string
	Revision  int
	Render    json.RawMessage
	Price     int
	Tier      string
	Version   int64
	UpdatedAt time.Time
}

// ObjectStore keeps asset bytes (LocalStack S3).
type ObjectStore interface {
	Put(ctx context.Context, key, contentType string, body []byte) error
	Get(ctx context.Context, key string) (io.ReadCloser, int64, error)
}

// VoiceState is Media's view of a user's active voice admission.
type VoiceState struct {
	Connected bool
	ChannelID uuid.UUID
	State     string // CONNECTING | CONNECTED
}

// Voice asks Media where a user is connected (Media internal, GL-ADR-036).
type Voice interface {
	Active(ctx context.Context, userID uuid.UUID) (VoiceState, error)
}

// PackOffer is a pack on sale for Coins (GL-ADR-057).
type PackOffer struct {
	Slug, NameEN, NameVI string
	Status               string
	Price                *domain.Price
	Coins                int64
	Items, Owned         int
}
