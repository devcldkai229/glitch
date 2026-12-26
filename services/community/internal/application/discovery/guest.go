// Package discovery is the Home & Discover module of Community (GL-ADR-033):
// it ingests domain events into anonymous activity read models, scores
// communities, and serves the discovery reads. Only PUBLIC, ACTIVE
// communities and guest-visible, non-NSFW channels ever reach it.
package discovery

import (
	"context"
	"sync"
	"time"

	"github.com/devcldkai229/glitch/libs/go/platform/coalesce"
	"github.com/devcldkai229/glitch/services/community/internal/domain/role"
	"github.com/devcldkai229/glitch/services/community/internal/ports"
	"github.com/google/uuid"
)

// ChannelMeta is a channel as a guest of a public community sees it.
type ChannelMeta struct {
	ID, CommunityID uuid.UUID
	Name, Type      string
	Topic           *string
	NSFW            bool
	UserLimit       *int
}

type guestEntry struct {
	public   bool
	channels map[uuid.UUID]ChannelMeta
	at       time.Time
}

// GuestCatalog answers "is this channel public?" with the same rule as the
// guest preview (#8: PUBLIC ACTIVE community + @everyone VIEW_CHANNEL), from a
// short in-process cache so the consumer does one preview read per community
// per TTL, not per message.
type GuestCatalog struct {
	Repo ports.CommunityRepository
	TTL  time.Duration
	mu   sync.Mutex
	m    map[uuid.UUID]guestEntry

	loads coalesce.Group[guestEntry]
}

func (g *GuestCatalog) ttl() time.Duration {
	if g.TTL > 0 {
		return g.TTL
	}
	return 5 * time.Minute
}

// Channels returns the guest-visible channels of a community; public=false
// for a private, archived or missing community (then the map is empty).
func (g *GuestCatalog) Channels(ctx context.Context, communityID uuid.UUID) (map[uuid.UUID]ChannelMeta, bool, error) {
	now := time.Now()
	g.mu.Lock()
	if g.m == nil {
		g.m = map[uuid.UUID]guestEntry{}
	}
	if e, ok := g.m[communityID]; ok && now.Sub(e.at) < g.ttl() {
		g.mu.Unlock()
		return e.channels, e.public, nil
	}
	g.mu.Unlock()
	// One read per community at a time, however many callers missed.
	e, err := g.loads.Do(ctx, communityID.String(), func(ctx context.Context) (guestEntry, error) { return g.load(ctx, communityID) })
	return e.channels, e.public, err
}

func (g *GuestCatalog) load(ctx context.Context, communityID uuid.UUID) (guestEntry, error) {
	e := guestEntry{at: time.Now(), channels: map[uuid.UUID]ChannelMeta{}}
	data, err := g.Repo.GetPreviewBatch(ctx, communityID.String(), true)
	if err == nil && data.Header.Visibility == "PUBLIC" && data.Header.State == "ACTIVE" {
		e.public = true
		base := data.Everyone.Allow.AndNot(data.Everyone.Deny)
		if base.Has(role.BitAdministrator) {
			base = role.AllBits
		}
		over := map[uuid.UUID]ports.ChannelOverrideRow{}
		for _, o := range data.Overrides {
			over[o.ChannelID] = o
		}
		for _, ch := range data.Channels {
			o := over[ch.ID]
			if ch.State != "ACTIVE" || !role.GuestCanViewChannel(base, ch.Visibility, o.Allow, o.Deny) {
				continue
			}
			e.channels[ch.ID] = ChannelMeta{ID: ch.ID, CommunityID: communityID, Name: ch.Name, Type: ch.ChannelType,
				Topic: ch.Topic, NSFW: ch.NSFW, UserLimit: ch.UserLimit}
		}
	} else if err != nil && !isNotFound(err) {
		return guestEntry{}, err
	}
	g.mu.Lock()
	if len(g.m) > 5000 {
		g.m = map[uuid.UUID]guestEntry{}
	}
	g.m[communityID] = e
	g.mu.Unlock()
	return e, nil
}

// PublicChannel reports whether a channel counts for public discovery:
// guest-visible and not NSFW.
func (g *GuestCatalog) PublicChannel(ctx context.Context, communityID, channelID uuid.UUID) (ChannelMeta, bool, error) {
	chans, public, err := g.Channels(ctx, communityID)
	if err != nil || !public {
		return ChannelMeta{}, false, err
	}
	ch, ok := chans[channelID]
	if !ok || ch.NSFW {
		return ChannelMeta{}, false, nil
	}
	return ch, true, nil
}
