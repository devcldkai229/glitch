package integration_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/devcldkai229/glitch/services/messaging/internal/adapters/outbound/postgres"
	"github.com/devcldkai229/glitch/services/messaging/internal/domain/message"
	"github.com/devcldkai229/glitch/services/messaging/internal/ports"
)

// seedStickerPack inserts one ACTIVE pack with n ACTIVE stickers; returns the sticker ids.
func seedStickerPack(t *testing.T, pool *pgxpool.Pool, slug string, n int, keywords []string) (uuid.UUID, []uuid.UUID) {
	t.Helper()
	ctx := context.Background()
	pack := uuid.Must(uuid.NewV7())
	if _, err := pool.Exec(ctx, `
		INSERT INTO messaging.sticker_packs (id, slug, name_en, name_vi, kind, category, source, license, attribution, source_url, sticker_count)
		VALUES ($1, $2, 'Cats', 'Mèo', 'STICKER', 'meo', 'GLITCH', 'GLITCH-ORIGINAL', 'test', 'https://example.test', $3)`,
		pack, slug, n); err != nil {
		t.Fatal(err)
	}
	ids := make([]uuid.UUID, n)
	for i := range ids {
		ids[i] = uuid.Must(uuid.NewV7())
		sha := make([]byte, 32)
		copy(sha, ids[i][:])
		if _, err := pool.Exec(ctx, `
			INSERT INTO messaging.stickers (id, pack_id, position, name_en, name_vi, keywords, format, content_type,
			    animated, width, height, size_bytes, object_key, thumb_object_key, sha256)
			VALUES ($1, $2, $3, $6, $7, $4, 'WEBP', 'image/webp', true, 320, 320, 1000, $8, $9, $5)`,
			ids[i], pack, i, keywords, sha, fmt.Sprintf("cat %d", i), fmt.Sprintf("mèo %d", i),
			"stickers/"+ids[i].String()+".webp", "stickers/thumbs/"+ids[i].String()+".webp"); err != nil {
			t.Fatal(err)
		}
	}
	return pack, ids
}

// A sticker message commits atomically with recents and an outbox payload that
// names the sticker; HIDDEN stickers are refused with nothing written; the
// sticker is never an attachment, so deleting the message leaves it intact.
func TestSendStickerAtomicRecentsAndDelete(t *testing.T) {
	pool, _ := migrated(t)
	ctx := context.Background()
	repo := postgres.NewMessageRepo(pool)
	stickers := postgres.NewStickerRepo(pool)
	_, ids := seedStickerPack(t, pool, "test-cats", 3, []string{"meo", "cat"})
	community, channel, author := uuid.Must(uuid.NewV7()), uuid.Must(uuid.NewV7()), uuid.Must(uuid.NewV7())

	in := sendInput(community, channel, author, "")
	in.StickerID = &ids[0]
	m, err := repo.Send(ctx, in)
	if err != nil {
		t.Fatal(err)
	}
	dtos, err := repo.Enrich(ctx, author, []message.Message{m})
	if err != nil || dtos[0].Sticker == nil || dtos[0].Sticker.ID != ids[0] || dtos[0].Sticker.PackName != "Cats" {
		t.Fatalf("enrich sticker: %+v %v", dtos, err)
	}

	var payload map[string]any
	var raw []byte
	if err := pool.QueryRow(ctx, `SELECT payload FROM messaging.outbox_events WHERE event_id = $1`, in.OutboxEventID).Scan(&raw); err != nil {
		t.Fatal(err)
	}
	_ = json.Unmarshal(raw, &payload)
	if payload["sticker_id"] != ids[0].String() || payload["sticker_name"] != "cat 0" || payload["body"] != "" {
		t.Fatalf("payload: %v", payload)
	}

	rec, err := stickers.Recents(ctx, author)
	if err != nil || len(rec) != 1 || rec[0].ID != ids[0] {
		t.Fatalf("recents: %v %v", rec, err)
	}

	// HIDDEN sticker → refused, nothing written (seq not consumed).
	if _, err := pool.Exec(ctx, `UPDATE messaging.stickers SET state = 'HIDDEN' WHERE id = $1`, ids[1]); err != nil {
		t.Fatal(err)
	}
	bad := sendInput(community, channel, author, "")
	bad.StickerID = &ids[1]
	if _, err := repo.Send(ctx, bad); !errors.Is(err, ports.ErrStickerInvalid) {
		t.Fatalf("hidden sticker: %v", err)
	}
	var n int
	_ = pool.QueryRow(ctx, `SELECT count(*) FROM messaging.messages WHERE channel_id = $1`, channel).Scan(&n)
	if n != 1 {
		t.Fatalf("refused send must write nothing, messages=%d", n)
	}

	// Edit refused by the SQL guard; delete tombstones only the message.
	if _, err := repo.Edit(ctx, channel, m.ID, author, "text now", m.Version, uuid.Must(uuid.NewV7()), uuid.Must(uuid.NewV7()), time.Now().UTC()); err == nil {
		t.Fatal("sticker message must not be editable")
	}
	if _, err := repo.Delete(ctx, channel, m.ID, author, false, uuid.Must(uuid.NewV7()), time.Now().UTC()); err != nil {
		t.Fatalf("delete: %v", err)
	}
	var state string
	_ = pool.QueryRow(ctx, `SELECT state FROM messaging.stickers WHERE id = $1`, ids[0]).Scan(&state)
	if state != "ACTIVE" {
		t.Fatalf("deleting a message must not touch the sticker: %s", state)
	}

	// Recents keep the last 30 only.
	_, many := seedStickerPack(t, pool, "test-many", 35, []string{"x"})
	for _, id := range many {
		in := sendInput(community, channel, author, "")
		in.StickerID = &id
		if _, err := repo.Send(ctx, in); err != nil {
			t.Fatal(err)
		}
	}
	_ = pool.QueryRow(ctx, `SELECT count(*) FROM messaging.sticker_recents WHERE user_id = $1`, author).Scan(&n)
	if n > 31 {
		t.Fatalf("recents must be trimmed to ~30, got %d", n)
	}
}

