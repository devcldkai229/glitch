package unit_test

import (
	"context"
	"crypto/rand"
	"crypto/rsa"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"

	httpapi "github.com/devcldkai229/glitch/services/messaging/internal/adapters/inbound/http"
	"github.com/devcldkai229/glitch/services/messaging/internal/adapters/outbound/communityclient"
	"github.com/devcldkai229/glitch/services/messaging/internal/adapters/outbound/identityclient"
	"github.com/devcldkai229/glitch/services/messaging/internal/application/listhistory"
	"github.com/devcldkai229/glitch/services/messaging/internal/application/pin"
	"github.com/devcldkai229/glitch/services/messaging/internal/application/reaction"
	"github.com/devcldkai229/glitch/services/messaging/internal/application/revisions"
	"github.com/devcldkai229/glitch/services/messaging/internal/application/sendmessage"
	"github.com/devcldkai229/glitch/services/messaging/internal/application/thread"
	"github.com/devcldkai229/glitch/services/messaging/internal/auth"
	"github.com/devcldkai229/glitch/services/messaging/internal/domain/message"
	"github.com/devcldkai229/glitch/services/messaging/internal/ports"
)

// --- fakes ---------------------------------------------------------------

type memThreads struct {
	mu        sync.Mutex
	byID      map[uuid.UUID]ports.Thread
	replyRoot map[uuid.UUID]bool // root ids that are themselves replies
	replies   map[uuid.UUID][]message.Message
}

func newMemThreads() *memThreads {
	return &memThreads{byID: map[uuid.UUID]ports.Thread{}, replyRoot: map[uuid.UUID]bool{}, replies: map[uuid.UUID][]message.Message{}}
}

func (m *memThreads) CreateThread(_ context.Context, in ports.CreateThreadInput) (ports.Thread, bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.replyRoot[in.RootMessageID] {
		return ports.Thread{}, false, ports.ErrNotThreadable
	}
	for _, t := range m.byID {
		if t.RootMessageID == in.RootMessageID {
			return t, false, nil
		}
	}
	t := ports.Thread{ID: in.ThreadID, CommunityID: in.CommunityID, ChannelID: in.ChannelID,
		RootMessageID: in.RootMessageID, CreatedBy: in.UserID, Name: in.Name, State: "OPEN",
		CreatedAt: in.Now, UpdatedAt: in.Now, Version: 1}
	m.byID[t.ID] = t
	return t, true, nil
}

func (m *memThreads) GetThread(_ context.Context, id uuid.UUID) (ports.Thread, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	t, ok := m.byID[id]
	if !ok {
		return ports.Thread{}, ports.ErrNotFound
	}
	return t, nil
}

func (m *memThreads) ListThreads(_ context.Context, ch uuid.UUID, state string, _ *ports.ThreadCursor, limit int) ([]ports.Thread, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := []ports.Thread{}
	for _, t := range m.byID {
		if t.ChannelID == ch && t.State == state && len(out) < limit {
			out = append(out, t)
		}
	}
	return out, nil
}

func (m *memThreads) ListReplies(ctx context.Context, id uuid.UUID, _ int64, limit int) (ports.Thread, []message.Message, error) {
	t, err := m.GetThread(ctx, id)
	if err != nil {
		return ports.Thread{}, nil, err
	}
	rs := m.replies[id]
	if len(rs) > limit {
		rs = rs[:limit]
	}
	return t, rs, nil
}

func (m *memThreads) UpdateThread(_ context.Context, in ports.UpdateThreadInput) (ports.Thread, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	t, ok := m.byID[in.ThreadID]
	if !ok {
		return ports.Thread{}, ports.ErrNotFound
	}
	if t.Version != in.ExpectedVersion {
		return ports.Thread{}, ports.ErrConflict
	}
	if in.ClearName {
		t.Name = nil
	} else if in.Name != nil {
		t.Name = in.Name
	}
	if in.State != nil {
		t.State = *in.State
	}
	t.Version++
	m.byID[t.ID] = t
	return t, nil
}

