// Package cachedrepo puts the Redis cache tier (platform/cachex) in front of
// the Community read paths that run on every request: community header,
// channel tree, authorization snapshots/batches (#57/#58/#64/#65) and the
// sidebar. Writes are not wrapped: every write commits an outbox event and
// the outbox relay bumps the community epoch (Invalidate) before it
// publishes, so the client's refetch after a realtime event never reads a
// stale entry. Keys embed the epoch: invalidation is one INCR, never a scan.
//
// Only read handlers get this repository (cmd/api); mutations keep checking
// permissions against PostgreSQL directly (GLITCH_01 §cache: check source on
// writes).
package cachedrepo

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/devcldkai229/glitch/libs/go/platform/coalesce"
	"github.com/devcldkai229/glitch/services/community/internal/adapters/outbound/postgres"
	"github.com/devcldkai229/glitch/services/community/internal/domain/role"
	"github.com/devcldkai229/glitch/services/community/internal/platform/cachex"
	"github.com/devcldkai229/glitch/services/community/internal/ports"
	"github.com/google/uuid"
	"golang.org/x/sync/errgroup"
)

// TTLs (GLITCH_01 §cache): membership/authz 5–15s, community metadata
// 5–15 min, channel tree versioned. Epoch bumps make them exact; the TTL
// only bounds staleness if the relay is down.
const (
	AuthzTTL   = 10 * time.Second
	HeaderTTL  = 30 * time.Second // per user (membership inside), epoch-invalidated
	TreeTTL    = 30 * time.Second
	SidebarTTL = 60 * time.Second
	// SlugTTL bounds how long a renamed community's old slug keeps resolving.
	SlugTTL = 5 * time.Minute
	MapTTL  = 24 * time.Hour // channel → community never changes
)

// BloomCommunityIDs is the penetration layer 3 filter. Ids never change, so
// "absent" is exact; slugs can be renamed (community.updated carries no
// slug), so they rely on validation + negative caching instead.
var BloomCommunityIDs = cachex.BloomKey("community-ids")

// Repo decorates a CommunityRepository; methods not overridden pass through.
type Repo struct {
	ports.CommunityRepository
	Cache *cachex.Cache
	// Members is the #64/#65 loader (postgres.CommunityRepo implements it).
	Members interface {
		LoadMembersAuthz(ctx context.Context, communityID uuid.UUID, userIDs []uuid.UUID) (ports.MembersAuthz, error)
		LoadChannelOverrides(ctx context.Context, channelID uuid.UUID) (role.ChannelEval, []role.ChannelOverride, error)
		ListActiveRoleMemberIDs(ctx context.Context, communityID, roleID uuid.UUID, limit int) ([]uuid.UUID, error)
		LoadChannelStructure(ctx context.Context, communityID uuid.UUID) (ports.ChannelStructure, error)
		LoadMemberSlices(ctx context.Context, userID uuid.UUID, communityIDs []uuid.UUID) (map[uuid.UUID]ports.MemberSlice, error)
	}

	structures coalesce.Memo[ports.ChannelStructure]
	members    coalesce.Group[[]ports.MemberListRow]
}

// structureL1TTL bounds memory use and, if the relay is down, staleness; an
// invalidation takes effect at once because the epoch is part of the key.
const structureL1TTL = 10 * time.Second

// CommunityEpochKey is bumped on every community-scoped event.
func CommunityEpochKey(cid uuid.UUID) string { return "c:{" + cid.String() + "}:ep" }

// UserEpochKey is bumped on membership events of that user (sidebar).
func UserEpochKey(uid uuid.UUID) string { return "u:{" + uid.String() + "}:ep" }

// epoch reads a version counter; ok=false (Redis error) makes the caller
// bypass the cache for this read instead of guessing an epoch.
func (r *Repo) epoch(ctx context.Context, key string) (int64, bool) {
	v, err := r.Cache.Version(ctx, key)
	return v, err == nil
}

func channelMapKey(ch uuid.UUID) string { return "ch:{" + ch.String() + "}:cid" }

func toCache(err error) error {
	if errors.Is(err, postgres.ErrNotFound) {
		return cachex.ErrNotFound
	}
	return err
}

