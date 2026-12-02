package integration_test

import (
	"context"
	"errors"
	"testing"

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

// TestMessageReports (GL-ADR-056): members report others' messages once;
// own messages, DMs, unknown reasons and channels the reporter cannot read
// are refused; the queue shows only the channels the caller moderates and
// groups reports per message; a decision closes every open report of the
// message, and "delete" tombstones it as a moderator; a non-moderator cannot
// see or decide a report (404); an inactive account is refused.
func TestMessageReports(t *testing.T) {
	pool, db := migrated(t)
	ctx := context.Background()
	msgs := postgres.NewMessageRepo(pool)
	community := uuid.Must(uuid.NewV7())
	general, staff := uuid.Must(uuid.NewV7()), uuid.Must(uuid.NewV7())
	author, alice, bob, mod, outsider, gone := uuid.Must(uuid.NewV7()), uuid.Must(uuid.NewV7()), uuid.Must(uuid.NewV7()),
		uuid.Must(uuid.NewV7()), uuid.Must(uuid.NewV7()), uuid.Must(uuid.NewV7())

	users := &identityclient.MemoryResolver{Users: map[string]struct {
		ID     uuid.UUID
		Status string
	}{}}
	for name, id := range map[string]uuid.UUID{"author": author, "alice": alice, "bob": bob, "mod": mod, "outsider": outsider} {
		users.Users["iss\x00"+name] = struct {
			ID     uuid.UUID
			Status string
		}{id, "ACTIVE"}
	}
	users.Users["iss\x00gone"] = struct {
		ID     uuid.UUID
		Status string
	}{gone, "DISABLED"}

	member := ports.AuthzResult{Allowed: true, CommunityID: community}
	authz := &communityclient.MemoryAuthz{Results: map[string]ports.AuthzResult{}, Lacking: map[string][]string{}}
	for _, u := range []uuid.UUID{author, alice, bob, mod} {
		authz.Results[communityclient.Key(u, general)] = member
		authz.Lacking[communityclient.Key(u, general)] = []string{"MANAGE_MESSAGES"}
	}
	delete(authz.Lacking, communityclient.Key(mod, general)) // mod moderates #general only
	authz.Results[communityclient.Key(mod, staff)] = member
	authz.Lacking[communityclient.Key(mod, staff)] = []string{"MANAGE_MESSAGES"}
	authz.Results[communityclient.Key(alice, staff)] = member
	authz.Lacking[communityclient.Key(alice, staff)] = []string{"MANAGE_MESSAGES"}

	h := &report.Handler{Users: users, Authz: authz, Batch: authz, Reports: postgres.NewReportRepo(pool), Messages: msgs,
		Delete: &deletemessage.Handler{Users: users, Authz: authz, Repo: msgs}}

	bad, err := msgs.Send(ctx, sendInput(community, general, author, "buy cheap coins at …"))
	if err != nil {
		t.Fatal(err)
	}
	other, _ := msgs.Send(ctx, sendInput(community, general, author, "hello"))
	inStaff, _ := msgs.Send(ctx, sendInput(community, staff, author, "staff note"))

	file := func(who string, ch, m uuid.UUID, reason, note string) (ports.Report, bool, error) {
		return h.Create(ctx, report.CreateInput{Issuer: "iss", Subject: who, ChannelID: ch, MessageID: m, Reason: reason, Note: note})
	}
	r1, created, err := file("alice", general, bad.ID, "spam", "")
	if err != nil || !created || r1.State != report.StateOpen || r1.Reason != "SPAM" || r1.CommunityID != community {
		t.Fatalf("alice reports: %+v %v %v", r1, created, err)
	}
	if again, created, err := file("alice", general, bad.ID, "HATE", "changed my mind"); err != nil || created || again.ID != r1.ID || again.Reason != "SPAM" {
		t.Fatalf("a repeat returns the first report: %+v %v %v", again, created, err)
	}
	if _, _, err := file("bob", general, bad.ID, "OTHER", "scam link"); err != nil {
		t.Fatal(err)
	}
	if _, _, err := file("alice", staff, inStaff.ID, "HARASSMENT", ""); err != nil {
		t.Fatal(err)
	}

	// Refusals.
	if _, _, err := file("author", general, bad.ID, "SPAM", ""); !errors.Is(err, report.ErrOwnMessage) {
		t.Fatalf("own message: %v", err)
	}
	if _, _, err := file("alice", general, other.ID, "NOPE", ""); !errors.Is(err, apperrors.ErrInvalidInput) {
		t.Fatalf("unknown reason: %v", err)
	}
	if _, _, err := file("alice", general, other.ID, "OTHER", ""); !errors.Is(err, apperrors.ErrInvalidInput) {
		t.Fatalf("OTHER needs a note: %v", err)
	}
	if _, _, err := file("outsider", general, other.ID, "SPAM", ""); !errors.Is(err, apperrors.ErrNotFound) {
		t.Fatalf("a non-member cannot report (404): %v", err)
	}
	if _, _, err := file("bob", staff, inStaff.ID, "SPAM", ""); !errors.Is(err, apperrors.ErrNotFound) {
		t.Fatalf("a channel bob cannot read (404): %v", err)
	}
	if _, _, err := file("alice", general, inStaff.ID, "SPAM", ""); !errors.Is(err, apperrors.ErrNotFound) {
		t.Fatalf("a message of another channel (404): %v", err)
	}
	if _, _, err := file("gone", general, other.ID, "SPAM", ""); !errors.Is(err, apperrors.ErrInactive) {
		t.Fatalf("inactive account: %v", err)
	}
	dmChannel := uuid.Must(uuid.NewV7())
	authz.Results[communityclient.Key(alice, dmChannel)] = ports.AuthzResult{Allowed: true, DirectConversationID: uuid.Must(uuid.NewV7())}
	if _, _, err := file("alice", dmChannel, other.ID, "SPAM", ""); !errors.Is(err, report.ErrNotReportable) {
		t.Fatalf("DMs are not reportable here: %v", err)
	}

	// The queue: mod moderates #general only, so the #staff report is hidden.
	q, err := h.Queue(ctx, report.QueueInput{Issuer: "iss", Subject: "mod", CommunityID: community})
	if err != nil || len(q) != 1 || q[0].Report.MessageID != bad.ID || q[0].Reports != 2 || len(q[0].Reasons) != 2 || q[0].Message == nil {
		t.Fatalf("mod's queue: %+v %v", q, err)
	}
	if q, err := h.Queue(ctx, report.QueueInput{Issuer: "iss", Subject: "alice", CommunityID: community}); err != nil || len(q) != 0 {
		t.Fatalf("a member without MANAGE_MESSAGES sees nothing: %+v %v", q, err)
	}

	// Decisions: only a moderator of the channel; one decision closes both.
	if _, err := h.Resolve(ctx, report.ResolveInput{Issuer: "iss", Subject: "alice", ReportID: r1.ID, Action: "DISMISS"}); !errors.Is(err, apperrors.ErrNotFound) {
		t.Fatalf("a member cannot decide (404): %v", err)
	}
	if _, err := h.Resolve(ctx, report.ResolveInput{Issuer: "iss", Subject: "mod", ReportID: r1.ID, Action: "BAN"}); !errors.Is(err, apperrors.ErrInvalidInput) {
		t.Fatalf("unknown action: %v", err)
	}
	n, err := h.Resolve(ctx, report.ResolveInput{Issuer: "iss", Subject: "mod", ReportID: r1.ID, Action: "DELETE_MESSAGE"})
	if err != nil || n != 2 {
		t.Fatalf("delete closes both reports: %d %v", n, err)
	}
	if m, _ := msgs.GetByIDInChannel(ctx, general, bad.ID); m.Status != message.StatusDeleted || m.DeleteReason == nil || *m.DeleteReason != message.DeleteReasonModerator {
		t.Fatalf("the message is tombstoned by a moderator: %+v", m)
	}
	if n, err := h.Resolve(ctx, report.ResolveInput{Issuer: "iss", Subject: "mod", ReportID: r1.ID, Action: "DISMISS"}); err != nil || n != 0 {
		t.Fatalf("a second decision changes nothing: %d %v", n, err)
	}
	if q, _ := h.Queue(ctx, report.QueueInput{Issuer: "iss", Subject: "mod", CommunityID: community}); len(q) != 0 {
		t.Fatalf("the open queue is empty: %+v", q)
	}
	if q, _ := h.Queue(ctx, report.QueueInput{Issuer: "iss", Subject: "mod", CommunityID: community, State: "ACTIONED"}); len(q) != 1 {
		t.Fatalf("history shows the decision: %+v", q)
	}
	if _, _, err := file("bob", general, bad.ID, "SPAM", ""); err == nil {
		t.Fatal("a deleted message cannot be reported again")
	}
	if n := countRows(t, db, `SELECT count(*) FROM messaging.message_reports WHERE state = 'ACTIONED' AND resolved_by = $1 AND resolved_at IS NOT NULL`, mod); n != 2 {
		t.Fatalf("decisions are recorded: %d", n)
	}
}
