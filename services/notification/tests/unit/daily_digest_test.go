package unit_test

import (
	"context"
	"encoding/json"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/devcldkai229/glitch/services/notification/internal/adapters/outbound/communityclient"
	"github.com/devcldkai229/glitch/services/notification/internal/adapters/outbound/identityclient"
	"github.com/devcldkai229/glitch/services/notification/internal/application/fanout"
	"github.com/devcldkai229/glitch/services/notification/internal/domain/notification"
	"github.com/devcldkai229/glitch/services/notification/internal/domain/preference"
	"github.com/devcldkai229/glitch/services/notification/internal/ports"
)

// catchup.digest_ready (AI-5) reaches only the user it names, as one SYSTEM
// row with ids and a date (no digest text). The user opted in through
// Catch-up, so in-app preferences do not silence it. Redelivery inserts
// nothing; a payload without a user, a digest or a date is poison.
func TestDailyDigestNotifiesOnlyItsUser(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	user := id()
	store := &memStore{rows: map[string]ports.NewNotification{}, changed: map[uuid.UUID]*string{},
		prefs: []preference.Preference{{UserID: user, ScopeType: preference.ScopeGlobal, DeliverInApp: false}}}
	now := time.Now().UTC()
	h := &fanout.Handler{Store: store, Prefs: store, Community: &communityclient.Memory{}, Blocks: &identityclient.MemoryBlocks{},
		Now: func() time.Time { return now }}
	digest := id()
	env := envelope(t, "catchup.digest_ready", map[string]any{
		"user_id": user, "local_date": "2026-12-07", "digest_ids": []string{digest.String(), id().String()},
		"community_ids": []string{id().String(), id().String()},
	})
	res, err := h.Handle(ctx, env)
	if err != nil || len(res.Inserted) != 1 {
		t.Fatalf("one row: %+v %v", res, err)
	}
	for _, r := range store.rows {
		if r.Type != notification.TypeSystem || r.RecipientID != user || *r.ObjectType != "daily_digest" ||
			*r.ObjectID != digest || *r.Title != "catchup.digest_ready" || r.CommunityID != nil {
			t.Fatalf("row shape: %+v", r)
		}
		var preview map[string]any
		if err := json.Unmarshal([]byte(*r.BodyPreview), &preview); err != nil ||
			preview["local_date"] != "2026-12-07" || preview["communities"] != float64(2) || len(preview) != 2 {
			t.Fatalf("preview: %s %v", *r.BodyPreview, err)
		}
	}
	if res, err := h.Handle(ctx, env); err != nil || len(res.Inserted) != 0 || len(store.rows) != 1 {
		t.Fatalf("redelivery inserts nothing: %+v %v", res, err)
	}
	for _, bad := range []map[string]any{
		{"local_date": "2026-12-07", "digest_ids": []string{digest.String()}},
		{"user_id": user, "local_date": "2026-12-07", "digest_ids": []string{}},
		{"user_id": user, "local_date": "2026-12-07", "digest_ids": []string{"nope"}},
		{"user_id": user, "local_date": "yesterday", "digest_ids": []string{digest.String()}},
	} {
		if _, err := h.Handle(ctx, envelope(t, "catchup.digest_ready", bad)); !errors.Is(err, fanout.ErrPoison) {
			t.Fatalf("%v is poison: %v", bad, err)
		}
	}
}