func fromCache(err error) error {
	if errors.Is(err, cachex.ErrNotFound) {
		return postgres.ErrNotFound
	}
	return err
}

type headerEntry struct {
	Header ports.CommunityHeader
	Mem    ports.MembershipProbe
	Roles  []role.RoleBits
}

// GetHeaderBatch caches the community header + the caller's membership.
// Slugs resolve through a cached slug → id map; unknown ids/slugs are cut
// by the Bloom filters and negative entries.
func (r *Repo) GetHeaderBatch(ctx context.Context, idOrSlug string, asUUID bool, userID uuid.UUID) (ports.CommunityHeader, ports.MembershipProbe, []role.RoleBits, error) {
	var cid uuid.UUID
	if asUUID {
		id, err := uuid.Parse(idOrSlug)
		if err != nil {
			return ports.CommunityHeader{}, ports.MembershipProbe{}, nil, postgres.ErrNotFound
		}
		cid = id
		if absent, _ := r.Cache.BloomAbsent(ctx, BloomCommunityIDs, cid.String()); absent {
			return ports.CommunityHeader{}, ports.MembershipProbe{}, nil, postgres.ErrNotFound
		}
	} else {
		slug := strings.ToLower(idOrSlug)
		idStr, err := cachex.Get(ctx, r.Cache, "c:slug:"+slug, cachex.Options{TTL: SlugTTL, NegativeTTL: 30 * time.Second},
			func(ctx context.Context) (string, error) {
				h, _, _, err := r.CommunityRepository.GetHeaderBatch(ctx, slug, false, userID)
				if err != nil {
					return "", toCache(err)
				}
				return h.ID.String(), nil
			})
		if err != nil {
			return ports.CommunityHeader{}, ports.MembershipProbe{}, nil, fromCache(err)
		}
		if cid, err = uuid.Parse(idStr); err != nil {
			return ports.CommunityHeader{}, ports.MembershipProbe{}, nil, postgres.ErrNotFound
		}
	}
	ep, ok := r.epoch(ctx, CommunityEpochKey(cid))
	key := fmt.Sprintf("c:{%s}:e%d:hdr:%s", cid, ep, userID)
	e, err := cachex.Get(ctx, r.Cache, key, cachex.Options{Bypass: !ok, TTL: HeaderTTL, NegativeTTL: 30 * time.Second},
		func(ctx context.Context) (headerEntry, error) {
			h, m, roles, err := r.CommunityRepository.GetHeaderBatch(ctx, cid.String(), true, userID)
			return headerEntry{h, m, roles}, toCache(err)
		})
	if err != nil {
		return ports.CommunityHeader{}, ports.MembershipProbe{}, nil, fromCache(err)
	}
	return e.Header, e.Mem, e.Roles, nil
}

// LoadChannelTree caches the caller's tree under the community epoch.
func (r *Repo) LoadChannelTree(ctx context.Context, communityID, userID uuid.UUID) (ports.ChannelTreeData, error) {
	ts, err := r.LoadChannelTrees(ctx, []uuid.UUID{communityID}, userID)
	if err != nil {
		return ports.ChannelTreeData{}, err
	}
	return ts[0], nil
}

