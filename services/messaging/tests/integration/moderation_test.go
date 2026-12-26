package integration_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/devcldkai229/glitch/services/messaging/internal/adapters/outbound/communityclient"
	"github.com/devcldkai229/glitch/services/messaging/internal/adapters/outbound/identityclient"
	"github.com/devcldkai229/glitch/services/messaging/internal/adapters/outbound/postgres"
	"github.com/devcldkai229/glitch/services/messaging/internal/application/apperrors"
	"github.com/devcldkai229/glitch/services/messaging/internal/application/deletemessage"
	"github.com/devcldkai229/glitch/services/messaging/internal/application/report"
	"github.com/devcldkai229/glitch/services/messaging/internal/domain/message"
	"github.com/devcldkai229/glitch/services/messaging/internal/ports"
)

// TestAIModeration (GL-ADR-070): an AI finding joins the moderators' queue and
// may hide the message; the same text is never filed twice, an edit may be;
// a finding about an older revision does nothing; only the author appeals;
// dismissing shows the message again and tells the bus; DMs are out of reach.
func TestAIModeration(t *testing.T) {
	pool, db := migrated(t)
	ctx := context.Background()
	msgs := postgres.NewMessageRepo(pool)
	community, general := uuid.Must(uuid.NewV7()), uuid.Must(uuid.NewV7())
	author, alice, mod := uuid.Must(uuid.NewV7()), uuid.Must(uuid.NewV7()), uuid.Must(uuid.NewV7())
	users := &identityclient.MemoryResolver{Users: map[string]struct {
		ID     uuid.UUID
		Status string
	}{}}
	authz := &communityclient.MemoryAuthz{Results: map[string]ports.AuthzResult{}, Lacking: map[string][]string{}}
	for name, id := range map[string]uuid.UUID{"author": author, "alice": alice, "mod": mod} {
		users.Users["iss\x00"+name] = struct {
			ID     uuid.UUID
			Status string
		}{id, "ACTIVE"}
		authz.Results[communityclient.Key(id, general)] = ports.AuthzResult{Allowed: true, CommunityID: community}
		if name != "mod" {
			authz.Lacking[communityclient.Key(id, general)] = []string{"MANAGE_MESSAGES"}
		}
	}
	h := &report.Handler{Users: users, Authz: authz, Batch: authz, Reports: postgres.NewReportRepo(pool), Messages: msgs,
		Delete: &deletemessage.Handler{Users: users, Authz: authz, Repo: msgs}}

	conf := float32(0.98)
	moderate := func(m uuid.UUID, rev int64, hide bool) ports.ModerationOutcome {
		t.Helper()
		out, err := h.Moderate(ctx, report.ModerateInput{ChannelID: general, MessageID: m, ContentRevision: rev, Reason: "SPAM",
			Category: "spam", Confidence: &conf, Hide: hide})
		if err != nil {
			t.Fatal(err)
		}
		return out
	}
	state := func(m uuid.UUID) message.ModerationState {
		t.Helper()
		row, err := msgs.GetByIDInChannel(ctx, general, m)
		if err != nil {
			t.Fatal(err)
		}
		return row.ModerationState
	}
	events := func(kind string) int {
		return countRows(t, db, `SELECT count(*) FROM messaging.outbox_events WHERE event_type = $1`, kind)
	}
	queue := func() []report.QueueItem {
		t.Helper()
		q, err := h.Queue(ctx, report.QueueInput{Issuer: "iss", Subject: "mod", CommunityID: community})
		if err != nil {
			t.Fatal(err)
		}
		return q
	}

	bad, _ := msgs.Send(ctx, sendInput(community, general, author, "free nitro at http://dlscord.example"))
	if out := moderate(bad.ID, 1, true); !out.Filed || !out.Hidden || out.Stale {
		t.Fatalf("hide: %+v", out)
	}
	if state(bad.ID) != message.ModerationRestricted || events("message.moderated") != 1 {
		t.Fatal("the message is hidden and announced")
	}
	if n := countRows(t, db, `SELECT count(*) FROM messaging.outbox_events WHERE event_type='message.moderated' AND (payload ? 'body' OR payload->>'moderation_state' <> 'RESTRICTED')`); n != 0 {
		t.Fatal("the event carries ids and state, never the text")
	}
	if n := countRows(t, db, `SELECT count(*) FROM messaging.report_evidence WHERE message_id = $1 AND body_text LIKE 'free nitro%'`, bad.ID); n != 1 {
		t.Fatal("evidence is kept")
	}
	if out := moderate(bad.ID, 1, true); out.Filed || out.Hidden || events("message.moderated") != 1 {
		t.Fatalf("a redelivered finding changes nothing: %+v", out)
	}

	// A member's later report joins the same item; the AI finding stays visible.
	if _, _, err := h.Create(ctx, report.CreateInput{Issuer: "iss", Subject: "alice", ChannelID: general, MessageID: bad.ID, Reason: "SPAM"}); err != nil {
		t.Fatal(err)
	}
	q := queue()
	if len(q) != 1 || q[0].Reports != 2 || q[0].AI == nil || q[0].AI.Category != "spam" || q[0].Report.AI != nil || q[0].Message == nil ||
		q[0].Message.ModerationState != "RESTRICTED" || q[0].Message.Body == nil {
		t.Fatalf("one item, two reports, AI finding shown: %+v", q)
	}

	// Appeal: the author only, once.
	if err := h.Appeal(ctx, "iss", "alice", general, bad.ID, "not mine"); !errors.Is(err, apperrors.ErrNotFound) {
		t.Fatalf("someone else cannot appeal: %v", err)
	}
	if err := h.Appeal(ctx, "iss", "author", general, bad.ID, "this is my own shop"); err != nil {
		t.Fatal(err)
	}
	if err := h.Appeal(ctx, "iss", "author", general, bad.ID, "again"); err != nil {
		t.Fatal(err)
	}
	q = queue()
	if q[0].AI.AppealNote == nil || *q[0].AI.AppealNote != "this is my own shop" || q[0].AI.AppealedAt == nil {
		t.Fatalf("the first appeal is kept: %+v", q[0].AI)
	}

	// Dismissing closes both reports, shows the message and tells Moderation.
	if n, err := h.Resolve(ctx, report.ResolveInput{Issuer: "iss", Subject: "mod", ReportID: q[0].Report.ID, Action: "DISMISS"}); err != nil || n != 2 {
		t.Fatalf("dismiss: %d %v", n, err)
	}
	if state(bad.ID) != message.ModerationVisible || events("message.moderated") != 2 || events("message.report_resolved") != 1 {
		t.Fatal("dismissing shows the message again")
	}
	if out := moderate(bad.ID, 1, true); out.Filed || state(bad.ID) != message.ModerationVisible {
		t.Fatalf("the moderator's answer about this text stands: %+v", out)
	}
	if err := h.Appeal(ctx, "iss", "author", general, bad.ID, ""); !errors.Is(err, apperrors.ErrNotFound) {
		t.Fatalf("nothing to appeal on a visible message: %v", err)
	}

	// An edit is new text: the old revision is stale, the new one may be filed.
	cur, _ := msgs.GetByIDInChannel(ctx, general, bad.ID)
	if _, err := msgs.Edit(ctx, general, bad.ID, author, "worse text", cur.Version, uuid.Must(uuid.NewV7()), uuid.Must(uuid.NewV7()), time.Now().UTC()); err != nil {
		t.Fatal(err)
	}
	if out := moderate(bad.ID, 1, true); !out.Stale || out.Filed {
		t.Fatalf("a finding about the old text: %+v", out)
	}
	if out := moderate(bad.ID, 2, false); !out.Filed || out.Hidden || state(bad.ID) != message.ModerationVisible {
		t.Fatalf("flagging never hides: %+v", out)
	}
	if q = queue(); len(q) != 1 || q[0].AI == nil || q[0].AI.AppealedAt != nil {
		t.Fatalf("the reopened finding starts without an appeal: %+v", q)
	}
	if n, err := h.Resolve(ctx, report.ResolveInput{Issuer: "iss", Subject: "mod", ReportID: q[0].Report.ID, Action: "DELETE_MESSAGE"}); err != nil || n != 1 {
		t.Fatalf("delete: %d %v", n, err)
	}
	if n := countRows(t, db, `SELECT count(*) FROM messaging.outbox_events WHERE event_type='message.report_resolved' AND payload->>'state'='ACTIONED' AND payload->>'content_revision'='2'`); n != 1 {
		t.Fatal("the verdict names the revision")
	}
	if out := moderate(bad.ID, 2, true); out.Filed || out.Hidden {
		t.Fatalf("a deleted message is left alone: %+v", out)
	}

	// Bad input and unknown messages.
	if _, err := h.Moderate(ctx, report.ModerateInput{ChannelID: general, MessageID: bad.ID, ContentRevision: 1, Reason: "SPAM", Category: "Bad Category"}); !errors.Is(err, apperrors.ErrInvalidInput) {
		t.Fatalf("category: %v", err)
	}
	if _, err := h.Moderate(ctx, report.ModerateInput{ChannelID: general, MessageID: uuid.Must(uuid.NewV7()), ContentRevision: 1, Reason: "SPAM", Category: "spam"}); !errors.Is(err, apperrors.ErrNotFound) {
		t.Fatalf("unknown message: %v", err)
	}
	// Direct messages are out of reach, whatever id the service sends.
	conv, _, err := postgres.NewDirectRepo(pool).Open(ctx, author, alice, time.Now().UTC())
	if err != nil {
		t.Fatal(err)
	}
	in := sendInput(uuid.Nil, conv.ID, author, "private")
	in.Direct = &conv
	dm, err := msgs.Send(ctx, in)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := h.Moderate(ctx, report.ModerateInput{ChannelID: conv.ID, MessageID: dm.ID, ContentRevision: 1, Reason: "SPAM", Category: "spam", Hide: true}); !errors.Is(err, apperrors.ErrNotFound) {
		t.Fatalf("a DM is not reachable: %v", err)
	}
	if n := countRows(t, db, `SELECT count(*) FROM messaging.messages WHERE id = $1 AND moderation_state = 'VISIBLE'`, dm.ID); n != 1 {
		t.Fatal("the DM is untouched")
	}
}
