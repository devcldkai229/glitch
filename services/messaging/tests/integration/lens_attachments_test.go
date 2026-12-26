package integration_test

import (
	"context"
	"testing"
	"time"

	"github.com/devcldkai229/glitch/services/messaging/internal/adapters/outbound/postgres"
	"github.com/devcldkai229/glitch/services/messaging/internal/domain/message"
	"github.com/devcldkai229/glitch/services/messaging/internal/ports"
	"github.com/google/uuid"
)

// Lens (AI-9) lists files of active, visible messages in seq order, and pages
// by messages so a cursor always moves forward.
func TestLensChannelAttachments(t *testing.T) {
	pool, db := migrated(t)
	ctx := context.Background()
	msgs := postgres.NewMessageRepo(pool)
	assets := postgres.NewAssetRepo(pool)
	community, channel, author := uuid.Must(uuid.NewV7()), uuid.Must(uuid.NewV7()), uuid.Must(uuid.NewV7())

	send := func(ch uuid.UUID, body string, ids ...uuid.UUID) message.Message {
		m, err := msgs.Send(ctx, ports.SendInput{
			MessageID: uuid.Must(uuid.NewV7()), OutboxEventID: uuid.Must(uuid.NewV7()),
			CommunityID: community, ChannelID: ch, AuthorUserID: author, ClientMessageID: uuid.Must(uuid.NewV7()),
			BodyText: body, BodyFormat: message.BodyFormatPlain, AttachmentIDs: ids, Now: time.Now().UTC(),
		})
		if err != nil {
			t.Fatal(err)
		}
		return m
	}

	a1, a2 := uploadedAsset(t, assets, author, community), uploadedAsset(t, assets, author, community)
	m1 := send(channel, "", a1, a2)
	send(channel, "no files")
	hidden := uploadedAsset(t, assets, author, community)
	mh := send(channel, "", hidden)
	a3 := uploadedAsset(t, assets, author, community)
	m3 := send(channel, "", a3)
	elsewhere := uploadedAsset(t, assets, author, community)
	send(uuid.Must(uuid.NewV7()), "", elsewhere)
	if _, err := db.Exec(`UPDATE messaging.messages SET moderation_state = 'RESTRICTED' WHERE id = $1`, mh.ID); err != nil {
		t.Fatal(err)
	}

	items, last, more, err := assets.ChannelAttachments(ctx, channel, 0, 1)
	if err != nil || !more || last != m1.ChannelSeq || len(items) != 2 || items[0].AssetID != a1 || items[1].AssetID != a2 {
		t.Fatalf("page 1: items=%+v last=%d more=%v err=%v", items, last, more, err)
	}
	if items[0].ScanState != "PENDING" || items[0].SizeBytes != 10 || items[0].ChannelSeq != m1.ChannelSeq {
		t.Fatalf("page 1 fields: %+v", items[0])
	}
	items, last, more, err = assets.ChannelAttachments(ctx, channel, last, 5)
	if err != nil || more || last != m3.ChannelSeq || len(items) != 1 || items[0].AssetID != a3 {
		t.Fatalf("page 2 (restricted message skipped): items=%+v last=%d more=%v err=%v", items, last, more, err)
	}
	if items, _, more, _ = assets.ChannelAttachments(ctx, channel, last, 5); len(items) != 0 || more {
		t.Fatalf("past the end: %+v", items)
	}

	acc, err := assets.GetAccess(ctx, a3)
	if err != nil || acc.SizeBytes != 10 || acc.ChannelID != channel {
		t.Fatalf("access=%+v err=%v", acc, err)
	}
}