// LoadChannelTrees returns the caller's tree in each community, in order.
//
// What members share (channels, roles, overrides) is cached once per
// community, not once per member, so a crowd opening the same community cold
// costs one structure load plus one small membership read each. The decoded
// structure is also kept in process: its key contains the epoch just read
// from Redis, so an old structure can never be returned after an
// invalidation.
func (r *Repo) LoadChannelTrees(ctx context.Context, communityIDs []uuid.UUID, userID uuid.UUID) ([]ports.ChannelTreeData, error) {
	epochKeys := make([]string, len(communityIDs))
	for i, cid := range communityIDs {
		epochKeys[i] = CommunityEpochKey(cid)
	}
	var eps []int64
	err := errNoCache
	if r.Cache != nil {
		if len(epochKeys) == 1 { // Version shares one read between callers
			var ep int64
			ep, err = r.Cache.Version(ctx, epochKeys[0])
			eps = []int64{ep}
		} else {
			eps, err = r.Cache.Versions(ctx, epochKeys)
		}
	}
	out := make([]ports.ChannelTreeData, len(communityIDs))
	if err != nil { // no epoch, no cache: read the source
		for i, cid := range communityIDs {
			if out[i], err = r.CommunityRepository.LoadChannelTree(ctx, cid, userID); err != nil {
				return nil, err
			}
		}
		return out, nil
	}

	memberKeys := make([]string, len(communityIDs))
	for i, cid := range communityIDs {
		memberKeys[i] = fmt.Sprintf("c:{%s}:e%d:mem:%s", cid, eps[i], userID)
	}
	slices, _, err := cachex.GetMany(ctx, r.Cache, memberKeys, cachex.Options{TTL: TreeTTL, NegativeTTL: -1},
		func(ctx context.Context, missing []int) (map[int]ports.MemberSlice, error) {
			ids := make([]uuid.UUID, len(missing))
			for j, i := range missing {
				ids[j] = communityIDs[i]
			}
			got, err := r.Members.LoadMemberSlices(ctx, userID, ids)
			if err != nil {
				return nil, err
			}
			res := make(map[int]ports.MemberSlice, len(missing))
			for _, i := range missing {
				res[i] = got[communityIDs[i]] // zero value = not a member, cached too
			}
			return res, nil
		})
	if err != nil {
		return nil, err
	}

	g, gctx := errgroup.WithContext(ctx)
	g.SetLimit(8)
	for i, cid := range communityIDs {
		g.Go(func() error {
			st, err := r.structure(gctx, cid, eps[i])
			if err != nil {
				return err
			}
			out[i] = st.Tree(slices[i])
			return nil
		})
	}
	return out, g.Wait()
}

var errNoCache = errors.New("cachedrepo: cache disabled")

// structure is shared between callers: read only.
func (r *Repo) structure(ctx context.Context, cid uuid.UUID, epoch int64) (ports.ChannelStructure, error) {
	key := fmt.Sprintf("c:{%s}:e%d:struct", cid, epoch)
	return r.structures.Get(ctx, key, structureL1TTL, func(ctx context.Context) (ports.ChannelStructure, error) {
		return cachex.Get(ctx, r.Cache, key, cachex.Options{TTL: TreeTTL, NegativeTTL: -1},
			func(ctx context.Context) (ports.ChannelStructure, error) {
				return r.Members.LoadChannelStructure(ctx, cid)
			})
	})
}

// ListMembers shares one read between callers asking for the same page at the
// same moment (the member list opens with the community). Not cached: the
// page is the same for everyone who passed the permission check.
func (r *Repo) ListMembers(ctx context.Context, communityID uuid.UUID, cursor *ports.MemberCursor, limit int) ([]ports.MemberListRow, error) {
	key := fmt.Sprintf("%s|%d", communityID, limit)
	if cursor != nil {
		key += fmt.Sprintf("|%d|%s", cursor.JoinedAt.UnixNano(), cursor.ID)
	}
	return r.members.Do(ctx, key, func(ctx context.Context) ([]ports.MemberListRow, error) {
		return r.CommunityRepository.ListMembers(ctx, communityID, cursor, limit)
	})
}

// LoadAuthzSnapshot caches one (community, user, channel) snapshot.
func (r *Repo) LoadAuthzSnapshot(ctx context.Context, communityID, userID uuid.UUID, channelID *uuid.UUID) (ports.AuthzSnapshot, error) {
	ch := "-"
	if channelID != nil {
		ch = channelID.String()
	}
	ep, ok := r.epoch(ctx, CommunityEpochKey(communityID))
	key := fmt.Sprintf("c:{%s}:e%d:snap:%s:%s", communityID, ep, userID, ch)
	v, err := cachex.Get(ctx, r.Cache, key, cachex.Options{Bypass: !ok, StaleFor: -1, TTL: AuthzTTL, NegativeTTL: -1},
		func(ctx context.Context) (ports.AuthzSnapshot, error) {
			return r.CommunityRepository.LoadAuthzSnapshot(ctx, communityID, userID, channelID)
		})
	return v, fromCache(err)
}

