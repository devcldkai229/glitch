package integration_test

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/devcldkai229/glitch/services/publishing/internal/adapters/outbound/postgres"
	"github.com/devcldkai229/glitch/services/publishing/internal/domain/glint"
	"github.com/devcldkai229/glitch/services/publishing/internal/ports"
)

// TestStoreGlintLifecycle drives the real SQL: draft with a video, publish
// waits in PROCESSING, the worker's SCAN → TRANSCODE publishes it, a stale
// worker is fenced off, outbox rows are written, lists page by keyset,
// reactions / comments move the counters, the placement cap holds under
// concurrency and a deleted Glint invalidates its placements.
func TestStoreGlintLifecycle(t *testing.T) {
	pool := migrated(t)
	ctx := context.Background()
	s := &postgres.Store{Pool: pool}
	id := func() uuid.UUID { return uuid.Must(uuid.NewV7()) }
	author, viewer, community, channel := id(), id(), id(), id()
	now := time.Now().UTC().Truncate(time.Microsecond)

	asset := id()
	if err := s.CreateAsset(ctx, ports.Asset{ID: asset, OwnerID: author, Kind: glint.KindVideo, State: "PENDING_UPLOAD",
		ContentType: "video/mp4", SizeBytes: 100, QuarantineKey: "glints/quarantine/" + asset.String()}); err != nil {
		t.Fatal(err)
	}
	// Someone else's asset cannot be attached.
	if _, err := s.CreateGlint(ctx, ports.NewGlint{ID: id(), AuthorID: viewer, Origin: glint.OriginPersonal, Format: glint.FormatVideo,
		Audience: glint.AudiencePublic, Media: []ports.NewMedia{{AssetID: asset}}, Now: now}); !errors.Is(err, ports.ErrNotFound) {
		t.Fatalf("foreign asset attached: %v", err)
	}
	g, err := s.CreateGlint(ctx, ports.NewGlint{ID: id(), AuthorID: author, Origin: glint.OriginChannel, CommunityID: &community,
		ChannelID: &channel, Format: glint.FormatVideo, Caption: "demo", Audience: glint.AudienceChannel, AllowComments: true,
		Topics: []string{"robotics"}, Media: []ports.NewMedia{{AssetID: asset}}, Now: now})
	if err != nil || g.State != glint.StateDraft || len(g.Media) != 1 || len(g.Topics) != 1 {
		t.Fatalf("create: %+v %v", g, err)
	}
	if _, err := s.CompleteUpload(ctx, asset, author, 100, now); err != nil {
		t.Fatal(err)
	}
	g, err = s.RequestPublish(ctx, g.ID, g.Version, now)
	if err != nil || g.State != glint.StateProcessing {
		t.Fatalf("publish before READY must wait: %s %v", g.State, err)
	}
	if _, err := s.RequestPublish(ctx, g.ID, 1, now); !errors.Is(err, ports.ErrConflict) {
		t.Fatalf("stale version: %v", err)
	}

	// Worker: SCAN, then TRANSCODE. A second claim while leased gets nothing.
	j, ok, err := s.ClaimJob(ctx, "w1", time.Minute, now)
	if err != nil || !ok || j.Type != "SCAN" {
		t.Fatalf("claim scan: %+v %v %v", j, ok, err)
	}
	if _, ok, _ := s.ClaimJob(ctx, "w2", time.Minute, now); ok {
		t.Fatal("a leased job was claimed twice")
	}
	w, h, d := 1280, 720, 4000
	if err := s.ScanDone(ctx, j, ports.ProbeResult{ContentType: "video/mp4", Width: &w, Height: &h, DurationMS: &d}, now); err != nil {
		t.Fatal(err)
	}
	j2, ok, err := s.ClaimJob(ctx, "w1", time.Minute, now)
	if err != nil || !ok || j2.Type != "TRANSCODE" {
		t.Fatalf("claim transcode: %+v %v %v", j2, ok, err)
	}
	// Lease expiry: another worker re-claims with a higher fence; the slow one is fenced off.
	j3, ok, err := s.ClaimJob(ctx, "w2", time.Minute, now.Add(2*time.Minute))
	if err != nil || !ok || j3.Fence <= j2.Fence {
		t.Fatalf("re-claim after lease expiry: %+v %v %v", j3, ok, err)
	}
	poster := "glints/media/x/poster.jpg"
	outs := []ports.RenditionOut{{Profile: "720p", Codec: "h264", ObjectKey: "glints/media/x/720p.mp4", ContentType: "video/mp4", Width: &w, Height: &h}}
	if err := s.TranscodeDone(ctx, j2, outs, &poster, now); !errors.Is(err, ports.ErrConflict) {
		t.Fatalf("stale worker must be fenced off: %v", err)
	}
	if err := s.TranscodeDone(ctx, j3, outs, &poster, now); err != nil {
		t.Fatal(err)
	}
	g, err = s.GetGlint(ctx, g.ID)
	if err != nil || g.State != glint.StatePublished || g.PublishedAt == nil || len(g.Media[0].Renditions) != 1 || g.Media[0].PosterKey == nil {
		t.Fatalf("published after READY: %+v %v", g, err)
	}
	var events int
	_ = pool.QueryRow(ctx, `SELECT count(*) FROM publishing.outbox_events WHERE event_type = 'glint.published' AND aggregate_id = $1`, g.ID).Scan(&events)
	if events != 1 {
		t.Fatalf("glint.published events=%d", events)
	}

	// Channel list: keyset across pages of a second channel too (merge).
	other := id()
	for i := 0; i < 5; i++ {
		at := now.Add(time.Duration(i+1) * time.Second)
		ng, err := s.CreateGlint(ctx, ports.NewGlint{ID: id(), AuthorID: author, Origin: glint.OriginChannel, CommunityID: &community,
			ChannelID: &other, Format: glint.FormatText, Caption: fmt.Sprintf("t%d", i), Audience: glint.AudienceChannel, Now: at})
		if err != nil {
			t.Fatal(err)
		}
		if _, err := s.RequestPublish(ctx, ng.ID, ng.Version, at); err != nil {
			t.Fatal(err)
		}
	}
	p1, err := s.ListChannels(ctx, []uuid.UUID{channel, other}, ports.ListQuery{Limit: 4})
	if err != nil || len(p1) != 4 {
		t.Fatalf("page1: %v %v", p1, err)
	}
	last, _ := s.GetGlint(ctx, p1[3])
	p2, err := s.ListChannels(ctx, []uuid.UUID{channel, other}, ports.ListQuery{Limit: 4, Before: &ports.Cursor{At: *last.PublishedAt, ID: last.ID}})
	if err != nil || len(p2) != 2 {
		t.Fatalf("page2: %v %v", p2, err)
	}
	seen := map[uuid.UUID]bool{}
	for _, x := range append(p1, p2...) {
		if seen[x] {
			t.Fatal("duplicate across pages")
		}
		seen[x] = true
	}

	// Reactions and comments move the counters exactly once.
	if n, _ := s.SetReaction(ctx, g.ID, viewer, "like", true); n != 1 {
		t.Fatalf("react=%d", n)
	}
	if n, _ := s.SetReaction(ctx, g.ID, viewer, "like", true); n != 1 {
		t.Fatalf("repeat react=%d", n)
	}
	if n, _ := s.SetReaction(ctx, g.ID, viewer, "like", false); n != 0 {
		t.Fatalf("unreact=%d", n)
	}
	top, err := s.AddComment(ctx, glint.Comment{ID: id(), GlintID: g.ID, AuthorID: viewer, Body: "nice", CreatedAt: now})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.AddComment(ctx, glint.Comment{ID: id(), GlintID: g.ID, AuthorID: author, ParentID: &top.ID, Body: "thanks", CreatedAt: now}); err != nil {
		t.Fatal(err)
	}
	if err := s.DeleteComment(ctx, top.ID, "DELETED", now); err != nil {
		t.Fatal(err)
	}
	g, _ = s.GetGlint(ctx, g.ID)
	if g.CommentCount != 1 {
		t.Fatalf("comment_count=%d", g.CommentCount)
	}

	// Placement cap: 12 concurrent features on one surface → exactly 10.
	ids := make([]uuid.UUID, 12)
	for i := range ids {
		ng, _ := s.CreateGlint(ctx, ports.NewGlint{ID: id(), AuthorID: author, Origin: glint.OriginCommunity, CommunityID: &community,
			Format: glint.FormatText, Caption: "c", Audience: glint.AudienceMembers, Now: now})
		_, _ = s.RequestPublish(ctx, ng.ID, ng.Version, now)
		ids[i] = ng.ID
	}
	var wg sync.WaitGroup
	var mu sync.Mutex
	limited := 0
	for _, gid := range ids {
		wg.Add(1)
		go func(gid uuid.UUID) {
			defer wg.Done()
			_, _, err := s.Place(ctx, ports.Placement{ID: id(), GlintID: gid, SurfaceType: "COMMUNITY_FEATURED", SurfaceID: community, PlacedBy: author}, now)
			if errors.Is(err, ports.ErrLimit) {
				mu.Lock()
				limited++
				mu.Unlock()
			} else if err != nil {
				t.Errorf("place: %v", err)
			}
		}(gid)
	}
	wg.Wait()
	ps, _ := s.Placements(ctx, "COMMUNITY_FEATURED", community)
	if len(ps) != 10 || limited != 2 {
		t.Fatalf("placements=%d limited=%d", len(ps), limited)
	}
	// Deleting a featured Glint invalidates its placement and frees a slot.
	if _, err := s.SetGone(ctx, ps[0].GlintID, glint.StateDeleted, author, now); err != nil {
		t.Fatal(err)
	}
	if ps, _ = s.Placements(ctx, "COMMUNITY_FEATURED", community); len(ps) != 9 {
		t.Fatalf("after delete placements=%d", len(ps))
	}
	if _, created, err := s.Place(ctx, ports.Placement{ID: id(), GlintID: ids[11], SurfaceType: "COMMUNITY_FEATURED", SurfaceID: community, PlacedBy: author}, now); err != nil {
		t.Fatalf("freed slot: %v %v", created, err)
	}
}
