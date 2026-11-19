package unit_test

import (
	"context"
	"crypto/rand"
	"crypto/rsa"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"testing"

	"github.com/google/uuid"

	httpapi "github.com/devcldkai229/glitch/services/messaging/internal/adapters/inbound/http"
	"github.com/devcldkai229/glitch/services/messaging/internal/adapters/outbound/communityclient"
	"github.com/devcldkai229/glitch/services/messaging/internal/adapters/outbound/identityclient"
	"github.com/devcldkai229/glitch/services/messaging/internal/adapters/outbound/redisx"
	"github.com/devcldkai229/glitch/services/messaging/internal/application/reaction"
	"github.com/devcldkai229/glitch/services/messaging/internal/application/readstate"
	"github.com/devcldkai229/glitch/services/messaging/internal/auth"
	domain "github.com/devcldkai229/glitch/services/messaging/internal/domain/reaction"
	"github.com/devcldkai229/glitch/services/messaging/internal/ports"
)

func TestReactionKeyParse(t *testing.T) {
	t.Parallel()
	pack := uuid.Must(uuid.NewV7())
	item := uuid.Must(uuid.NewV7())
	cases := []struct {
		raw     string
		want    string
		wantErr error
	}{
		{"👍", "u:👍", nil},
		{"u:👍", "u:👍", nil},
		{"👍🏽", "u:👍🏽", nil}, // skin tone
		{"❤️", "u:❤", nil},  // VS16 stripped: ❤ and ❤️ are one key
		{"❤", "u:❤", nil},
		{"👨‍👩‍👧", "u:👨‍👩‍👧", nil}, // ZWJ family
		{"🇻🇳", "u:🇻🇳", nil},       // flag (regional indicators)
		{"1️⃣", "u:1⃣", nil},      // keycap
		{"abc", "", domain.ErrInvalid},
		{"u:abc", "", domain.ErrInvalid},
		{"1", "", domain.ErrInvalid},  // digit without keycap
		{"‍👍", "", domain.ErrInvalid}, // leading ZWJ
		{"👍‍", "", domain.ErrInvalid}, // trailing ZWJ
		{"", "", domain.ErrInvalid},
		{strings.Repeat("👍", 20), "", domain.ErrInvalid},
		{"c:" + pack.String(), "", domain.ErrUnsupported}, // known kind, not enabled
		{"c:nope", "", domain.ErrInvalid},
		{"p:" + pack.String() + ":" + item.String(), "", domain.ErrUnsupported},
		{"p:" + pack.String(), "", domain.ErrInvalid},
	}
	for _, tc := range cases {
		k, err := domain.Parse(tc.raw)
		if tc.wantErr != nil {
			if !errors.Is(err, tc.wantErr) {
				t.Fatalf("Parse(%q) err=%v, want %v", tc.raw, err, tc.wantErr)
			}
			continue
		}
		if err != nil || k.String() != tc.want {
			t.Fatalf("Parse(%q)=%q,%v want %q", tc.raw, k.String(), err, tc.want)
		}
	}
}

type memReadRepo struct {
	mu       sync.Mutex
	advances []ports.AdvanceCursorInput
	queried  []uuid.UUID
	states   map[uuid.UUID]ports.ReadState
}

func (m *memReadRepo) AdvanceReadCursor(_ context.Context, in ports.AdvanceCursorInput) (bool, int64, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.advances = append(m.advances, in)
	return true, in.Seq, nil
}

func (m *memReadRepo) QueryReadStates(_ context.Context, _ uuid.UUID, ids []uuid.UUID) ([]ports.ReadState, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.queried = append([]uuid.UUID(nil), ids...)
	out := make([]ports.ReadState, len(ids))
	for i, id := range ids {
		out[i] = m.states[id]
		out[i].ChannelID = id
	}
	return out, nil
}

type memReactionRepo struct {
	mu      sync.Mutex
	calls   []ports.ReactionInput
	outcome ports.ReactionOutcome
}

func (m *memReactionRepo) record(in ports.ReactionInput) (ports.ReactionOutcome, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.calls = append(m.calls, in)
	return m.outcome, nil
}

func (m *memReactionRepo) AddReaction(_ context.Context, in ports.ReactionInput) (ports.ReactionOutcome, error) {
	return m.record(in)
}

func (m *memReactionRepo) RemoveReaction(_ context.Context, in ports.ReactionInput) (ports.ReactionOutcome, error) {
	return m.record(in)
}

func (m *memReactionRepo) count() int {
	m.mu.Lock()
	defer m.mu.Unlock()
	return len(m.calls)
}

type rsEnv struct {
	mux      http.Handler
	tok      string
	inactive string
	userID   uuid.UUID
	allowed  uuid.UUID
	hidden   uuid.UUID
	reads    *memReadRepo
	reacts   *memReactionRepo
}