// LoadAuthzBatch (#57/#58) caches a user's batch under the epochs of every
// community it spans. The channel → community map is immutable and cached
// from earlier loads; until every channel is mapped the batch loads directly.
func (r *Repo) LoadAuthzBatch(ctx context.Context, userID uuid.UUID, channelIDs []uuid.UUID) (ports.AuthzBatch, error) {
	if r.Cache == nil || len(channelIDs) == 0 {
		return r.CommunityRepository.LoadAuthzBatch(ctx, userID, channelIDs)
	}
	sorted := append([]uuid.UUID(nil), channelIDs...)
	sort.Slice(sorted, func(i, j int) bool { return sorted[i].String() < sorted[j].String() })
	cids, complete := r.communitiesOf(ctx, sorted)
	if !complete {
		b, err := r.CommunityRepository.LoadAuthzBatch(ctx, userID, channelIDs)
		if err == nil {
			r.rememberChannels(ctx, b)
		}
		return b, err
	}
	h := sha256.New()
	fmt.Fprintf(h, "%s|", userID)
	for _, ch := range sorted {
		fmt.Fprintf(h, "%s,", ch)
	}
	epochKeys := make([]string, len(cids))
	for i, cid := range cids {
		epochKeys[i] = CommunityEpochKey(cid)
	}
	eps, err := r.Cache.Versions(ctx, epochKeys)
	allOK := err == nil
	for i := range eps {
		fmt.Fprintf(h, "|%s:%d", cids[i], eps[i])
	}
	key := "acl:batch:" + userID.String() + ":" + hex.EncodeToString(h.Sum(nil))[:32]
	v, err := cachex.Get(ctx, r.Cache, key, cachex.Options{Bypass: !allOK, StaleFor: -1, TTL: AuthzTTL, NegativeTTL: -1},
		func(ctx context.Context) (ports.AuthzBatch, error) {
			return r.CommunityRepository.LoadAuthzBatch(ctx, userID, channelIDs)
		})
	return v, fromCache(err)
}

// communitiesOf returns the distinct community ids of channels (sorted),
// complete=false when any channel is not mapped yet.
func (r *Repo) communitiesOf(ctx context.Context, channels []uuid.UUID) ([]uuid.UUID, bool) {
	keys := make([]string, len(channels))
	for i, ch := range channels {
		keys[i] = channelMapKey(ch)
	}
	raws, ok := r.Cache.GetStrings(ctx, keys)
	if !ok {
		return nil, false
	}
	seen := map[uuid.UUID]bool{}
	var out []uuid.UUID
	for _, raw := range raws {
		cid, err := uuid.Parse(raw)
		if err != nil {
			return nil, false
		}
		if !seen[cid] {
			seen[cid] = true
			out = append(out, cid)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].String() < out[j].String() })
	return out, true
}

func (r *Repo) rememberChannels(ctx context.Context, b ports.AuthzBatch) {
	for id, ch := range b.Channels {
		if ch.CommunityID != uuid.Nil {
			r.Cache.SetString(ctx, channelMapKey(id), ch.CommunityID.String(), MapTTL)
		}
	}
}

// LoadChannelOverrides (#64) is cached once the channel is mapped.
func (r *Repo) LoadChannelOverrides(ctx context.Context, channelID uuid.UUID) (role.ChannelEval, []role.ChannelOverride, error) {
	type entry struct {
		Channel   role.ChannelEval
		Overrides []role.ChannelOverride
	}
	cids, ok := r.communitiesOf(ctx, []uuid.UUID{channelID})
	if !ok || r.Cache == nil {
		ch, ov, err := r.Members.LoadChannelOverrides(ctx, channelID)
		if err == nil && r.Cache != nil && ch.CommunityID != uuid.Nil {
			r.Cache.SetString(ctx, channelMapKey(channelID), ch.CommunityID.String(), MapTTL)
		}
		return ch, ov, err
	}
	ep, ok := r.epoch(ctx, CommunityEpochKey(cids[0]))
	key := fmt.Sprintf("c:{%s}:e%d:ov:%s", cids[0], ep, channelID)
	e, err := cachex.Get(ctx, r.Cache, key, cachex.Options{Bypass: !ok, StaleFor: -1, TTL: AuthzTTL, NegativeTTL: 10 * time.Second},
		func(ctx context.Context) (entry, error) {
			ch, ov, err := r.Members.LoadChannelOverrides(ctx, channelID)
			return entry{ch, ov}, toCache(err)
		})
	if err != nil {
		return role.ChannelEval{}, nil, fromCache(err)
	}
	return e.Channel, e.Overrides, nil
}

