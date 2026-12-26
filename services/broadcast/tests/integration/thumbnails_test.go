package integration_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/devcldkai229/glitch/services/broadcast/internal/adapters/outbound/postgres"
	"github.com/devcldkai229/glitch/services/broadcast/internal/domain/live"
	"github.com/devcldkai229/glitch/services/broadcast/internal/ports"
)

// TestThumbnailsStore (GL-ADR-044): the topic is stored; one claim per
// interval across replicas; the image is bounded by the table's CHECK; the
// row goes with its broadcast.
func TestThumbnailsStore(t *testing.T) {
	pool := migrated(t)
	ctx := context.Background()
	s := &postgres.Store{Pool: pool}
	now := time.Now().UTC().Truncate(time.Microsecond)
	topic := "gaming.rpg"
	b := live.Broadcast{ID: uuid.Must(uuid.NewV7()), HostID: uuid.Must(uuid.NewV7()), Origin: live.OriginPersonal, Title: "T",
		Orientation: "PORTRAIT", Audience: live.AudiencePublic, TopicKey: &topic, GiftsEnabled: true, ChatMode: "OPEN",
		StreamKey: live.NewStreamKey(), CreatedAt: now}
	if err := s.Create(ctx, b); err != nil {
		t.Fatal(err)
	}
	if got, err := s.Get(ctx, b.ID); err != nil || got.TopicKey == nil || *got.TopicKey != topic {
		t.Fatalf("topic stored: %v", err)
	}
	if at, err := s.ThumbnailAt(ctx, b.ID); err != nil || at != nil {
		t.Fatalf("no thumbnail yet: %v %v", at, err)
	}
	if _, _, err := s.Thumbnail(ctx, b.ID); !errors.Is(err, ports.ErrNotFound) {
		t.Fatalf("missing thumbnail: %v", err)
	}
	every := 30 * time.Second
	if ok, err := s.ClaimThumbnail(ctx, b.ID, 1, every, now); err != nil || !ok {
		t.Fatalf("first claim: %v %v", ok, err)
	}
	// A claimed row (no image yet) still has no thumbnail.
	if _, _, err := s.Thumbnail(ctx, b.ID); !errors.Is(err, ports.ErrNotFound) {
		t.Fatalf("claimed but not taken: %v", err)
	}
	if ok, _ := s.ClaimThumbnail(ctx, b.ID, 1, every, now.Add(10*time.Second)); ok {
		t.Fatal("a second replica claimed inside the interval")
	}
	jpeg := []byte{0xFF, 0xD8, 1, 2, 0xFF, 0xD9}
	if err := s.SaveThumbnail(ctx, b.ID, 1, jpeg, now); err != nil {
		t.Fatal(err)
	}
	img, at, err := s.Thumbnail(ctx, b.ID)
	if err != nil || len(img) != len(jpeg) || !at.Equal(now) {
		t.Fatalf("read back: %v %v", err, at)
	}
	if ok, _ := s.ClaimThumbnail(ctx, b.ID, 1, every, now.Add(31*time.Second)); !ok {
		t.Fatal("stale claim is taken over")
	}
	if err := s.SaveThumbnail(ctx, b.ID, 1, make([]byte, 300<<10), now); err == nil {
		t.Fatal("oversized image accepted")
	}
	if _, err := pool.Exec(ctx, `DELETE FROM broadcast.broadcast_roles WHERE broadcast_id = $1`, b.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `DELETE FROM broadcast.broadcasts WHERE id = $1`, b.ID); err != nil {
		t.Fatal(err)
	}
	var n int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM broadcast.broadcast_thumbnails WHERE broadcast_id = $1`, b.ID).Scan(&n); err != nil || n != 0 {
		t.Fatalf("thumbnail goes with its broadcast: %d %v", n, err)
	}
}
