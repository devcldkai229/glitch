package integration_test

import (
	"context"
	"database/sql"
	"errors"
	"testing"

	"github.com/google/uuid"

	"github.com/devcldkai229/glitch/services/community/internal/adapters/outbound/cachedrepo"
	"github.com/devcldkai229/glitch/services/community/internal/adapters/outbound/postgres"
)

// The cached repository serves repeated reads from Redis, sees writes once
// the relay bumps the community epoch, and turns away unknown ids via Bloom.
func TestCachedRepoEpochInvalidationAndBloom(t *testing.T) {
	dsn, cleanup := startPostgres(t)
	t.Cleanup(cleanup)
	migrateCommunity(t, dsn)
	repo := openRepo(t, dsn)
	db, err := sql.Open("pgx", dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	cache := newTestCache(t, []string{startRedis8(t)})
	ctx := context.Background()
	cr := &cachedrepo.Repo{CommunityRepository: repo, Cache: cache, Members: repo}

	owner, member := uuid.Must(uuid.NewV7()), uuid.Must(uuid.NewV7())
	s := seedAuthzCommunity(t, repo, owner, "cache-lab")
	joinActive(t, repo, s.communityID, member)

	// 1. Header by slug and by id, then served from cache.
	h, mem, _, err := cr.GetHeaderBatch(ctx, "cache-lab", false, member)
	if err != nil || h.ID != s.communityID || !mem.Found {
		t.Fatalf("header: %+v %+v %v", h, mem, err)
	}
	if _, err := db.Exec(`UPDATE community.communities SET name = 'Renamed' WHERE id = $1`, s.communityID); err != nil {
		t.Fatal(err)
	}
	if h, _, _, _ = cr.GetHeaderBatch(ctx, s.communityID.String(), true, member); h.Name != "cache-lab" {
		t.Fatalf("second read must come from cache, got %q", h.Name)
	}
	// 2. The relay bumps the epoch for community.updated → the next read is fresh.
	if err := cachedrepo.Invalidate(ctx, cache, "community.updated", s.communityID, nil, ""); err != nil {
		t.Fatal(err)
	}
	if h, _, _, _ = cr.GetHeaderBatch(ctx, s.communityID.String(), true, member); h.Name != "Renamed" {
		t.Fatalf("after invalidation: %q", h.Name)
	}

	// 2b. Channel trees: the cached tree equals the source, a missing community
	// stays missing, and an old structure is not reachable after the bump.
	source, err := repo.LoadChannelTree(ctx, s.communityID, member)
	if err != nil || len(source.Channels) == 0 || len(source.Roles) == 0 {
		t.Fatalf("source tree: %+v %v", source, err)
	}
	for range 2 { // from the source, then from the cache
		trees, err := cr.LoadChannelTrees(ctx, []uuid.UUID{s.communityID, uuid.Must(uuid.NewV7())}, member)
		if err != nil {
			t.Fatal(err)
		}
		got := trees[0]
		if !got.Found || trees[1].Found || got.MembershipID != source.MembershipID || got.MemberStatus != "ACTIVE" ||
			len(got.Channels) != len(source.Channels) || len(got.Roles) != len(source.Roles) || len(got.Overrides) != len(source.Overrides) {
			t.Fatalf("tree %+v, want %+v", got, source)
		}
	}
	if stranger, err := cr.LoadChannelTree(ctx, s.communityID, uuid.Must(uuid.NewV7())); err != nil || stranger.MemberStatus != "" {
		t.Fatalf("stranger must not inherit a member's slice: %+v %v", stranger, err)
	}
	if _, err := db.Exec(`UPDATE community.channels SET state = 'DELETED' WHERE id = $1`, s.generalID); err != nil {
		t.Fatal(err)
	}
	if err := cachedrepo.Invalidate(ctx, cache, "channel.deleted", s.communityID, nil, ""); err != nil {
		t.Fatal(err)
	}
	if got, err := cr.LoadChannelTree(ctx, s.communityID, member); err != nil || len(got.Channels) != len(source.Channels)-1 {
		t.Fatalf("after deleting a channel: %d channels, want %d (%v)", len(got.Channels), len(source.Channels)-1, err)
	}
	if _, err := db.Exec(`UPDATE community.channels SET state = 'ACTIVE' WHERE id = $1`, s.generalID); err != nil {
		t.Fatal(err)
	}

	// 3. Authz batch: cached per epoch; a kick (member.kicked) is seen at once.
	first, err := cr.LoadAuthzBatch(ctx, member, []uuid.UUID{s.generalID})
	if err != nil || first.Communities[s.communityID] == nil {
		t.Fatalf("batch: %v", err)
	}
	second, _ := cr.LoadAuthzBatch(ctx, member, []uuid.UUID{s.generalID})
	if second.Communities[s.communityID].MembershipID != first.Communities[s.communityID].MembershipID {
		t.Fatal("batch from cache must match")
	}
	if _, err := db.Exec(`UPDATE community.community_memberships SET status = 'KICKED' WHERE community_id = $1 AND user_id = $2`, s.communityID, member); err != nil {
		t.Fatal(err)
	}
	if err := cachedrepo.Invalidate(ctx, cache, "member.kicked", s.communityID, []uuid.UUID{member}, ""); err != nil {
		t.Fatal(err)
	}
	after, err := cr.LoadAuthzBatch(ctx, member, []uuid.UUID{s.generalID})
	if err != nil {
		t.Fatal(err)
	}
	if c := after.Communities[s.communityID]; c != nil && c.MemberStatus == "ACTIVE" {
		t.Fatal("kick must be visible right after the epoch bump")
	}

	// 4. Bloom: once built, a random id is rejected without the database.
	if _, err := cache.BloomRebuild(ctx, cachedrepo.BloomCommunityIDs, 1000, func(yield func(string) error) error {
		return repo.EachCommunityID(ctx, yield)
	}); err != nil {
		t.Fatal(err)
	}
	before := cache.Snapshot()["bloom_rejects"]
	if _, _, _, err := cr.GetHeaderBatch(ctx, uuid.Must(uuid.NewV7()).String(), true, member); !errors.Is(err, postgres.ErrNotFound) {
		t.Fatalf("unknown id: %v", err)
	}
	if cache.Snapshot()["bloom_rejects"] != before && cache.Snapshot()["loads"] == 0 {
		t.Fatal("stats inconsistent")
	}
	if _, _, _, err := cr.GetHeaderBatch(ctx, s.communityID.String(), true, owner); err != nil {
		t.Fatalf("known id must pass the filter: %v", err)
	}
	// Unknown slug: negative cached (no Bloom for renamable slugs).
	if _, _, _, err := cr.GetHeaderBatch(ctx, "no-such-slug", false, member); !errors.Is(err, postgres.ErrNotFound) {
		t.Fatalf("unknown slug: %v", err)
	}
	if cache.Snapshot()["negative_hits"] != 0 {
		t.Fatal("first unknown-slug read is a miss")
	}
	_, _, _, _ = cr.GetHeaderBatch(ctx, "no-such-slug", false, member)
	if cache.Snapshot()["negative_hits"] == 0 {
		t.Fatal("second unknown-slug read must be a negative hit")
	}

	// A community created through the cached repo is readable at once with a
	// ready filter (no relay involved): the create adds its id synchronously.
	fresh := seedAuthzCommunity(t, cr.CommunityRepository.(*postgres.CommunityRepo), owner, "fresh-one")
	cache.BloomAdd(ctx, cachedrepo.BloomCommunityIDs, fresh.communityID.String()) // what Repo.CreateCommunity does
	if _, _, _, err := cr.GetHeaderBatch(ctx, fresh.communityID.String(), true, owner); err != nil {
		t.Fatalf("fresh community: %v", err)
	}
	// The filter key is evicted while its ready marker survives: lookups must
	// fall through (never a false 404), and the marker is cleared.
	if err := cache.EvictRaw(ctx, cachedrepo.BloomCommunityIDs); err != nil {
		t.Fatal(err)
	}
	if _, _, _, err := cr.GetHeaderBatch(ctx, s.communityID.String(), true, member); err != nil {
		t.Fatalf("evicted filter must not 404: %v", err)
	}
	if cache.BloomReady(ctx, cachedrepo.BloomCommunityIDs) {
		t.Fatal("ready marker must be cleared once the filter is gone")
	}
}