func TestStickerCatalogSearchPagingFavorites(t *testing.T) {
	pool, _ := migrated(t)
	ctx := context.Background()
	repo := postgres.NewStickerRepo(pool)
	pack, ids := seedStickerPack(t, pool, "test-search", 50, []string{"meo", "cuoi", "cat"})

	page, err := repo.ListPackStickers(ctx, pack, -1, 49)
	if err != nil || len(page) != 49 || page[0].ID != ids[0] {
		t.Fatalf("page 1: %d %v", len(page), err)
	}
	page, _ = repo.ListPackStickers(ctx, pack, 47, 49)
	if len(page) != 2 || page[0].ID != ids[48] {
		t.Fatalf("keyset page: %d", len(page))
	}

	for _, terms := range [][]string{{"meo"}, {"cu"}, {"cat"}} {
		got, err := repo.Search(ctx, terms, 60)
		if err != nil || len(got) == 0 {
			t.Fatalf("search %v: %d %v", terms, len(got), err)
		}
	}
	if got, _ := repo.Search(ctx, []string{"zzz"}, 60); len(got) != 0 {
		t.Fatalf("no match expected: %d", len(got))
	}

	user := uuid.Must(uuid.NewV7())
	for i := 0; i < 2; i++ { // idempotent
		if err := repo.AddFavorite(ctx, user, ids[3]); err != nil {
			t.Fatal(err)
		}
	}
	if err := repo.AddFavorite(ctx, user, uuid.Must(uuid.NewV7())); !errors.Is(err, ports.ErrStickerInvalid) {
		t.Fatalf("unknown sticker favorite: %v", err)
	}
	favs, _ := repo.Favorites(ctx, user)
	if len(favs) != 1 || favs[0].ID != ids[3] {
		t.Fatalf("favorites: %v", favs)
	}
	_ = repo.RemoveFavorite(ctx, user, ids[3])
	if favs, _ = repo.Favorites(ctx, user); len(favs) != 0 {
		t.Fatalf("remove favorite: %v", favs)
	}

	f, err := repo.GetFile(ctx, ids[0], true)
	if err != nil || f.ObjectKey != "stickers/thumbs/"+ids[0].String()+".webp" || f.ContentType != "image/webp" {
		t.Fatalf("thumb file: %+v %v", f, err)
	}
}