type memPins struct {
	mu      sync.Mutex
	pinned  map[uuid.UUID]bool
	known   map[uuid.UUID]bool // messages that exist in the channel
	max     int
	listing []ports.PinnedMessage
}

func (m *memPins) Pin(_ context.Context, in ports.PinInput) (ports.PinOutcome, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.max = in.Max
	if !m.known[in.MessageID] {
		return ports.PinOutcome{}, nil
	}
	if m.pinned[in.MessageID] {
		return ports.PinOutcome{MessageFound: true}, nil
	}
	if len(m.pinned) >= in.Max {
		return ports.PinOutcome{MessageFound: true, LimitReached: true}, nil
	}
	m.pinned[in.MessageID] = true
	return ports.PinOutcome{MessageFound: true, Changed: true}, nil
}

func (m *memPins) Unpin(_ context.Context, in ports.PinInput) (ports.PinOutcome, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	changed := m.pinned[in.MessageID]
	delete(m.pinned, in.MessageID)
	return ports.PinOutcome{MessageFound: true, Changed: changed}, nil
}

func (m *memPins) ListPins(context.Context, uuid.UUID, int) ([]ports.PinnedMessage, error) {
	return m.listing, nil
}

type memRevisions struct {
	found     bool
	revs      []ports.Revision
	gotBefore int32
	gotLimit  int
}

func (m *memRevisions) ListRevisions(_ context.Context, _, _ uuid.UUID, before int32, limit int) (bool, []ports.Revision, error) {
	m.gotBefore, m.gotLimit = before, limit
	if !m.found {
		return false, nil, nil
	}
	out := m.revs
	if len(out) > limit {
		out = out[:limit]
	}
	return true, out, nil
}

type memReactors struct {
	found  bool
	users  []uuid.UUID
	gotKey string
}

func (m *memReactors) ListReactors(_ context.Context, _, _ uuid.UUID, key string, after uuid.UUID, limit int) (bool, []uuid.UUID, error) {
	m.gotKey = key
	if !m.found {
		return false, nil, nil
	}
	out := []uuid.UUID{}
	for _, u := range m.users {
		if u.String() > after.String() && len(out) < limit {
			out = append(out, u)
		}
	}
	return true, out, nil
}

type memAround struct {
	older, newer int
	page         ports.AroundPage
}

func (m *memAround) ListAround(_ context.Context, _ uuid.UUID, _ int64, older, newer int) (ports.AroundPage, error) {
	m.older, m.newer = older, newer
	return m.page, nil
}

// --- environment -------------------------------------------------------------

type m2Env struct {
	t         *testing.T
	mux       http.Handler
	priv      *rsa.PrivateKey
	user      uuid.UUID // "alice": member, creator
	mod       uuid.UUID // "mod": holds MANAGE_*
	channel   uuid.UUID
	community uuid.UUID
	authz     *communityclient.MemoryAuthz
	repo      *memRepo
	threads   *memThreads
	pins      *memPins
	revs      *memRevisions
	around    *memAround
	reactors  *memReactors
}