func newRSEnv(t *testing.T) *rsEnv {
	t.Helper()
	priv, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	userID := uuid.Must(uuid.NewV7())
	allowed, hidden := uuid.Must(uuid.NewV7()), uuid.Must(uuid.NewV7())
	users := &identityclient.MemoryResolver{Users: map[string]struct {
		ID     uuid.UUID
		Status string
	}{
		identityclient.Key(testIssuer, "alice"): {ID: userID, Status: "ACTIVE"},
		identityclient.Key(testIssuer, "gone"):  {ID: uuid.Must(uuid.NewV7()), Status: "DISABLED"},
	}}
	authz := &communityclient.MemoryAuthz{Results: map[string]ports.AuthzResult{
		communityclient.Key(userID, allowed): {Allowed: true, CommunityID: uuid.Must(uuid.NewV7())},
	}}
	reads := &memReadRepo{states: map[uuid.UUID]ports.ReadState{allowed: {LastSeq: 10, LastReadSeq: 4}}}
	reacts := &memReactionRepo{outcome: ports.ReactionOutcome{MessageFound: true, Changed: true, Count: 1}}
	limiter := redisx.NewMemoryLimiter()
	mux := httpapi.NewMux(httpapi.Deps{
		Verifier:   &auth.StaticVerifier{Issuer: testIssuer, ClientID: testClient, PublicKey: &priv.PublicKey},
		MarkRead:   &readstate.Advance{Users: users, Authz: authz, Repo: reads},
		ReadStates: &readstate.Query{Users: users, Authz: authz, Repo: reads},
		Reactions:  &reaction.Handler{Users: users, Authz: authz, Limiter: limiter, Repo: reacts},
	})
	return &rsEnv{
		mux: mux, tok: signAccess(t, priv, "alice"), inactive: signAccess(t, priv, "gone"),
		userID: userID, allowed: allowed, hidden: hidden, reads: reads, reacts: reacts,
	}
}

func (e *rsEnv) do(method, path, body, tok string) *httptest.ResponseRecorder {
	var r *http.Request
	if body != "" {
		r = httptest.NewRequest(method, path, strings.NewReader(body))
		r.Header.Set("Content-Type", "application/json")
	} else {
		r = httptest.NewRequest(method, path, nil)
	}
	if tok != "" {
		r.Header.Set("Authorization", "Bearer "+tok)
	}
	rec := httptest.NewRecorder()
	e.mux.ServeHTTP(rec, r)
	return rec
}

func reactionPath(ch, msg uuid.UUID, key string) string {
	return fmt.Sprintf("/v1/channels/%s/messages/%s/reactions/%s/@me", ch, msg, url.PathEscape(key))
}

func TestReactionsAPI(t *testing.T) {
	t.Parallel()
	e := newRSEnv(t)
	msg := uuid.Must(uuid.NewV7())

	if rec := e.do(http.MethodPut, reactionPath(e.allowed, msg, "❤️"), "", e.tok); rec.Code != http.StatusNoContent {
		t.Fatalf("add=%d %s", rec.Code, rec.Body.String())
	}
	e.reacts.mu.Lock()
	got := e.reacts.calls[0]
	e.reacts.mu.Unlock()
	if got.Key != "u:❤" || got.UserID != e.userID || got.MaxDistinct != reaction.MaxDistinct || got.ChannelID != e.allowed {
		t.Fatalf("repo input=%+v", got)
	}
	if rec := e.do(http.MethodDelete, reactionPath(e.allowed, msg, "u:❤"), "", e.tok); rec.Code != http.StatusNoContent {
		t.Fatalf("remove=%d", rec.Code)
	}

	before := e.reacts.count()
	cases := []struct {
		name   string
		method string
		path   string
		tok    string
		want   int
	}{
		{"missing_token", http.MethodPut, reactionPath(e.allowed, msg, "👍"), "", http.StatusUnauthorized},
		{"inactive_account", http.MethodPut, reactionPath(e.allowed, msg, "👍"), e.inactive, http.StatusForbidden},
		{"channel_not_visible_404", http.MethodPut, reactionPath(e.hidden, msg, "👍"), e.tok, http.StatusNotFound},
		{"plain_text_400", http.MethodPut, reactionPath(e.allowed, msg, "lol"), e.tok, http.StatusBadRequest},
		{"custom_emoji_not_enabled_422", http.MethodPut, reactionPath(e.allowed, msg, "c:"+uuid.Must(uuid.NewV7()).String()), e.tok, http.StatusUnprocessableEntity},
		{"bad_message_id_400", http.MethodPut, "/v1/channels/" + e.allowed.String() + "/messages/x/reactions/%F0%9F%91%8D/@me", e.tok, http.StatusBadRequest},
	}
	for _, tc := range cases {
		if rec := e.do(tc.method, tc.path, "", tc.tok); rec.Code != tc.want {
			t.Fatalf("%s: code=%d body=%s", tc.name, rec.Code, rec.Body.String())
		}
	}
	if e.reacts.count() != before {
		t.Fatal("rejected requests must never reach the repository")
	}

	e.reacts.mu.Lock()
	e.reacts.outcome = ports.ReactionOutcome{MessageFound: false}
	e.reacts.mu.Unlock()
	if rec := e.do(http.MethodPut, reactionPath(e.allowed, msg, "👍"), "", e.tok); rec.Code != http.StatusNotFound {
		t.Fatalf("missing message=%d", rec.Code)
	}
	e.reacts.mu.Lock()
	e.reacts.outcome = ports.ReactionOutcome{MessageFound: true, LimitReached: true}
	e.reacts.mu.Unlock()
	rec := e.do(http.MethodPut, reactionPath(e.allowed, msg, "👍"), "", e.tok)
	if rec.Code != http.StatusUnprocessableEntity || !strings.Contains(rec.Body.String(), "REACTION_LIMIT") {
		t.Fatalf("limit=%d %s", rec.Code, rec.Body.String())
	}
}

