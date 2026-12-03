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

func meetingEnvelope(t *testing.T, typ string, community, channel uuid.UUID, payload map[string]any) fanout.Envelope {
	t.Helper()
	env := envelope(t, typ, payload)
	env.CommunityID, env.ChannelID = community.String(), channel.String()
	return env
}

// AI-11 Voice Memory (GL-ADR-064): report.ready reaches each participant who
// can still see the channel and has activity on; action_item.confirmed
// reaches the assignee unless they confirmed it themselves; Community down
// retries; ids are required; redelivery inserts nothing new.
func TestMeetingNotesNotifiesParticipantsAndAssignee(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	comm, ch, session := id(), id(), id()
	a, b, removed, quiet := id(), id(), id(), id()
	store := &memStore{rows: map[string]ports.NewNotification{}, changed: map[uuid.UUID]*string{},
		prefs: []preference.Preference{{UserID: quiet, ScopeType: preference.ScopeGlobal, DeliverInApp: false}}}
	authz := &communityclient.Memory{Allowed: map[uuid.UUID]map[uuid.UUID]bool{ch: {a: true, b: true, quiet: true}}}
	h := &fanout.Handler{Store: store, Prefs: store, Community: authz, Blocks: &identityclient.MemoryBlocks{},
		Now: func() time.Time { return time.Now().UTC() }}

	ready := meetingEnvelope(t, "voice_memory.report.ready", comm, ch, map[string]any{
		"session_id": session, "status": "READY",
		"participant_ids": []string{a.String(), b.String(), removed.String(), quiet.String(), a.String()},
	})
	res, err := h.Handle(ctx, ready)
	if err != nil || len(res.Inserted) != 2 {
		t.Fatalf("report.ready: %+v %v", res, err)
	}
	for _, r := range store.rows {
		if r.Type != notification.TypeMeetingNotes || *r.ObjectID != session || *r.ObjectType != "meeting" ||
			*r.ChannelID != ch || (r.RecipientID != a && r.RecipientID != b) {
			t.Fatalf("row shape: %+v", r)
		}
		var preview map[string]any
		if err := json.Unmarshal([]byte(*r.BodyPreview), &preview); err != nil || preview["status"] != "READY" {
			t.Fatalf("preview: %s %v", *r.BodyPreview, err)
		}
	}
	if res, err := h.Handle(ctx, ready); err != nil || len(res.Inserted) != 0 || len(store.rows) != 2 {
		t.Fatalf("redelivery inserts nothing: %+v %v", res, err)
	}

	item := id()
	res, err = h.Handle(ctx, meetingEnvelope(t, "voice_memory.action_item.confirmed", comm, ch, map[string]any{
		"session_id": session, "item_id": item, "assignee_id": b, "confirmed_by": a,
	}))
	if err != nil || len(res.Inserted) != 1 || len(store.rows) != 3 {
		t.Fatalf("action confirmed: %+v %v", res, err)
	}
	res, err = h.Handle(ctx, meetingEnvelope(t, "voice_memory.action_item.confirmed", comm, ch, map[string]any{
		"session_id": session, "item_id": item, "assignee_id": b, "confirmed_by": b,
	}))
	if err != nil || !res.Skipped {
		t.Fatalf("self-confirmed is skipped: %+v %v", res, err)
	}

	authz.Down = true
	if _, err := h.Handle(ctx, meetingEnvelope(t, "voice_memory.report.ready", comm, ch, map[string]any{
		"session_id": id(), "status": "PARTIAL", "participant_ids": []string{a.String()},
	})); !errors.Is(err, ports.ErrUnavailable) {
		t.Fatalf("community down must retry: %v", err)
	}
	if _, err := h.Handle(ctx, meetingEnvelope(t, "voice_memory.action_item.confirmed", comm, ch, map[string]any{
		"session_id": session,
	})); !errors.Is(err, fanout.ErrPoison) {
		t.Fatalf("missing ids is poison: %v", err)
	}
}