func newM2Env(t *testing.T) *m2Env {
	t.Helper()
	priv, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	e := &m2Env{
		t: t, priv: priv, user: uuid.Must(uuid.NewV7()), mod: uuid.Must(uuid.NewV7()),
		channel: uuid.Must(uuid.NewV7()), community: uuid.Must(uuid.NewV7()),
		repo: newMemRepo(), threads: newMemThreads(),
		pins: &memPins{pinned: map[uuid.UUID]bool{}, known: map[uuid.UUID]bool{}},
		revs: &memRevisions{}, around: &memAround{}, reactors: &memReactors{},
	}
	ok := ports.AuthzResult{Allowed: true, CommunityID: e.community, ChannelType: "TEXT", ChannelState: "ACTIVE"}
	e.authz = &communityclient.MemoryAuthz{
		Results: map[string]ports.AuthzResult{
			communityclient.Key(e.user, e.channel): ok,
			communityclient.Key(e.mod, e.channel):  ok,
		},
		Lacking: map[string][]string{
			communityclient.Key(e.user, e.channel): {"MANAGE_MESSAGES", "MANAGE_THREADS"},
		},
	}
	inactive := uuid.Must(uuid.NewV7())
	users := &identityclient.MemoryResolver{Users: map[string]struct {
		ID     uuid.UUID
		Status string
	}{
		identityclient.Key(testIssuer, "alice"): {ID: e.user, Status: "ACTIVE"},
		identityclient.Key(testIssuer, "mod"):   {ID: e.mod, Status: "ACTIVE"},
		identityclient.Key(testIssuer, "gone"):  {ID: inactive, Status: "DISABLED"},
	}}
	verifier := &auth.StaticVerifier{Issuer: testIssuer, ClientID: testClient, PublicKey: &priv.PublicKey}
	e.mux = httpapi.NewMux(httpapi.Deps{
		Verifier:  verifier,
		Send:      &sendmessage.Handler{Users: users, Authz: e.authz, Repo: e.repo, Threads: e.threads},
		List:      &listhistory.Handler{Users: users, Authz: e.authz, Repo: e.repo, Around: e.around},
		Revisions: &revisions.Handler{Users: users, Authz: e.authz, Repo: e.revs},
		Threads:   &thread.Handler{Users: users, Authz: e.authz, Threads: e.threads, Messages: e.repo},
		Pins:      &pin.Handler{Users: users, Authz: e.authz, Pins: e.pins, Messages: e.repo},
		Reactors:  &reaction.Reactors{Users: users, Authz: e.authz, Repo: e.reactors},
	})
	return e
}

func (e *m2Env) do(sub, method, path, body string, hdr map[string]string) *httptest.ResponseRecorder {
	e.t.Helper()
	var rdr *strings.Reader
	if body != "" {
		rdr = strings.NewReader(body)
	} else {
		rdr = strings.NewReader("")
	}
	req := httptest.NewRequest(method, path, rdr)
	if body == "" {
		req.ContentLength = 0
	}
	if sub != "" {
		req.Header.Set("Authorization", "Bearer "+signAccess(e.t, e.priv, sub))
	}
	req.Header.Set("Content-Type", "application/json")
	for k, v := range hdr {
		req.Header.Set(k, v)
	}
	rec := httptest.NewRecorder()
	e.mux.ServeHTTP(rec, req)
	return rec
}

func decodeMap(t *testing.T, rec *httptest.ResponseRecorder) map[string]any {
	t.Helper()
	var out map[string]any
	if err := json.NewDecoder(rec.Body).Decode(&out); err != nil {
		t.Fatalf("decode: %v (%d)", err, rec.Code)
	}
	return out
}

func sendJSON(body string) string {
	return fmt.Sprintf(`{"client_message_id":%q,"body":%q}`, uuid.NewString(), body)
}

// --- threads ------------------------------------------------------------------

func TestThreadCreateIdempotentAndReplyShareSend(t *testing.T) {
	t.Parallel()
	e := newM2Env(t)
	root := uuid.Must(uuid.NewV7())
	path := "/v1/channels/" + e.channel.String() + "/messages/" + root.String() + "/thread"

	rec := e.do("alice", http.MethodPost, path, `{"name":"  plan  "}`, nil)
	if rec.Code != http.StatusCreated {
		t.Fatalf("create=%d %s", rec.Code, rec.Body.String())
	}
	created := decodeMap(t, rec)
	if created["name"] != "plan" || created["state"] != "OPEN" || created["created_by"] != e.user.String() {
		t.Fatalf("thread=%v", created)
	}
	rec = e.do("alice", http.MethodPost, path, "", nil)
	if rec.Code != http.StatusOK || decodeMap(t, rec)["id"] != created["id"] {
		t.Fatalf("second create must return the same thread with 200, got %d", rec.Code)
	}

	tid := created["id"].(string)
	rec = e.do("alice", http.MethodPost, "/v1/threads/"+tid+"/messages", sendJSON("in thread"), nil)
	if rec.Code != http.StatusCreated {
		t.Fatalf("reply=%d %s", rec.Code, rec.Body.String())
	}
	got := e.repo.sent[len(e.repo.sent)-1]
	if got.ChannelID != e.channel || got.ThreadID == nil || got.ThreadID.String() != tid ||
		got.ThreadRootID == nil || *got.ThreadRootID != root || got.CommunityID != e.community {
		t.Fatalf("reply send input=%+v", got)
	}
}

