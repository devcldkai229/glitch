package unit_test

import (
	"context"
	"testing"
	"time"

	"github.com/devcldkai229/glitch/services/notification/internal/adapters/outbound/communityclient"
	"github.com/devcldkai229/glitch/services/notification/internal/adapters/outbound/identityclient"
	"github.com/devcldkai229/glitch/services/notification/internal/application/fanout"
	"github.com/devcldkai229/glitch/services/notification/internal/domain/notification"
	"github.com/devcldkai229/glitch/services/notification/internal/domain/preference"
	"github.com/devcldkai229/glitch/services/notification/internal/ports"
	"github.com/google/uuid"
)

// GL-ADR-031: friend events become FRIEND_REQUEST / FRIEND_ACCEPTED rows for
// payload user_id; blocks and the global in-app switch drop them; DM messages
// never create bell rows (and never reach Community).
func TestFriendNotificationsAndDMSkip(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	alice, bob, carol, dave := id(), id(), id(), id()
	off := false
	store := &memStore{rows: map[string]ports.NewNotification{}, changed: map[uuid.UUID]*string{},
		prefs: []preference.Preference{{UserID: dave, ScopeType: preference.ScopeGlobal, DeliverInApp: off}}}
	blocks := &identityclient.MemoryBlocks{Pairs: map[uuid.UUID]map[uuid.UUID]bool{carol: {alice: true}}}
	// Community knows nothing: a DM reaching it would be a bug.
	h := &fanout.Handler{Store: store, Prefs: store, Community: &communityclient.Memory{}, Blocks: blocks, Now: time.Now}

	res, err := h.Handle(ctx, envelope(t, "identity.friend.requested", map[string]any{
		"user_id": bob, "actor_user_id": alice, "friendship_id": id(), "status": "PENDING"}))
	if err != nil || len(res.Inserted) != 1 || res.Inserted[0].Type != notification.TypeFriendRequest {
		t.Fatalf("request: %+v %v", res, err)
	}
	for _, r := range store.rows {
		if r.RecipientID != bob || r.ActorID == nil || *r.ActorID != alice || r.CommunityID != nil || *r.Title != "identity.friend.requested" {
			t.Fatalf("row shape: %+v", r)
		}
	}
	res, err = h.Handle(ctx, envelope(t, "identity.friend.accepted", map[string]any{
		"user_id": alice, "actor_user_id": bob, "friendship_id": id(), "status": "ACCEPTED"}))
	if err != nil || len(res.Inserted) != 1 || res.Inserted[0].Type != notification.TypeFriendAccepted {
		t.Fatalf("accepted: %+v %v", res, err)
	}
	// Blocked pair and in-app off: nothing.
	if res, err := h.Handle(ctx, envelope(t, "identity.friend.requested", map[string]any{
		"user_id": carol, "actor_user_id": alice, "friendship_id": id()})); err != nil || !res.Skipped {
		t.Fatalf("blocked: %+v %v", res, err)
	}
	if res, err := h.Handle(ctx, envelope(t, "identity.friend.requested", map[string]any{
		"user_id": dave, "actor_user_id": alice, "friendship_id": id()})); err != nil || !res.Skipped {
		t.Fatalf("in-app off: %+v %v", res, err)
	}
	// Missing ids are poison (DLQ), never a guess.
	if _, err := h.Handle(ctx, envelope(t, "identity.friend.accepted", map[string]any{"user_id": alice})); err == nil {
		t.Fatal("missing actor must be poison")
	}
	// DM create / edit / delete: skipped, no row, no message state.
	dm, msg := id(), id()
	if res, err := h.Handle(ctx, envelope(t, "message.created", map[string]any{
		"id": msg, "channel_id": dm, "direct_conversation_id": dm, "author_id": alice, "body": "secret",
		"direct_user_ids": []uuid.UUID{alice, bob}})); err != nil || !res.Skipped {
		t.Fatalf("dm create: %+v %v", res, err)
	}
	if res, err := h.Handle(ctx, envelope(t, "message.edited", map[string]any{
		"id": msg, "channel_id": dm, "community_id": nil, "content_revision": 2, "body": "x"})); err != nil || !res.Skipped {
		t.Fatalf("dm edit: %+v %v", res, err)
	}
	if res, err := h.Handle(ctx, envelope(t, "message.deleted", map[string]any{"id": msg, "channel_id": dm, "community_id": nil})); err != nil || !res.Skipped {
		t.Fatalf("dm delete: %+v %v", res, err)
	}
	if len(store.rows) != 2 || len(store.changed) != 0 {
		t.Fatalf("rows=%d changed=%d", len(store.rows), len(store.changed))
	}
}