func TestReactionsRateLimited(t *testing.T) {
	t.Parallel()
	e := newRSEnv(t)
	msg := uuid.Must(uuid.NewV7())
	var last int
	for i := 0; i < 31; i++ {
		last = e.do(http.MethodPut, reactionPath(e.allowed, msg, "👍"), "", e.tok).Code
	}
	if last != http.StatusTooManyRequests {
		t.Fatalf("31st reaction in window=%d, want 429", last)
	}
}

func TestReadStateAPI(t *testing.T) {
	t.Parallel()
	e := newRSEnv(t)

	readPath := "/v1/channels/" + e.allowed.String() + "/read"
	if rec := e.do(http.MethodPut, readPath, `{"seq":7}`, e.tok); rec.Code != http.StatusNoContent {
		t.Fatalf("read=%d %s", rec.Code, rec.Body.String())
	}
	e.reads.mu.Lock()
	adv := e.reads.advances[0]
	e.reads.mu.Unlock()
	if adv.UserID != e.userID || adv.Seq != 7 || adv.ChannelID != e.allowed {
		t.Fatalf("advance=%+v", adv)
	}
	for name, tc := range map[string]struct {
		path, body, tok string
		want            int
	}{
		"seq_zero":       {readPath, `{"seq":0}`, e.tok, http.StatusBadRequest},
		"bad_json":       {readPath, `{`, e.tok, http.StatusBadRequest},
		"no_token":       {readPath, `{"seq":1}`, "", http.StatusUnauthorized},
		"hidden_channel": {"/v1/channels/" + e.hidden.String() + "/read", `{"seq":1}`, e.tok, http.StatusNotFound},
		"inactive":       {readPath, `{"seq":1}`, e.inactive, http.StatusForbidden},
	} {
		if rec := e.do(http.MethodPut, tc.path, tc.body, tc.tok); rec.Code != tc.want {
			t.Fatalf("%s: code=%d", name, rec.Code)
		}
	}

	body := fmt.Sprintf(`{"channel_ids":[%q,%q,%q]}`, e.hidden, e.allowed, e.allowed)
	rec := e.do(http.MethodPost, "/v1/read-states/query", body, e.tok)
	if rec.Code != http.StatusOK {
		t.Fatalf("query=%d %s", rec.Code, rec.Body.String())
	}
	var out struct {
		Items []struct {
			ChannelID string `json:"channel_id"`
			LastSeq   int64  `json:"last_seq"`
			Unread    int64  `json:"unread"`
		} `json:"items"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatal(err)
	}
	if len(out.Items) != 1 || out.Items[0].ChannelID != e.allowed.String() || out.Items[0].Unread != 6 {
		t.Fatalf("items=%+v (hidden channel must be omitted, duplicates collapsed)", out.Items)
	}
	e.reads.mu.Lock()
	queried := e.reads.queried
	e.reads.mu.Unlock()
	if len(queried) != 1 || queried[0] != e.allowed {
		t.Fatalf("repository must only see visible channels, got %v", queried)
	}

	ids := make([]string, readstate.MaxQueryChannels+1)
	for i := range ids {
		ids[i] = fmt.Sprintf("%q", uuid.Must(uuid.NewV7()))
	}
	if rec := e.do(http.MethodPost, "/v1/read-states/query", `{"channel_ids":[`+strings.Join(ids, ",")+`]}`, e.tok); rec.Code != http.StatusBadRequest {
		t.Fatalf("501 ids=%d", rec.Code)
	}
	if rec := e.do(http.MethodPost, "/v1/read-states/query", `{"channel_ids":[]}`, e.tok); rec.Code != http.StatusBadRequest {
		t.Fatalf("empty=%d", rec.Code)
	}
	if rec := e.do(http.MethodPost, "/v1/read-states/query", strings.Repeat("x", 2<<20), e.tok); rec.Code != http.StatusBadRequest {
		t.Fatalf("oversized body=%d", rec.Code)
	}
}
