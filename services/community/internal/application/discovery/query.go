package discovery

import (
	"context"
	"errors"
	"sort"
	"strings"
	"time"

	"github.com/devcldkai229/glitch/libs/go/platform/coalesce"
	"github.com/devcldkai229/glitch/services/community/internal/adapters/outbound/postgres"
	"github.com/devcldkai229/glitch/services/community/internal/application/apperrors"
	"github.com/devcldkai229/glitch/services/community/internal/application/listchannels"
	"github.com/devcldkai229/glitch/services/community/internal/ports"
	"github.com/google/uuid"
)

// HomeReader is what the home index reads per user (cachedrepo.Repo).
type HomeReader interface {
	ListSidebar(ctx context.Context, userID uuid.UUID) ([]ports.SidebarRow, error)
	// LoadChannelTrees returns the user's tree per community, in order.
	LoadChannelTrees(ctx context.Context, communityIDs []uuid.UUID, userID uuid.UUID) ([]ports.ChannelTreeData, error)
}

// Query serves /v1/discovery/* and the home index. Public reads are cached
// in-process for CacheTTL (they only change when the scorer runs every 10
// minutes or a community is edited; a minute of staleness is fine).
type Query struct {
	Repo      *postgres.DiscoveryRepo
	Community HomeReader
	Users     ports.UserResolver
	Guest     *GuestCatalog
	CacheTTL  time.Duration
	Now       func() time.Time

	cache coalesce.Memo[any]
}

func (q *Query) now() time.Time {
	if q.Now != nil {
		return q.Now().UTC()
	}
	return time.Now().UTC()
}

// memo serves old values for up to twice its TTL while one goroutine
// refreshes them, so it runs at half of CacheTTL: a value is never older than
// CacheTTL, and an expiry never sends a crowd to PostgreSQL.
func (q *Query) memo(ctx context.Context, key string, load func(context.Context) (any, error)) (any, error) {
	ttl := q.CacheTTL
	if ttl <= 0 {
		ttl = 60 * time.Second
	}
	return q.cache.Get(ctx, key, ttl/2, load)
}

// Communities lists public communities (sort, topic, language, query).
func (q *Query) Communities(ctx context.Context, f postgres.ListFilter) ([]postgres.Card, error) {
	f.AnyVisibility = false
	switch f.Sort {
	case "", "new", "trending", "rising", "gems", "members":
	default:
		return nil, apperrors.ErrInvalidInput
	}
	if len(f.Topics) > 60 || len(f.IDs) > 60 || len(f.Query) > 80 {
		return nil, apperrors.ErrInvalidInput
	}
	key := "list|" + f.Sort + "|" + strings.Join(f.Topics, ",") + "|" + f.Language + "|" + strings.ToLower(f.Query) + "|" +
		idsKey(f.IDs) + "|" + itoa(f.Limit) + "|" + itoa(f.Offset)
	v, err := q.memo(ctx, key, func(ctx context.Context) (any, error) { return q.Repo.ListCards(ctx, f) })
	if err != nil {
		return nil, err
	}
	return v.([]postgres.Card), nil
}

// Pulse is activity per topic.
func (q *Query) Pulse(ctx context.Context) ([]postgres.TopicPulse, error) {
	v, err := q.memo(ctx, "pulse", func(ctx context.Context) (any, error) {
		p, err := q.Repo.Pulse(ctx, q.now())
		if err != nil {
			return nil, err
		}
		sort.Slice(p, func(i, j int) bool { return p[i].TopicKey < p[j].TopicKey })
		return p, nil
	})
	if err != nil {
		return nil, err
	}
	return v.([]postgres.TopicPulse), nil
}

// Discussions lists active public threads.
func (q *Query) Discussions(ctx context.Context, topics []string, communityIDs []uuid.UUID, limit int) ([]postgres.Discussion, error) {
	if len(topics) > 60 || len(communityIDs) > 60 {
		return nil, apperrors.ErrInvalidInput
	}
	key := "disc|" + strings.Join(topics, ",") + "|" + idsKey(communityIDs) + "|" + itoa(limit)
	v, err := q.memo(ctx, key, func(ctx context.Context) (any, error) {
		return q.Repo.Discussions(ctx, topics, communityIDs, limit, q.now())
	})
	if err != nil {
		return nil, err
	}
	return v.([]postgres.Discussion), nil
}

// Languages counts public communities per language.
func (q *Query) Languages(ctx context.Context) ([]postgres.LanguageCount, error) {
	v, err := q.memo(ctx, "langs", func(ctx context.Context) (any, error) { return q.Repo.Languages(ctx) })
	if err != nil {
		return nil, err
	}
	return v.([]postgres.LanguageCount), nil
}

