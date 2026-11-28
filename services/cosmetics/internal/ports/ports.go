// Package ports declares what the cosmetics use cases need from the outside.
package ports

import (
	"context"
	"encoding/json"
	"errors"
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
}

// CatalogSet is a GLITCH Decorated preset.
type CatalogSet struct {
	Slug       string
	Collection string
	NameEN     string
	NameVI     string
	Slots      map[string]string // slot → item slug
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
	// GrantLaunchGifts grants the items idempotently; it returns the slugs newly granted.
	GrantLaunchGifts(ctx context.Context, userID uuid.UUID, itemSlugs []string) ([]string, error)
	Loadout(ctx context.Context, userID uuid.UUID) (Loadout, error)
	Loadouts(ctx context.Context, userIDs []uuid.UUID) ([]Loadout, error)
	// ApplyLoadout validates ownership and compatibility inside the transaction
	// (rows locked) with plan, then writes all changes or none.
	ApplyLoadout(ctx context.Context, userID uuid.UUID, expectedVersion int64, changes []domain.Change, action string,
		plan func(items map[string]domain.Item, owned map[string]bool) ([]domain.Change, error)) (Loadout, error)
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
	Kind        string // entrance | first_message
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
