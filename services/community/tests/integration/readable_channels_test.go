package integration_test

import (
	"context"
	"database/sql"
	"slices"
	"testing"
	"time"

	"github.com/devcldkai229/glitch/services/community/internal/application/internalauthz"
	"github.com/devcldkai229/glitch/services/community/internal/domain/role"
	"github.com/devcldkai229/glitch/services/community/internal/ports"
	"github.com/google/uuid"
)

// TestReadableChannelsAndAISettings runs ReadableChannels against real SQL
// (directory + authz batch) and checks settings.ai round-trips with its outbox event.
func TestReadableChannelsAndAISettings(t *testing.T) {
	dsn, cleanup := startPostgres(t)
	t.Cleanup(cleanup)
	migrateCommunity(t, dsn)
	repo := openRepo(t, dsn)
	ctx := context.Background()
	db, err := sql.Open("pgx", dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })

	owner := uuid.Must(uuid.NewV7())
	member := uuid.Must(uuid.NewV7())
	stranger := uuid.Must(uuid.NewV7())
	a := seedAuthzCommunity(t, repo, owner, "readable-a")
	joinActive(t, repo, a.communityID, member)
	insertOverride(t, db, a.communityID, a.announceID, "ROLE", a.everyoneRoleID,
		role.PermissionSet{}, role.PermissionSet{}.With(role.BitViewChannel))

	h := &internalauthz.ReadableHandler{Repo: repo, Directory: repo}

	t.Run("member_gets_only_visible", func(t *testing.T) {
		out, err := h.Handle(ctx, internalauthz.ReadableInput{UserID: member, CommunityID: a.communityID})
		if err != nil {
			t.Fatal(err)
		}
		if !slices.Contains(out.ChannelIDs, a.generalID) || slices.Contains(out.ChannelIDs, a.announceID) {
			t.Fatalf("got %v", out.ChannelIDs)
		}
		if out.AIEnabled {
			t.Fatal("AI must default to disabled")
		}
	})
	t.Run("owner_gets_all", func(t *testing.T) {
		out, err := h.Handle(ctx, internalauthz.ReadableInput{UserID: owner, CommunityID: a.communityID})
		if err != nil || len(out.ChannelIDs) != 2 {
			t.Fatalf("got %v %v", out.ChannelIDs, err)
		}
	})
	t.Run("stranger_gets_none", func(t *testing.T) {
		out, err := h.Handle(ctx, internalauthz.ReadableInput{UserID: stranger, CommunityID: a.communityID})
		if err != nil || len(out.ChannelIDs) != 0 {
			t.Fatalf("got %v %v", out.ChannelIDs, err)
		}
	})

	t.Run("ai_settings_round_trip", func(t *testing.T) {
		hdr, err := repo.GetHeaderByID(ctx, a.communityID)
		if err != nil {
			t.Fatal(err)
		}
		rules := []string{"be kind"}
		out, err := repo.PatchCommunity(ctx, ports.PatchCommunityInput{
			ID: a.communityID, ExpectedVersion: hdr.Version, Rules: &rules,
			AI:          &ports.AISettings{Enabled: true, DisabledChannelIDs: []uuid.UUID{a.announceID}},
			ActorUserID: owner, AuditID: uuid.Must(uuid.NewV7()), OutboxID: uuid.Must(uuid.NewV7()),
			AIOutboxID: uuid.Must(uuid.NewV7()), Now: time.Now().UTC(),
		})
		if err != nil {
			t.Fatal(err)
		}
		if !out.AI.Enabled || len(out.AI.DisabledChannelIDs) != 1 || len(out.Rules) != 1 {
			t.Fatalf("patch result %+v", out)
		}
		again, err := repo.GetHeaderByID(ctx, a.communityID)
		if err != nil || !again.AI.Enabled || again.Rules[0] != "be kind" {
			t.Fatalf("reload %+v %v", again, err)
		}
		var n int
		if err := db.QueryRow(`SELECT count(*) FROM community.outbox_events
			WHERE aggregate_id = $1 AND event_type = 'community.ai_settings_changed'`, a.communityID).Scan(&n); err != nil || n != 1 {
			t.Fatalf("outbox rows=%d err=%v", n, err)
		}
		dir, found, err := repo.LoadCommunityChannels(ctx, a.communityID)
		if err != nil || !found || !dir.AI.Enabled || len(dir.Channels) != 2 || dir.CommunityState != "ACTIVE" {
			t.Fatalf("directory %+v found=%v err=%v", dir, found, err)
		}
	})
}