func TestSendForwardsAttachmentIDs(t *testing.T) {
	t.Parallel()
	e := newM2Env(t)
	a1, a2 := uuid.Must(uuid.NewV7()), uuid.Must(uuid.NewV7())
	body := fmt.Sprintf(`{"client_message_id":%q,"body":"","attachment_ids":[%q,%q]}`, uuid.NewString(), a1, a2)
	rec := e.do("alice", http.MethodPost, "/v1/channels/"+e.channel.String()+"/messages", body, nil)
	if rec.Code != http.StatusCreated {
		t.Fatalf("send=%d %s", rec.Code, rec.Body.String())
	}
	got := e.repo.sent[len(e.repo.sent)-1].AttachmentIDs
	if len(got) != 2 || got[0] != a1 || got[1] != a2 {
		t.Fatalf("attachment ids must reach the send pipeline in order: %v", got)
	}
}

func TestThreadReplyRefusals(t *testing.T) {
	t.Parallel()
	e := newM2Env(t)
	open, _, _ := e.threads.CreateThread(context.Background(), ports.CreateThreadInput{
		ThreadID: uuid.Must(uuid.NewV7()), CommunityID: e.community, ChannelID: e.channel,
		RootMessageID: uuid.Must(uuid.NewV7()), UserID: e.user, Now: time.Now(),
	})
	locked, _, _ := e.threads.CreateThread(context.Background(), ports.CreateThreadInput{
		ThreadID: uuid.Must(uuid.NewV7()), CommunityID: e.community, ChannelID: e.channel,
		RootMessageID: uuid.Must(uuid.NewV7()), UserID: e.user, Now: time.Now(),
	})
	st := "LOCKED"
	if _, err := e.threads.UpdateThread(context.Background(), ports.UpdateThreadInput{ThreadID: locked.ID, ExpectedVersion: 1, State: &st}); err != nil {
		t.Fatal(err)
	}
	archived, _, _ := e.threads.CreateThread(context.Background(), ports.CreateThreadInput{
		ThreadID: uuid.Must(uuid.NewV7()), CommunityID: e.community, ChannelID: e.channel,
		RootMessageID: uuid.Must(uuid.NewV7()), UserID: e.user, Now: time.Now(),
	})
	ar := "ARCHIVED"
	if _, err := e.threads.UpdateThread(context.Background(), ports.UpdateThreadInput{ThreadID: archived.ID, ExpectedVersion: 1, State: &ar}); err != nil {
		t.Fatal(err)
	}
	// A reply to an ARCHIVED thread is accepted (the send pipeline reopens it).
	if rec := e.do("alice", http.MethodPost, "/v1/threads/"+archived.ID.String()+"/messages", sendJSON("revive"), nil); rec.Code != http.StatusCreated {
		t.Fatalf("reply to archived thread: %d %s", rec.Code, rec.Body.String())
	}
	otherChannel, _, _ := e.threads.CreateThread(context.Background(), ports.CreateThreadInput{
		ThreadID: uuid.Must(uuid.NewV7()), CommunityID: e.community, ChannelID: uuid.Must(uuid.NewV7()),
		RootMessageID: uuid.Must(uuid.NewV7()), UserID: e.mod, Now: time.Now(),
	})

	cases := []struct {
		name string
		sub  string
		tid  string
		want int
	}{
		{"locked thread", "alice", locked.ID.String(), http.StatusConflict},
		{"unknown thread", "alice", uuid.NewString(), http.StatusNotFound},
		{"thread in a channel the caller cannot see", "alice", otherChannel.ID.String(), http.StatusNotFound},
		{"missing token", "", open.ID.String(), http.StatusUnauthorized},
		{"inactive account", "gone", open.ID.String(), http.StatusForbidden},
		{"bad thread id", "alice", "nope", http.StatusBadRequest},
	}
	before := len(e.repo.sent)
	for _, tc := range cases {
		rec := e.do(tc.sub, http.MethodPost, "/v1/threads/"+tc.tid+"/messages", sendJSON("x"), nil)
		if rec.Code != tc.want {
			t.Errorf("%s: got %d want %d (%s)", tc.name, rec.Code, tc.want, rec.Body.String())
		}
	}
	if len(e.repo.sent) != before {
		t.Fatal("refused replies must not reach the send pipeline")
	}

	// SEND_IN_THREADS is required (muted / no permission → hidden as 404).
	e.authz.Lacking[communityclient.Key(e.user, e.channel)] = append(e.authz.Lacking[communityclient.Key(e.user, e.channel)], "SEND_IN_THREADS")
	if rec := e.do("alice", http.MethodPost, "/v1/threads/"+open.ID.String()+"/messages", sendJSON("x"), nil); rec.Code != http.StatusNotFound {
		t.Fatalf("without SEND_IN_THREADS: %d", rec.Code)
	}
}