// PublicChannels returns the guest-visible, non-NSFW channels of public
// communities (live rooms, Drop In); private communities return nothing.
func (q *Query) PublicChannels(ctx context.Context, communityIDs []uuid.UUID) ([]ChannelMeta, error) {
	if len(communityIDs) > 50 {
		return nil, apperrors.ErrInvalidInput
	}
	var out []ChannelMeta
	for _, id := range communityIDs {
		chans, public, err := q.Guest.Channels(ctx, id)
		if err != nil {
			return nil, err
		}
		if !public {
			continue
		}
		for _, ch := range chans {
			if !ch.NSFW {
				out = append(out, ch)
			}
		}
	}
	return out, nil
}

// GuestVisible filters channel ids to the public, non-NSFW ones (internal, Media).
func (q *Query) GuestVisible(ctx context.Context, pairs map[uuid.UUID]uuid.UUID) ([]uuid.UUID, error) {
	var out []uuid.UUID
	for channelID, communityID := range pairs {
		if _, ok, err := q.Guest.PublicChannel(ctx, communityID, channelID); err != nil {
			return nil, err
		} else if ok {
			out = append(out, channelID)
		}
	}
	return out, nil
}

// HomeCommunity is one joined community with the channels the user can view.
type HomeCommunity struct {
	Card     postgres.Card
	Channels []ports.ChannelRow
}

// MaxHomeCommunities bounds the home index (most recently joined first).
const MaxHomeCommunities = 40

// HomeIndex is the caller's joined communities (cards with topics, banner,
// language) and, per community, the channels they may view: what the Home
// page needs to ask Messaging (unread, announcements, media) and Media (live
// rooms) without one request per community.
func (q *Query) HomeIndex(ctx context.Context, issuer, subject string) ([]HomeCommunity, error) {
	userID, _, err := q.Users.Resolve(ctx, issuer, subject)
	if err != nil {
		return nil, apperrors.ErrUnavailable
	}
	side, err := q.Community.ListSidebar(ctx, userID)
	if err != nil {
		return nil, err
	}
	if len(side) > MaxHomeCommunities {
		sort.Slice(side, func(i, j int) bool { return side[i].JoinedAt.After(side[j].JoinedAt) })
		side = side[:MaxHomeCommunities]
	}
	ids := make([]uuid.UUID, 0, len(side))
	for _, s := range side {
		ids = append(ids, s.ID)
	}
	cards, err := q.Repo.ListCards(ctx, postgres.ListFilter{IDs: ids, AnyVisibility: true, Limit: MaxHomeCommunities, Sort: "new"})
	if err != nil {
		return nil, err
	}
	byID := map[uuid.UUID]postgres.Card{}
	for _, c := range cards {
		byID[c.ID] = c
	}
	trees, err := q.Community.LoadChannelTrees(ctx, ids, userID)
	if err != nil {
		return nil, err
	}
	now := q.now()
	out := make([]HomeCommunity, 0, len(side))
	for i, s := range side {
		card, ok := byID[s.ID]
		if !ok {
			continue
		}
		hc := HomeCommunity{Card: card}
		if trees[i].Found {
			hc.Channels = listchannels.VisibleChannels(trees[i], s.ID, userID, now)
		}
		out = append(out, hc)
	}
	return out, nil
}

// Asset is a community image to stream.
type Asset struct {
	ObjectKey string
	Public    bool
}

// AssetFor returns the icon/banner key; private communities need a member.
func (q *Query) AssetFor(ctx context.Context, communityID uuid.UUID, kind, issuer, subject string) (Asset, error) {
	if kind != "icon" && kind != "banner" {
		return Asset{}, apperrors.ErrInvalidInput
	}
	key, public, err := q.Repo.AssetKey(ctx, communityID, kind)
	if errors.Is(err, postgres.ErrNotFound) {
		return Asset{}, apperrors.ErrNotFound
	}
	if err != nil {
		return Asset{}, err
	}
	if !public {
		if issuer == "" {
			return Asset{}, apperrors.ErrNotFound
		}
		userID, _, err := q.Users.Resolve(ctx, issuer, subject)
		if err != nil {
			return Asset{}, apperrors.ErrNotFound
		}
		if ok, err := q.Repo.IsActiveMember(ctx, communityID, userID); err != nil || !ok {
			return Asset{}, apperrors.ErrNotFound
		}
	}
	return Asset{ObjectKey: key, Public: public}, nil
}

func idsKey(ids []uuid.UUID) string {
	if len(ids) == 0 {
		return ""
	}
	parts := make([]string, len(ids))
	for i, id := range ids {
		parts[i] = id.String()
	}
	sort.Strings(parts)
	return strings.Join(parts, ",")
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	neg := n < 0
	if neg {
		n = -n
	}
	var b [20]byte
	i := len(b)
	for n > 0 {
		i--
		b[i] = byte('0' + n%10)
		n /= 10
	}
	if neg {
		i--
		b[i] = '-'
	}
	return string(b[i:])
}
