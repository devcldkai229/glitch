package unit_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/google/uuid"

	httpapi "github.com/devcldkai229/glitch/services/messaging/internal/adapters/inbound/http"
	"github.com/devcldkai229/glitch/services/messaging/internal/application/report"
	"github.com/devcldkai229/glitch/services/messaging/internal/ports"
	"github.com/devcldkai229/glitch/services/messaging/internal/relay"
)

type moderationRepo struct {
	ports.ReportRepository
	last ports.ModerationInput
}

func (r *moderationRepo) Moderate(_ context.Context, in ports.ModerationInput) (ports.ModerationOutcome, error) {
	r.last = in
	return ports.ModerationOutcome{Filed: true, Hidden: in.Hide}, nil
}

// Hiding a message needs MESSAGING_MODERATION_KEY: no other internal caller,
// and no caller at all when the key is not configured.
func TestModerationRoute_RequiresItsOwnKey(t *testing.T) {
	t.Parallel()
	repo := &moderationRepo{}
	deps := httpapi.Deps{InternalKey: "internal", BotKey: "bot", LensKey: "lens", ModerationKey: "moderation", Reports: &report.Handler{Reports: repo}}
	mux := httpapi.NewMux(deps)
	path := "/internal/v1/channels/" + uuid.NewString() + "/messages/" + uuid.NewString() + "/moderation"
	do := func(h http.Handler, key, body string) int {
		req := httptest.NewRequest(http.MethodPost, path, strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		if key != "" {
			req.Header.Set("X-Glitch-Internal-Key", key)
		}
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		return rec.Code
	}
	ok := `{"content_revision":1,"action":"HIDE","reason":"SPAM","category":"spam","confidence":0.97}`
	for name, key := range map[string]string{"missing": "", "read": "internal", "bot": "bot", "lens": "lens"} {
		if got := do(mux, key, ok); got != http.StatusUnauthorized {
			t.Errorf("%s key: %d", name, got)
		}
	}
	if got := do(mux, "moderation", ok); got != http.StatusOK || !repo.last.Hide || repo.last.Reason != "SPAM" {
		t.Fatalf("moderation key: %d %+v", got, repo.last)
	}
	for name, body := range map[string]string{
		"action":     `{"content_revision":1,"action":"BAN","reason":"SPAM","category":"spam"}`,
		"reason":     `{"content_revision":1,"action":"FLAG","reason":"RUDE","category":"spam"}`,
		"confidence": `{"content_revision":1,"action":"FLAG","reason":"SPAM","category":"spam","confidence":1.5}`,
		"revision":   `{"content_revision":0,"action":"FLAG","reason":"SPAM","category":"spam"}`,
	} {
		if got := do(mux, "moderation", body); got != http.StatusBadRequest {
			t.Errorf("bad %s: %d", name, got)
		}
	}
	deps.ModerationKey = ""
	if got := do(httpapi.NewMux(deps), "", ok); got != http.StatusServiceUnavailable && got != http.StatusUnauthorized {
		t.Fatalf("no key configured: %d", got)
	}
}

// The verdict on an AI finding goes to the deciding moderator, not the channel.
func TestReportResolvedIsNotBroadcast(t *testing.T) {
	t.Parallel()
	got, ok := relay.RedisChannelFor(relay.Target{EventType: "message.report_resolved", ChannelID: "c", CommunityID: "m", UserID: "u"})
	if !ok || got != "rt:user:u" {
		t.Fatalf("%q %v", got, ok)
	}
	if got, _ := relay.RedisChannelFor(relay.Target{EventType: "message.moderated", ChannelID: "c"}); got != "rt:ch:c" {
		t.Fatal(got)
	}
}
