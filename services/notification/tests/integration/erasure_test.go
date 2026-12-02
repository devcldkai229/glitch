package integration_test

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/google/uuid"

	"github.com/devcldkai229/glitch/services/notification/internal/application/fanout"
)

// deletion_started removes the erased user's inbox and preferences, scrubs
// the previews of notifications they caused in others' inboxes, and writes
// one completion answer per delivery.
func TestErasureClearsInboxAndActorPreviews(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	// other → mentions me (my inbox); me → mentions other (other's inbox shows my text).
	for i := int64(1); i <= 3; i++ {
		e.mention(e.other, i, e.me)
		e.mention(e.me, 10+i, e.other)
	}
	if _, err := e.db.Exec(`INSERT INTO notification.notification_preferences (id, user_id, scope_type) VALUES ($1, $2, 'GLOBAL')`,
		uuid.Must(uuid.NewV7()), e.me); err != nil {
		t.Fatal(err)
	}
	if n := e.count(`SELECT count(*) FROM notification.notifications WHERE recipient_user_id=$1`, e.me); n != 3 {
		t.Fatalf("precondition inbox: %d", n)
	}

	request := uuid.Must(uuid.NewV7())
	payload, _ := json.Marshal(map[string]any{"user_id": e.me, "request_id": request, "services": []string{"notification"}})
	body, _ := json.Marshal(map[string]any{"event_id": uuid.Must(uuid.NewV7()), "event_type": "identity.user.deletion_started",
		"schema_version": 1, "payload": json.RawMessage(payload)})
	envl, err := fanout.Decode(body)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := e.fan.Handle(ctx, envl); err != nil {
		t.Fatal(err)
	}
	if n := e.count(`SELECT count(*) FROM notification.notifications WHERE recipient_user_id=$1`, e.me); n != 0 {
		t.Fatalf("erased inbox: %d", n)
	}
	if n := e.count(`SELECT count(*) FROM notification.notification_preferences WHERE user_id=$1`, e.me); n != 0 {
		t.Fatalf("preferences: %d", n)
	}
	if n := e.count(`SELECT count(*) FROM notification.notifications WHERE recipient_user_id=$1`, e.other); n != 3 {
		t.Fatalf("other's inbox keeps its rows: %d", n)
	}
	if n := e.count(`SELECT count(*) FROM notification.notifications WHERE actor_user_id=$1 AND body_preview IS NOT NULL`, e.me); n != 0 {
		t.Fatalf("previews of the erased author: %d", n)
	}
	if n := e.count(`SELECT count(*) FROM notification.outbox_events WHERE event_type='notification.user_erasure_completed'`); n != 1 {
		t.Fatalf("completion: %d", n)
	}
	// Re-emission targeted at other services only is skipped.
	payload2, _ := json.Marshal(map[string]any{"user_id": e.me, "request_id": request, "services": []string{"messaging"}})
	body2, _ := json.Marshal(map[string]any{"event_id": uuid.Must(uuid.NewV7()), "event_type": "identity.user.deletion_started",
		"schema_version": 1, "payload": json.RawMessage(payload2)})
	envl2, _ := fanout.Decode(body2)
	if res, err := e.fan.Handle(ctx, envl2); err != nil || !res.Skipped {
		t.Fatalf("other services' re-emission: %+v %v", res, err)
	}
}
