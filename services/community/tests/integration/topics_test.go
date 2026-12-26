package integration_test

import (
	"context"
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/devcldkai229/glitch/services/community/internal/adapters/outbound/postgres"
	"github.com/devcldkai229/glitch/services/community/internal/domain/role"
	"github.com/devcldkai229/glitch/services/community/internal/ports"
)

// settings.topic_keys is written on create, merged on PATCH without touching
// rules/ai (and vice versa), and surfaced by header, preview and discover.
func TestCommunityTopicKeysRoundTrip(t *testing.T) {
	dsn, cleanup := startPostgres(t)
	t.Cleanup(cleanup)
	migrateCommunity(t, dsn)
	repo := openRepo(t, dsn)
	ctx := context.Background()

	owner := uuid.Must(uuid.NewV7())
	created, err := repo.CreateCommunity(ctx, ports.CreateCommunityInput{
		ID: uuid.Must(uuid.NewV7()), OwnerUserID: owner,
		Slug: "night-readers", SlugNormalized: "night-readers", Name: "Night Readers",
		Visibility: "PUBLIC", JoinPolicy: "OPEN", TopicKeys: []string{"entertainment.books", "learning.history"},
		EveryoneAllow: role.EveryoneDefaultAllow,
		RoleID:        uuid.Must(uuid.NewV7()), MembershipID: uuid.Must(uuid.NewV7()),
		CategoryID: uuid.Must(uuid.NewV7()), GeneralID: uuid.Must(uuid.NewV7()),
		AnnouncementsID: uuid.Must(uuid.NewV7()), AuditID: uuid.Must(uuid.NewV7()),
		OutboxCommunity: uuid.Must(uuid.NewV7()), OutboxGeneral: uuid.Must(uuid.NewV7()),
		OutboxAnnounce: uuid.Must(uuid.NewV7()), Now: time.Now().UTC(),
	})
	if err != nil {
		t.Fatalf("create: %v", err)
	}
	hdr, _, _, err := repo.GetHeaderBatch(ctx, created.ID.String(), true, owner)
	if err != nil || !slices.Equal(hdr.TopicKeys, []string{"entertainment.books", "learning.history"}) {
		t.Fatalf("header topics=%v err=%v", hdr.TopicKeys, err)
	}

	patch := func(in ports.PatchCommunityInput) ports.CommunityHeader {
		t.Helper()
		in.ID, in.ActorUserID = created.ID, owner
		in.AuditID, in.OutboxID, in.AIOutboxID = uuid.Must(uuid.NewV7()), uuid.Must(uuid.NewV7()), uuid.Must(uuid.NewV7())
		in.Now = time.Now().UTC()
		out, err := repo.PatchCommunity(ctx, in)
		if err != nil {
			t.Fatalf("patch: %v", err)
		}
		return out
	}

	rules := []string{"Be kind"}
	hdr = patch(ports.PatchCommunityInput{ExpectedVersion: hdr.Version, Rules: &rules,
		AI: &ports.AISettings{Enabled: true}})
	if !slices.Equal(hdr.TopicKeys, []string{"entertainment.books", "learning.history"}) {
		t.Fatalf("rules/ai patch dropped topics: %v", hdr.TopicKeys)
	}

	topics := []string{"gaming.rpg"}
	hdr = patch(ports.PatchCommunityInput{ExpectedVersion: hdr.Version, TopicKeys: &topics})
	if !slices.Equal(hdr.TopicKeys, topics) || !slices.Equal(hdr.Rules, rules) || !hdr.AI.Enabled {
		t.Fatalf("topics patch: topics=%v rules=%v ai=%v", hdr.TopicKeys, hdr.Rules, hdr.AI)
	}

	// Stale version: optimistic concurrency still applies to settings-only patches.
	stale := []string{"tech"}
	_, err = repo.PatchCommunity(ctx, ports.PatchCommunityInput{ID: created.ID, ExpectedVersion: hdr.Version - 1,
		TopicKeys: &stale, ActorUserID: owner, AuditID: uuid.Must(uuid.NewV7()), OutboxID: uuid.Must(uuid.NewV7()),
		AIOutboxID: uuid.Must(uuid.NewV7()), Now: time.Now().UTC()})
	if !errors.Is(err, postgres.ErrVersionConflict) {
		t.Fatalf("stale patch: want ErrVersionConflict, got %v", err)
	}

	rows, err := repo.Discover(ctx, 10, nil)
	if err != nil || len(rows) != 1 || !slices.Equal(rows[0].TopicKeys, topics) {
		t.Fatalf("discover rows=%+v err=%v", rows, err)
	}
	preview, err := repo.GetPreviewBatch(ctx, "night-readers", false)
	if err != nil || !slices.Equal(preview.Header.TopicKeys, topics) {
		t.Fatalf("preview topics err=%v", err)
	}
}