func TestThreadCreateRefusals(t *testing.T) {
	t.Parallel()
	e := newM2Env(t)
	reply := uuid.Must(uuid.NewV7())
	e.threads.replyRoot[reply] = true
	base := "/v1/channels/" + e.channel.String() + "/messages/"
	if rec := e.do("alice", http.MethodPost, base+reply.String()+"/thread", "", nil); rec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("reply as root: %d", rec.Code)
	}
	long := strings.Repeat("x", 161)
	if rec := e.do("alice", http.MethodPost, base+uuid.NewString()+"/thread", `{"name":"`+long+`"}`, nil); rec.Code != http.StatusBadRequest {
		t.Fatalf("161-rune name: %d", rec.Code)
	}
	e.authz.Lacking[communityclient.Key(e.user, e.channel)] = append(e.authz.Lacking[communityclient.Key(e.user, e.channel)], "CREATE_THREADS")
	if rec := e.do("alice", http.MethodPost, base+uuid.NewString()+"/thread", "", nil); rec.Code != http.StatusNotFound {
		t.Fatalf("without CREATE_THREADS: %d", rec.Code)
	}
}

func TestThreadUpdateAuthorization(t *testing.T) {
	t.Parallel()
	e := newM2Env(t)
	th, _, _ := e.threads.CreateThread(context.Background(), ports.CreateThreadInput{
		ThreadID: uuid.Must(uuid.NewV7()), CommunityID: e.community, ChannelID: e.channel,
		RootMessageID: uuid.Must(uuid.NewV7()), UserID: e.user, Now: time.Now(),
	})
	path := "/v1/threads/" + th.ID.String()
	ifm := func(v int) map[string]string { return map[string]string{"If-Match": fmt.Sprintf(`"%d"`, v)} }

	if rec := e.do("alice", http.MethodPatch, path, `{"name":"renamed"}`, nil); rec.Code != http.StatusBadRequest {
		t.Fatalf("missing If-Match: %d", rec.Code)
	}
	if rec := e.do("alice", http.MethodPatch, path, `{"name":"renamed"}`, ifm(1)); rec.Code != http.StatusOK {
		t.Fatalf("creator rename: %d %s", rec.Code, rec.Body.String())
	}
	if rec := e.do("alice", http.MethodPatch, path, `{"state":"LOCKED"}`, ifm(2)); rec.Code != http.StatusForbidden {
		t.Fatalf("creator lock without MANAGE_THREADS: %d", rec.Code)
	}
	if rec := e.do("alice", http.MethodPatch, path, `{"name":"stale"}`, ifm(1)); rec.Code != http.StatusPreconditionFailed {
		t.Fatalf("stale version: %d", rec.Code)
	}
	if rec := e.do("mod", http.MethodPatch, path, `{"state":"locked"}`, ifm(2)); rec.Code != http.StatusOK {
		t.Fatalf("moderator lock: %d %s", rec.Code, rec.Body.String())
	}
	if rec := e.do("mod", http.MethodPatch, path, `{"state":"CLOSED"}`, ifm(3)); rec.Code != http.StatusBadRequest {
		t.Fatalf("unknown state: %d", rec.Code)
	}
	if rec := e.do("alice", http.MethodPatch, path, `{"state":"ARCHIVED"}`, ifm(3)); rec.Code != http.StatusOK {
		t.Fatalf("creator archives own thread: %d %s", rec.Code, rec.Body.String())
	}
	if th, _ := e.threads.GetThread(context.Background(), th.ID); th.State != "ARCHIVED" || th.Name == nil || *th.Name != "renamed" {
		t.Fatalf("final thread=%+v", th)
	}
}