// LoadMembersAuthz (#64/#65) caches one community's load for a user set.
func (r *Repo) LoadMembersAuthz(ctx context.Context, communityID uuid.UUID, userIDs []uuid.UUID) (ports.MembersAuthz, error) {
	if r.Cache == nil {
		return r.Members.LoadMembersAuthz(ctx, communityID, userIDs)
	}
	ids := make([]string, len(userIDs))
	for i, u := range userIDs {
		ids[i] = u.String()
	}
	sort.Strings(ids)
	sum := sha256.Sum256([]byte(strings.Join(ids, ",")))
	ep, ok := r.epoch(ctx, CommunityEpochKey(communityID))
	key := fmt.Sprintf("c:{%s}:e%d:ma:%s", communityID, ep, hex.EncodeToString(sum[:])[:32])
	v, err := cachex.Get(ctx, r.Cache, key, cachex.Options{Bypass: !ok, StaleFor: -1, TTL: AuthzTTL, NegativeTTL: 10 * time.Second},
		func(ctx context.Context) (ports.MembersAuthz, error) {
			ma, err := r.Members.LoadMembersAuthz(ctx, communityID, userIDs)
			return ma, toCache(err)
		})
	return v, fromCache(err)
}

// ListActiveRoleMemberIDs (#63) passes through (bounded, rarely repeated).
func (r *Repo) ListActiveRoleMemberIDs(ctx context.Context, communityID, roleID uuid.UUID, limit int) ([]uuid.UUID, error) {
	return r.Members.ListActiveRoleMemberIDs(ctx, communityID, roleID, limit)
}

// ListSidebar caches "my communities" under the user's membership epoch.
func (r *Repo) ListSidebar(ctx context.Context, userID uuid.UUID) ([]ports.SidebarRow, error) {
	ep, ok := r.epoch(ctx, UserEpochKey(userID))
	key := fmt.Sprintf("u:{%s}:e%d:sidebar", userID, ep)
	v, err := cachex.Get(ctx, r.Cache, key, cachex.Options{Bypass: !ok, TTL: SidebarTTL, NegativeTTL: -1},
		func(ctx context.Context) ([]ports.SidebarRow, error) {
			return r.CommunityRepository.ListSidebar(ctx, userID)
		})
	return v, fromCache(err)
}

// Invalidate is called by the outbox relay for every event, before publish.
// Every community-scoped event bumps that community's epoch (covers header,
// tree, roles, overrides, membership); membership events also bump each
// affected member's epoch (sidebar). An error means the event must be
// retried, not published.
func Invalidate(ctx context.Context, c *cachex.Cache, eventType string, communityID uuid.UUID, userIDs []uuid.UUID, slug string) error {
	if c == nil {
		return nil
	}
	if communityID != uuid.Nil {
		if err := c.Bump(ctx, CommunityEpochKey(communityID)); err != nil {
			return err
		}
	}
	if strings.HasPrefix(eventType, "member.") || eventType == "community.created" || eventType == "community.ownership_transferred" {
		for _, u := range userIDs {
			if u == uuid.Nil {
				continue
			}
			if err := c.Bump(ctx, UserEpochKey(u)); err != nil {
				return err
			}
		}
	}
	if eventType == "community.created" && communityID != uuid.Nil {
		c.BloomAdd(ctx, BloomCommunityIDs, communityID.String())
		if slug != "" {
			// Drop a negative "no such slug" entry cached before the create.
			c.Evict(ctx, "c:slug:"+strings.ToLower(slug))
		}
	}
	return nil
}

// CreateCommunity adds the new id to the Bloom filter synchronously after
// the commit, so the creator's next read is never a false 404 while the
// relay catches up.
func (r *Repo) CreateCommunity(ctx context.Context, in ports.CreateCommunityInput) (ports.CreateCommunityResult, error) {
	res, err := r.CommunityRepository.CreateCommunity(ctx, in)
	if err == nil {
		r.Cache.BloomAdd(ctx, BloomCommunityIDs, res.ID.String())
		r.Cache.Evict(ctx, "c:slug:"+strings.ToLower(in.Slug))
	}
	return res, err
}
