package integration_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/devcldkai229/glitch/services/messaging/internal/adapters/outbound/identityclient"
	"github.com/devcldkai229/glitch/services/messaging/internal/adapters/outbound/postgres"
	"github.com/devcldkai229/glitch/services/messaging/internal/application/apperrors"
	"github.com/devcldkai229/glitch/services/messaging/internal/application/dmaccess"
	"github.com/devcldkai229/glitch/services/messaging/internal/application/pin"
	"github.com/devcldkai229/glitch/services/messaging/internal/application/sendmessage"
	"github.com/devcldkai229/glitch/services/messaging/internal/application/thread"
	"github.com/devcldkai229/glitch/services/messaging/internal/application/typing"
	"github.com/devcldkai229/glitch/services/messaging/internal/ports"
)

type recordTyping struct{ to, from, ch []uuid.UUID }

func (r *recordTyping) PublishTyping(_ context.Context, to, from, ch uuid.UUID) error {
	r.to, r.from, r.ch = append(r.to, to), append(r.from, from), append(r.ch, ch)
	return nil
}

// TestDirectMessageExtras (00016/00017): threads, pins by either participant,
// attachments scoped to the conversation, and typing to the peer only.
func TestDirectMessageExtras(t *testing.T) {
	pool, db := migrated(t)
	ctx := context.Background()
	dms := postgres.NewDirectRepo(pool)
	repo := postgres.NewMessageRepo(pool)
	threads := postgres.NewThreadRepo(pool)
	assets := postgres.NewAssetRepo(pool)
	a, b, x := uuid.Must(uuid.NewV7()), uuid.Must(uuid.NewV7()), uuid.Must(uuid.NewV7())
	community := &denyCommunity{}
	checker := &dmaccess.Checker{Community: community, CommunityBatch: community, DMs: dms, Eligibility: &fakeEligibility{reasons: map[[2]uuid.UUID]string{}}}
	users := &identityclient.MemoryResolver{Users: map[string]struct {
		ID     uuid.UUID
		Status string
	}{
		identityclient.Key("iss", "a"): {ID: a, Status: "ACTIVE"},
		identityclient.Key("iss", "b"): {ID: b, Status: "ACTIVE"},
		identityclient.Key("iss", "x"): {ID: x, Status: "ACTIVE"},
	}}
	conv, _, err := dms.Open(ctx, a, b, time.Now().UTC())
	if err != nil {
		t.Fatal(err)
	}
	send := &sendmessage.Handler{Users: users, Authz: checker, Repo: repo, Threads: threads}
	root, err := send.Handle(ctx, sendmessage.Input{Issuer: "iss", Subject: "a", ChannelID: conv.ID, ClientMessageID: uuid.Must(uuid.NewV7()), Body: "root"})
	if err != nil {
		t.Fatal(err)
	}

	// Thread: either participant opens it and replies; the reply keeps the DM scope.
	th := &thread.Handler{Users: users, Authz: checker, Threads: threads, Messages: repo}
	created, _, err := th.Create(ctx, thread.CreateInput{Issuer: "iss", Subject: "b", ChannelID: conv.ID, RootMessageID: root.DTO.ID})
	if err != nil {
		t.Fatalf("dm thread: %v", err)
	}
	if _, err := send.Handle(ctx, sendmessage.Input{Issuer: "iss", Subject: "a", ThreadID: &created.ID, ClientMessageID: uuid.Must(uuid.NewV7()), Body: "in thread"}); err != nil {
		t.Fatalf("dm thread reply: %v", err)
	}
	if n := countRows(t, db, `SELECT count(*) FROM messaging.messages WHERE thread_root_message_id=$1 AND community_id IS NULL AND direct_conversation_id=$2`, root.DTO.ID, conv.ID); n != 1 {
		t.Fatalf("dm thread replies=%d", n)
	}
	if n := countRows(t, db, `SELECT count(*) FROM messaging.threads WHERE id=$1 AND community_id IS NULL AND direct_conversation_id=$2 AND reply_count=1`, created.ID, conv.ID); n != 1 {
		t.Fatal("dm thread row scope/counter")
	}
	if _, _, err := th.Create(ctx, thread.CreateInput{Issuer: "iss", Subject: "x", ChannelID: conv.ID, RootMessageID: root.DTO.ID}); !errors.Is(err, apperrors.ErrNotFound) {
		t.Fatalf("stranger thread err=%v", err)
	}

	// Pins: both participants (no MANAGE_MESSAGES in a DM), nobody else.
	pins := &pin.Handler{Users: users, Authz: checker, Pins: postgres.NewPinRepo(pool), Messages: repo}
	if _, err := pins.Pin(ctx, pin.Input{Issuer: "iss", Subject: "b", ChannelID: conv.ID, MessageID: root.DTO.ID}); err != nil {
		t.Fatalf("participant pin: %v", err)
	}
	if _, err := pins.Pin(ctx, pin.Input{Issuer: "iss", Subject: "x", ChannelID: conv.ID, MessageID: root.DTO.ID}); !errors.Is(err, apperrors.ErrNotFound) {
		t.Fatalf("stranger pin err=%v", err)
	}
	if items, err := pins.List(ctx, pin.ListInput{Issuer: "iss", Subject: "a", ChannelID: conv.ID}); err != nil || len(items) != 1 {
		t.Fatalf("pins list: %d %v", len(items), err)
	}

	// Attachments: a DM upload attaches in its conversation only.
	mkAsset := func(conversation, community uuid.UUID) uuid.UUID {
		id := uuid.Must(uuid.NewV7())
		ok, err := assets.CreateAsset(ctx, ports.NewAsset{ID: id, OwnerUserID: a, CommunityID: community, DirectConversationID: conversation,
			ObjectKey: "messaging/dm/" + id.String(), Bucket: "b", OriginalFilename: "cat.png", ContentType: "image/png", SizeBytes: 10, QuotaPerHour: 1000})
		if err != nil || !ok {
			t.Fatalf("create dm asset: %v %v", ok, err)
		}
		if moved, err := assets.MarkUploaded(ctx, id, a); err != nil || !moved {
			t.Fatalf("mark uploaded: %v %v", moved, err)
		}
		return id
	}
	good := mkAsset(conv.ID, uuid.Nil)
	if _, err := send.Handle(ctx, sendmessage.Input{Issuer: "iss", Subject: "a", ChannelID: conv.ID, ClientMessageID: uuid.Must(uuid.NewV7()), AttachmentIDs: []uuid.UUID{good}}); err != nil {
		t.Fatalf("dm attachment send: %v", err)
	}
	foreign := mkAsset(uuid.Nil, uuid.Must(uuid.NewV7())) // a community upload
	if _, err := send.Handle(ctx, sendmessage.Input{Issuer: "iss", Subject: "a", ChannelID: conv.ID, ClientMessageID: uuid.Must(uuid.NewV7()), AttachmentIDs: []uuid.UUID{foreign}}); !errors.Is(err, apperrors.ErrAttachmentInvalid) {
		t.Fatalf("community asset into a DM err=%v", err)
	}
	if n := countRows(t, db, `SELECT count(*) FROM messaging.uploaded_assets WHERE id=$1 AND upload_state='FINALIZED' AND community_id IS NULL`, good); n != 1 {
		t.Fatal("dm asset must be FINALIZED with no community")
	}

	// Typing: to the peer only; strangers and community channels are 404.
	rec := &recordTyping{}
	ty := &typing.Handler{Users: users, Access: checker, Publisher: rec}
	if err := ty.Handle(ctx, "iss", "a", conv.ID); err != nil || len(rec.to) != 1 || rec.to[0] != b || rec.from[0] != a {
		t.Fatalf("typing: %+v err=%v", rec, err)
	}
	if err := ty.Handle(ctx, "iss", "x", conv.ID); !errors.Is(err, apperrors.ErrNotFound) {
		t.Fatalf("stranger typing err=%v", err)
	}
	if err := ty.Handle(ctx, "iss", "a", uuid.Must(uuid.NewV7())); !errors.Is(err, apperrors.ErrNotFound) {
		t.Fatalf("non-DM typing err=%v", err)
	}
}