func TestThreadListAndRepliesValidation(t *testing.T) {
	t.Parallel()
	e := newM2Env(t)
	base := "/v1/channels/" + e.channel.String() + "/threads"
	if rec := e.do("alice", http.MethodGet, base+"?cursor=bm9wZQ", "", nil); rec.Code != http.StatusBadRequest {
		t.Fatalf("bad cursor: %d", rec.Code)
	}
	if rec := e.do("alice", http.MethodGet, base+"?state=DONE", "", nil); rec.Code != http.StatusBadRequest {
		t.Fatalf("bad state: %d", rec.Code)
	}
	if rec := e.do("alice", http.MethodGet, base, "", nil); rec.Code != http.StatusOK {
		t.Fatalf("list: %d", rec.Code)
	}
	stranger := uuid.Must(uuid.NewV7())
	if rec := e.do("alice", http.MethodGet, "/v1/channels/"+stranger.String()+"/threads", "", nil); rec.Code != http.StatusNotFound {
		t.Fatalf("list in hidden channel: %d", rec.Code)
	}
	hidden, _, _ := e.threads.CreateThread(context.Background(), ports.CreateThreadInput{
		ThreadID: uuid.Must(uuid.NewV7()), CommunityID: e.community, ChannelID: stranger,
		RootMessageID: uuid.Must(uuid.NewV7()), UserID: e.mod, Now: time.Now(),
	})
	if rec := e.do("alice", http.MethodGet, "/v1/threads/"+hidden.ID.String()+"/messages", "", nil); rec.Code != http.StatusNotFound {
		t.Fatalf("replies of hidden thread: %d", rec.Code)
	}
}

// --- pins / revisions / around --------------------------------------------------

func TestPinsAuthorizationAndLimit(t *testing.T) {
	t.Parallel()
	e := newM2Env(t)
	msg := uuid.Must(uuid.NewV7())
	e.pins.known[msg] = true
	path := "/v1/channels/" + e.channel.String() + "/pins/" + msg.String()

	if rec := e.do("alice", http.MethodPut, path, "", nil); rec.Code != http.StatusNotFound {
		t.Fatalf("pin without MANAGE_MESSAGES: %d", rec.Code)
	}
	if rec := e.do("mod", http.MethodPut, path, "", nil); rec.Code != http.StatusNoContent {
		t.Fatalf("pin: %d %s", rec.Code, rec.Body.String())
	}
	if rec := e.do("mod", http.MethodPut, path, "", nil); rec.Code != http.StatusNoContent {
		t.Fatalf("re-pin must be idempotent: %d", rec.Code)
	}
	if e.pins.max != pin.MaxPerChannel {
		t.Fatalf("cap passed to repo=%d", e.pins.max)
	}
	if rec := e.do("mod", http.MethodPut, "/v1/channels/"+e.channel.String()+"/pins/"+uuid.NewString(), "", nil); rec.Code != http.StatusNotFound {
		t.Fatalf("pin unknown message: %d", rec.Code)
	}
	for i := 1; i < pin.MaxPerChannel; i++ {
		id := uuid.Must(uuid.NewV7())
		e.pins.known[id] = true
		if rec := e.do("mod", http.MethodPut, "/v1/channels/"+e.channel.String()+"/pins/"+id.String(), "", nil); rec.Code != http.StatusNoContent {
			t.Fatalf("pin %d: %d", i, rec.Code)
		}
	}
	extra := uuid.Must(uuid.NewV7())
	e.pins.known[extra] = true
	if rec := e.do("mod", http.MethodPut, "/v1/channels/"+e.channel.String()+"/pins/"+extra.String(), "", nil); rec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("51st pin: %d", rec.Code)
	}
	if rec := e.do("mod", http.MethodDelete, path, "", nil); rec.Code != http.StatusNoContent {
		t.Fatalf("unpin: %d", rec.Code)
	}
	if rec := e.do("mod", http.MethodDelete, path, "", nil); rec.Code != http.StatusNoContent {
		t.Fatalf("unpin twice must be idempotent: %d", rec.Code)
	}

	body := "pinned"
	author := e.user
	e.pins.listing = []ports.PinnedMessage{{
		Message:  message.Message{ID: msg, ChannelID: e.channel, ChannelSeq: 7, AuthorUserID: &author, BodyText: &body, Status: message.StatusActive},
		PinnedAt: time.Now(), PinnedBy: e.mod,
	}}
	rec := e.do("alice", http.MethodGet, "/v1/channels/"+e.channel.String()+"/pins", "", nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("list pins: %d", rec.Code)
	}
	items := decodeMap(t, rec)["items"].([]any)
	if len(items) != 1 || items[0].(map[string]any)["pinned_by"] != e.mod.String() {
		t.Fatalf("pins=%v", items)
	}
	if rec := e.do("", http.MethodGet, "/v1/channels/"+e.channel.String()+"/pins", "", nil); rec.Code != http.StatusUnauthorized {
		t.Fatalf("pins without token: %d", rec.Code)
	}
}

func TestRevisionsModeratorOnlyAndPaging(t *testing.T) {
	t.Parallel()
	e := newM2Env(t)
	path := "/v1/channels/" + e.channel.String() + "/messages/" + uuid.NewString() + "/revisions"
	if rec := e.do("alice", http.MethodGet, path, "", nil); rec.Code != http.StatusNotFound {
		t.Fatalf("author without MANAGE_MESSAGES: %d", rec.Code)
	}
	if rec := e.do("mod", http.MethodGet, path, "", nil); rec.Code != http.StatusNotFound {
		t.Fatalf("unknown message: %d", rec.Code)
	}
	e.revs.found = true
	for i := int32(3); i >= 1; i-- {
		prev, next := fmt.Sprintf("v%d", i), fmt.Sprintf("v%d", i+1)
		e.revs.revs = append(e.revs.revs, ports.Revision{Revision: i, PreviousBody: &prev, NewBody: &next, EditedAt: time.Now()})
	}
	rec := e.do("mod", http.MethodGet, path+"?limit=2", "", nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("revisions: %d", rec.Code)
	}
	out := decodeMap(t, rec)
	if len(out["items"].([]any)) != 2 || out["next_before"] != float64(2) {
		t.Fatalf("page=%v", out)
	}
	if e.revs.gotLimit != 3 || e.revs.gotBefore != 1<<31-1 {
		t.Fatalf("repo got before=%d limit=%d (want MaxInt32, limit+1)", e.revs.gotBefore, e.revs.gotLimit)
	}
	if rec := e.do("mod", http.MethodGet, path+"?before=-1", "", nil); rec.Code != http.StatusBadRequest {
		t.Fatalf("negative before: %d", rec.Code)
	}
}

func TestAroundSeqSplitsAndFlags(t *testing.T) {
	t.Parallel()
	e := newM2Env(t)
	base := "/v1/channels/" + e.channel.String() + "/messages"
	if rec := e.do("alice", http.MethodGet, base+"?around_seq=5&before_seq=9", "", nil); rec.Code != http.StatusBadRequest {
		t.Fatalf("two cursors: %d", rec.Code)
	}
	if rec := e.do("alice", http.MethodGet, base+"?around_seq=-1", "", nil); rec.Code != http.StatusBadRequest {
		t.Fatalf("negative seq: %d", rec.Code)
	}
	body := "anchor"
	e.around.page = ports.AroundPage{
		Messages:      []message.Message{{ID: uuid.Must(uuid.NewV7()), ChannelID: e.channel, ChannelSeq: 5, BodyText: &body, Status: message.StatusActive}},
		HasMoreBefore: true,
	}
	rec := e.do("alice", http.MethodGet, base+"?around_seq=5", "", nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("around: %d", rec.Code)
	}
	out := decodeMap(t, rec)
	if e.around.older != 25 || e.around.newer != 25 || out["has_more_before"] != true || out["has_more_after"] != false {
		t.Fatalf("split=%d/%d out=%v", e.around.older, e.around.newer, out)
	}
	rec = e.do("alice", http.MethodGet, base+"?around_seq=5&limit=9", "", nil)
	if rec.Code != http.StatusOK || e.around.older != 5 || e.around.newer != 4 {
		t.Fatalf("limit 9 split=%d/%d", e.around.older, e.around.newer)
	}
	stranger := uuid.Must(uuid.NewV7())
	if rec := e.do("alice", http.MethodGet, "/v1/channels/"+stranger.String()+"/messages?around_seq=5", "", nil); rec.Code != http.StatusNotFound {
		t.Fatalf("around in hidden channel: %d", rec.Code)
	}
}

func TestReactorsListAuthzKeyAndPaging(t *testing.T) {
	t.Parallel()
	e := newM2Env(t)
	base := "/v1/channels/" + e.channel.String() + "/messages/" + uuid.NewString() + "/reactions/"
	if rec := e.do("alice", http.MethodGet, base+"%F0%9F%91%8D", "", nil); rec.Code != http.StatusNotFound {
		t.Fatalf("unknown message: %d", rec.Code)
	}
	e.reactors.found = true
	for i := 0; i < 5; i++ {
		e.reactors.users = append(e.reactors.users, uuid.Must(uuid.NewV7()))
	}
	rec := e.do("alice", http.MethodGet, base+"%E2%9D%A4%EF%B8%8F?limit=2", "", nil) // ❤️ with VS16
	if rec.Code != http.StatusOK {
		t.Fatalf("reactors: %d %s", rec.Code, rec.Body.String())
	}
	if e.reactors.gotKey != "u:\u2764" {
		t.Fatalf("key must be canonical (VS16 stripped), got %q", e.reactors.gotKey)
	}
	page := decodeMap(t, rec)
	if len(page["user_ids"].([]any)) != 2 || page["next_cursor"] == nil {
		t.Fatalf("page1=%v", page)
	}
	seen := len(page["user_ids"].([]any))
	cursor := page["next_cursor"].(string)
	for cursor != "" {
		page = decodeMap(t, e.do("alice", http.MethodGet, base+"%E2%9D%A4?limit=2&cursor="+cursor, "", nil))
		seen += len(page["user_ids"].([]any))
		cursor, _ = page["next_cursor"].(string)
	}
	if seen != 5 {
		t.Fatalf("paged %d reactors, want 5", seen)
	}
	for name, tc := range map[string]struct {
		path string
		sub  string
		want int
	}{
		"bad cursor":       {base + "%F0%9F%91%8D?cursor=!!", "alice", http.StatusBadRequest},
		"garbage key":      {base + "notanemoji", "alice", http.StatusBadRequest},
		"custom emoji off": {base + "c:" + uuid.NewString(), "alice", http.StatusUnprocessableEntity},
		"no token":         {base + "%F0%9F%91%8D", "", http.StatusUnauthorized},
		"hidden channel":   {"/v1/channels/" + uuid.NewString() + "/messages/" + uuid.NewString() + "/reactions/%F0%9F%91%8D", "alice", http.StatusNotFound},
	} {
		if rec := e.do(tc.sub, http.MethodGet, tc.path, "", nil); rec.Code != tc.want {
			t.Errorf("%s: got %d want %d", name, rec.Code, tc.want)
		}
	}
}
