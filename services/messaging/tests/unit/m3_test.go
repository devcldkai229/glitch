package unit_test

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"

	httpapi "github.com/devcldkai229/glitch/services/messaging/internal/adapters/inbound/http"
	"github.com/devcldkai229/glitch/services/messaging/internal/adapters/outbound/communityclient"
	"github.com/devcldkai229/glitch/services/messaging/internal/adapters/outbound/identityclient"
	"github.com/devcldkai229/glitch/services/messaging/internal/adapters/outbound/snspub"
	"github.com/devcldkai229/glitch/services/messaging/internal/application/access"
	"github.com/devcldkai229/glitch/services/messaging/internal/application/batchget"
	"github.com/devcldkai229/glitch/services/messaging/internal/application/channelactivity"
	"github.com/devcldkai229/glitch/services/messaging/internal/application/contentdeletion"
	"github.com/devcldkai229/glitch/services/messaging/internal/application/getmessage"
	"github.com/devcldkai229/glitch/services/messaging/internal/application/messagerange"
	"github.com/devcldkai229/glitch/services/messaging/internal/application/purgeassets"
	"github.com/devcldkai229/glitch/services/messaging/internal/application/reaction"
	"github.com/devcldkai229/glitch/services/messaging/internal/application/retention"
	"github.com/devcldkai229/glitch/services/messaging/internal/auth"
	"github.com/devcldkai229/glitch/services/messaging/internal/config"
	"github.com/devcldkai229/glitch/services/messaging/internal/domain/message"
	"github.com/devcldkai229/glitch/services/messaging/internal/ports"
	"github.com/devcldkai229/glitch/services/messaging/internal/relay"
)

const (
	internalKey  = "unit-test-internal-read-key-0000000"
	deletionKey  = "unit-test-content-deletion-key-0000"
	retentionKey = "unit-test-retention-key-000000000000"
)

// memInternal fakes ports.InternalRepository.
type memInternal struct {
	mu          sync.Mutex
	activity    []ports.ChannelActivity
	rows        []message.Message
	deletion    []ports.ContentDeletionInput
	deletionRes ports.ContentDeletionResult
	clears      []ports.ClearReactionInput
	clearFound  bool
	reads       []ports.ReadState
	readUser    uuid.UUID
}

func (m *memInternal) QueryReadStates(_ context.Context, userID uuid.UUID, ids []uuid.UUID) ([]ports.ReadState, error) {
	if userID != m.readUser {
		return nil, nil
	}
	var out []ports.ReadState
	for _, r := range m.reads {
		for _, id := range ids {
			if r.ChannelID == id {
				out = append(out, r)
			}
		}
	}
	return out, nil
}

func (m *memInternal) LastSeqs(_ context.Context, ids []uuid.UUID) ([]ports.ChannelActivity, error) {
	var out []ports.ChannelActivity
	for _, a := range m.activity {
		for _, id := range ids {
			if a.ChannelID == id {
				out = append(out, a)
			}
		}
	}
	return out, nil
}

func (m *memInternal) BatchGet(_ context.Context, ids []uuid.UUID) ([]message.Message, error) {
	var out []message.Message
	// Return rows in storage order (not request order) to prove the handler reorders.
	for _, r := range m.rows {
		for _, id := range ids {
			if r.ID == id {
				out = append(out, r)
			}
		}
	}
	return out, nil
}

func (m *memInternal) ReactionTotals(_ context.Context, ids []uuid.UUID) (map[uuid.UUID]int64, error) {
	return map[uuid.UUID]int64{ids[0]: 3}, nil
}

func (m *memInternal) Range(_ context.Context, channelID uuid.UUID, after int64, before *int64, limit int) ([]message.Message, error) {
	var out []message.Message
	for _, r := range m.rows {
		if r.ChannelID == channelID && r.ChannelSeq > after && (before == nil || r.ChannelSeq < *before) && len(out) < limit {
			out = append(out, r)
		}
	}
	return out, nil
}

func (m *memInternal) DeleteAuthorContent(_ context.Context, in ports.ContentDeletionInput) (ports.ContentDeletionResult, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.deletion = append(m.deletion, in)
	return m.deletionRes, nil
}

func (m *memInternal) ClearReaction(_ context.Context, in ports.ClearReactionInput) (bool, int64, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.clears = append(m.clears, in)
	return m.clearFound, 3, nil
}

type m3Env struct {
	*m2Env
	internal *memInternal
	retRepo  *memRetention
}

func newM3Env(t *testing.T, key string) *m3Env {
	t.Helper()
	base := newM2Env(t)
	e := &m3Env{m2Env: base, internal: &memInternal{clearFound: true}, retRepo: &memRetention{}}
	users := &identityclient.MemoryResolver{Users: map[string]struct {
		ID     uuid.UUID
		Status string
	}{
		identityclient.Key(testIssuer, "alice"): {ID: base.user, Status: "ACTIVE"},
		identityclient.Key(testIssuer, "mod"):   {ID: base.mod, Status: "ACTIVE"},
	}}
	e.mux = httpapi.NewMux(httpapi.Deps{
		Verifier:           &auth.StaticVerifier{Issuer: testIssuer, ClientID: testClient, PublicKey: &base.priv.PublicKey},
		Get:                &getmessage.Handler{Users: users, Authz: base.authz, Repo: base.repo},
		ClearReactions:     &reaction.Clear{Users: users, Authz: base.authz, Repo: e.internal},
		InternalKey:        key,
		ContentDeletionKey: deletionKey,
		RetentionKey:       retentionKey,
		LastSeqs:           &channelactivity.Handler{Repo: e.internal},
		UserReadStates:     &channelactivity.ReadStates{Repo: e.internal},
		BatchGet:           &batchget.Handler{Repo: e.internal, Messages: base.repo},
		Range:              &messagerange.Handler{Repo: e.internal},
		ContentDeletion:    &contentdeletion.Handler{Repo: e.internal},
		Retention:          &retention.Enqueue{Repo: e.retRepo},
	})
	return e
}

func (e *m3Env) internalCall(key, method, path, body string) (int, map[string]any) {
	e.t.Helper()
	hdr := map[string]string{}
	if key != "" {
		hdr["X-Glitch-Internal-Key"] = key
	}
	rec := e.do("", method, path, body, hdr)
	if rec.Body.Len() == 0 {
		return rec.Code, nil
	}
	return rec.Code, decodeMap(e.t, rec)
}

func TestInternalRoutesRequireKey(t *testing.T) {
	t.Parallel()
	e := newM3Env(t, internalKey)
	body := `{"channel_ids":["` + e.channel.String() + `"]}`
	if code, _ := e.internalCall("", http.MethodPost, "/internal/v1/channels/last-seq", body); code != http.StatusUnauthorized {
		t.Fatalf("missing key: %d", code)
	}
	if code, _ := e.internalCall("wrong", http.MethodPost, "/internal/v1/channels/last-seq", body); code != http.StatusUnauthorized {
		t.Fatalf("wrong key: %d", code)
	}
	// A user access token is not an internal credential.
	rec := e.do("alice", http.MethodPost, "/internal/v1/channels/last-seq", body, nil)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("bearer instead of key: %d", rec.Code)
	}
	if code, _ := e.internalCall(internalKey, http.MethodPost, "/internal/v1/channels/last-seq", body); code != http.StatusOK {
		t.Fatalf("valid key: %d", code)
	}

	unconfigured := newM3Env(t, "")
	if code, _ := unconfigured.internalCall("anything", http.MethodPost, "/internal/v1/channels/last-seq", body); code != http.StatusServiceUnavailable {
		t.Fatalf("unconfigured key must answer 503, got %d", code)
	}
}

func TestLastSeqsValidationAndShape(t *testing.T) {
	t.Parallel()
	e := newM3Env(t, internalKey)
	at := time.Now().UTC()
	e.internal.activity = []ports.ChannelActivity{{ChannelID: e.channel, LastSeq: 42, LastActivityAt: &at}}

	code, out := e.internalCall(internalKey, http.MethodPost, "/internal/v1/channels/last-seq",
		`{"channel_ids":["`+e.channel.String()+`","`+e.channel.String()+`","`+uuid.NewString()+`"]}`)
	if code != http.StatusOK {
		t.Fatalf("code %d", code)
	}
	items := out["items"].([]any)
	if len(items) != 1 || items[0].(map[string]any)["last_seq"].(float64) != 42 {
		t.Fatalf("items %v", items)
	}

	for name, body := range map[string]string{
		"empty":   `{"channel_ids":[]}`,
		"not-id":  `{"channel_ids":["x"]}`,
		"nil-id":  `{"channel_ids":["` + uuid.Nil.String() + `"]}`,
		"too-big": `{"channel_ids":[` + strings.TrimSuffix(strings.Repeat(`"`+uuid.NewString()+`",`, channelactivity.MaxChannels+1), ",") + `]}`,
	} {
		if code, _ := e.internalCall(internalKey, http.MethodPost, "/internal/v1/channels/last-seq", body); code != http.StatusBadRequest {
			t.Fatalf("%s: want 400, got %d", name, code)
		}
	}
}

func TestRangeReactionsOnlyWhenAsked(t *testing.T) {
	t.Parallel()
	e := newM3Env(t, internalKey)
	e.internal.rows = []message.Message{{ID: uuid.New(), ChannelID: e.channel, ChannelSeq: 1, Status: message.StatusActive}}
	for ask, want := range map[string]any{"": nil, `,"with_reactions":true`: float64(3)} {
		code, out := e.internalCall(internalKey, http.MethodPost, "/internal/v1/messages/range",
			`{"channel_id":"`+e.channel.String()+`","after_seq":0`+ask+`}`)
		if code != http.StatusOK {
			t.Fatalf("code %d", code)
		}
		if got := out["items"].([]any)[0].(map[string]any)["reactions"]; got != want {
			t.Errorf("asked %q: reactions = %v, want %v", ask, got, want)
		}
	}
}

func TestUserReadStatesForCatchup(t *testing.T) {
	t.Parallel()
	e := newM3Env(t, internalKey)
	e.internal.readUser = e.user
	e.internal.reads = []ports.ReadState{{ChannelID: e.channel, LastSeq: 90, LastReadSeq: 40}}
	path := "/internal/v1/users/" + e.user.String() + "/read-states"
	body := `{"channel_ids":["` + e.channel.String() + `","` + uuid.NewString() + `"]}`

	code, out := e.internalCall(internalKey, http.MethodPost, path, body)
	if code != http.StatusOK {
		t.Fatalf("code %d", code)
	}
	items := out["items"].([]any)
	if len(items) != 1 {
		t.Fatalf("items %v", items)
	}
	row := items[0].(map[string]any)
	if row["last_seq"].(float64) != 90 || row["last_read_seq"].(float64) != 40 {
		t.Fatalf("row %v", row)
	}
	// Another user sees their own (empty) cursors, never this user's.
	_, other := e.internalCall(internalKey, http.MethodPost, "/internal/v1/users/"+uuid.NewString()+"/read-states", body)
	if len(other["items"].([]any)) != 0 {
		t.Fatalf("other user %v", other)
	}
	for name, c := range map[string]struct{ key, path, body string }{
		"no key":    {"", path, body},
		"wrong key": {"wrong", path, body},
	} {
		if code, _ := e.internalCall(c.key, http.MethodPost, c.path, c.body); code != http.StatusUnauthorized {
			t.Fatalf("%s: want 401, got %d", name, code)
		}
	}
	if code, _ := e.internalCall(deletionKey, http.MethodPost, path, body); code != http.StatusUnauthorized {
		t.Fatalf("deletion key must not read cursors: %d", code)
	}
	for name, c := range map[string]struct{ path, body string }{
		"bad uid":  {"/internal/v1/users/x/read-states", body},
		"nil uid":  {"/internal/v1/users/" + uuid.Nil.String() + "/read-states", body},
		"no chans": {path, `{"channel_ids":[]}`},
		"bad chan": {path, `{"channel_ids":["x"]}`},
	} {
		if code, _ := e.internalCall(internalKey, http.MethodPost, c.path, c.body); code != http.StatusBadRequest {
			t.Fatalf("%s: want 400, got %d", name, code)
		}
	}
}

func TestBatchGetKeepsRequestOrderAndIsUnredacted(t *testing.T) {
	t.Parallel()
	e := newM3Env(t, internalKey)
	body := "restricted"
	mk := func(seq int64, mod message.ModerationState) message.Message {
		return message.Message{
			ID: uuid.Must(uuid.NewV7()), ChannelID: e.channel, ChannelSeq: seq, AuthorUserID: &e.mod,
			BodyText: &body, Status: message.StatusActive, ModerationState: mod, CreatedAt: time.Now(),
		}
	}
	a, b := mk(1, message.ModerationVisible), mk(2, message.ModerationState("RESTRICTED"))
	e.internal.rows = []message.Message{a, b}

	code, out := e.internalCall(internalKey, http.MethodPost, "/internal/v1/messages/batch-get",
		`{"ids":["`+b.ID.String()+`","`+uuid.NewString()+`","`+a.ID.String()+`"]}`)
	if code != http.StatusOK {
		t.Fatalf("code %d", code)
	}
	items := out["items"].([]any)
	if len(items) != 2 || items[0].(map[string]any)["id"] != b.ID.String() || items[1].(map[string]any)["id"] != a.ID.String() {
		t.Fatalf("order/missing: %v", items)
	}
	first := items[0].(map[string]any)
	if first["moderation_state"] != "RESTRICTED" || first["body"] != "restricted" || first["redacted"] != false {
		t.Fatalf("internal callers get the raw state to decide themselves: %v", first)
	}
	if code, _ := e.internalCall(internalKey, http.MethodPost, "/internal/v1/messages/batch-get",
		`{"ids":[`+strings.TrimSuffix(strings.Repeat(`"`+uuid.NewString()+`",`, batchget.MaxIDs+1), ",")+`]}`); code != http.StatusBadRequest {
		t.Fatalf("over cap: %d", code)
	}
}

func TestContentDeletionBatchesAndCursor(t *testing.T) {
	t.Parallel()
	e := newM3Env(t, internalKey)
	next := ports.AuthorCursor{CreatedAt: time.Date(2026, 11, 1, 10, 0, 0, 123456000, time.UTC), ID: uuid.Must(uuid.NewV7())}
	e.internal.deletionRes = ports.ContentDeletionResult{Tombstoned: 7, Done: false, Next: &next}
	target := uuid.Must(uuid.NewV7())

	code, out := e.internalCall(deletionKey, http.MethodPost, "/internal/v1/users/"+target.String()+"/content-deletion", "")
	if code != http.StatusOK || out["done"] != false || out["tombstoned"].(float64) != 7 {
		t.Fatalf("first batch: %d %v", code, out)
	}
	cursor := out["next_cursor"].(string)
	if len(e.internal.deletion) != 1 {
		t.Fatal("repo not called")
	}
	first := e.internal.deletion[0]
	if first.UserID != target || first.After != nil || first.Limit != contentdeletion.DefaultLimit || len(first.EventIDs) != first.Limit {
		t.Fatalf("first input %+v", first)
	}

	e.internal.deletionRes = ports.ContentDeletionResult{Tombstoned: 1, Done: true}
	code, out = e.internalCall(deletionKey, http.MethodPost, "/internal/v1/users/"+target.String()+"/content-deletion",
		`{"cursor":"`+cursor+`","limit":50}`)
	if code != http.StatusOK || out["done"] != true || out["next_cursor"] != nil {
		t.Fatalf("last batch: %d %v", code, out)
	}
	second := e.internal.deletion[1]
	if second.After == nil || !second.After.CreatedAt.Equal(next.CreatedAt) || second.After.ID != next.ID || second.Limit != 50 {
		t.Fatalf("cursor did not round-trip: %+v", second.After)
	}

	for name, body := range map[string]string{
		"bad-cursor": `{"cursor":"!!"}`,
		"limit-high": `{"limit":501}`,
		"limit-neg":  `{"limit":-1}`,
	} {
		if code, _ := e.internalCall(deletionKey, http.MethodPost, "/internal/v1/users/"+target.String()+"/content-deletion", body); code != http.StatusBadRequest {
			t.Fatalf("%s: want 400, got %d", name, code)
		}
	}
	if code, _ := e.internalCall(deletionKey, http.MethodPost, "/internal/v1/users/not-a-uuid/content-deletion", ""); code != http.StatusBadRequest {
		t.Fatalf("bad uid: %d", code)
	}
}

func TestClearReactionRequiresManageMessages(t *testing.T) {
	t.Parallel()
	e := newM3Env(t, internalKey)
	mid := uuid.Must(uuid.NewV7())
	path := "/v1/channels/" + e.channel.String() + "/messages/" + mid.String() + "/reactions/%F0%9F%91%8D"

	if rec := e.do("", http.MethodDelete, path, "", nil); rec.Code != http.StatusUnauthorized {
		t.Fatalf("no token: %d", rec.Code)
	}
	if rec := e.do("alice", http.MethodDelete, path, "", nil); rec.Code != http.StatusNotFound {
		t.Fatalf("member without MANAGE_MESSAGES must not clear (404), got %d", rec.Code)
	}
	if len(e.internal.clears) != 0 {
		t.Fatal("repo called for a denied actor")
	}
	if rec := e.do("mod", http.MethodDelete, path, "", nil); rec.Code != http.StatusNoContent {
		t.Fatalf("moderator: %d %s", rec.Code, rec.Body.String())
	}
	if got := e.internal.clears[0]; got.ActorID != e.mod || got.MessageID != mid || got.ChannelID != e.channel || got.OutboxEventID == uuid.Nil {
		t.Fatalf("input %+v", got)
	}
	e.internal.clearFound = false
	if rec := e.do("mod", http.MethodDelete, path, "", nil); rec.Code != http.StatusNotFound {
		t.Fatalf("missing message: %d", rec.Code)
	}
	if rec := e.do("mod", http.MethodDelete, "/v1/channels/"+e.channel.String()+"/messages/"+mid.String()+"/reactions/c:not-supported", "", nil); rec.Code != http.StatusUnprocessableEntity && rec.Code != http.StatusBadRequest {
		t.Fatalf("custom key: %d", rec.Code)
	}
}

func TestRedactModeratedMessages(t *testing.T) {
	t.Parallel()
	e := newM3Env(t, internalKey)
	body := "only author and mods"
	restricted := message.Message{
		ID: uuid.Must(uuid.NewV7()), ChannelID: e.channel, ChannelSeq: 1, AuthorUserID: &e.mod,
		BodyText: &body, Status: message.StatusActive, ModerationState: message.ModerationState("RESTRICTED"),
		CreatedAt: time.Now(),
	}
	e.repo.byID[restricted.ID] = restricted
	path := "/v1/channels/" + e.channel.String() + "/messages/" + restricted.ID.String()

	// alice: member, not author, lacks MANAGE_MESSAGES → body withheld.
	rec := e.do("alice", http.MethodGet, path, "", nil)
	out := decodeMap(t, rec)
	if rec.Code != http.StatusOK || out["body"] != nil || out["redacted"] != true || out["moderation_state"] != "RESTRICTED" {
		t.Fatalf("member view: %d %v", rec.Code, out)
	}
	// mod is the author here and a moderator → full body.
	rec = e.do("mod", http.MethodGet, path, "", nil)
	out = decodeMap(t, rec)
	if out["body"] != body || out["redacted"] != false {
		t.Fatalf("author/mod view: %v", out)
	}

	// Moderator who is not the author also sees it; an authz failure redacts.
	other := uuid.Must(uuid.NewV7())
	dtos := []ports.MessageDTO{{ID: restricted.ID, ChannelID: e.channel, AuthorID: &other, Body: &body, ModerationState: "RESTRICTED"}}
	access.RedactModerated(context.Background(), e.authz, e.mod, dtos)
	if dtos[0].Body == nil {
		t.Fatal("moderator must see restricted body")
	}
	failing := &communityclient.MemoryAuthz{Err: errors.New("community down")}
	access.RedactModerated(context.Background(), failing, e.mod, dtos)
	if dtos[0].Body != nil || !dtos[0].Redacted {
		t.Fatal("authz failure must redact (fail closed)")
	}
	visible := []ports.MessageDTO{{ChannelID: e.channel, AuthorID: &other, Body: &body, ModerationState: "VISIBLE"}}
	access.RedactModerated(context.Background(), failing, e.user, visible)
	if visible[0].Body == nil {
		t.Fatal("VISIBLE messages never call authz nor redact")
	}
}

// memRetention fakes ports.RetentionRepository.
type memRetention struct {
	mu       sync.Mutex
	enqueued []ports.EnqueueRetentionInput
	err      error
	claimed  bool
	batches  []ports.RetentionBatchResult
	errs     []error
	calls    int
	failed   []string
}

func (m *memRetention) EnqueueRetention(_ context.Context, in ports.EnqueueRetentionInput) (ports.RetentionJob, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.enqueued = append(m.enqueued, in)
	if m.err != nil {
		return ports.RetentionJob{}, m.err
	}
	return ports.RetentionJob{ID: in.JobID, CommunityID: in.CommunityID, ChannelID: in.ChannelID, CutoffAt: in.CutoffAt, State: "PENDING"}, nil
}

func (m *memRetention) ClaimRetention(context.Context, string, time.Duration, time.Time) (ports.RetentionJob, bool, error) {
	if m.claimed {
		return ports.RetentionJob{}, false, nil
	}
	m.claimed = true
	return ports.RetentionJob{ID: uuid.Must(uuid.NewV7()), State: "RUNNING"}, true, nil
}

func (m *memRetention) RetentionBatch(_ context.Context, in ports.RetentionBatchInput) (ports.RetentionBatchResult, error) {
	if len(in.EventIDs) < in.Window {
		return ports.RetentionBatchResult{}, errors.New("not enough event ids")
	}
	i := m.calls
	m.calls++
	if i < len(m.errs) && m.errs[i] != nil {
		return ports.RetentionBatchResult{}, m.errs[i]
	}
	return m.batches[i], nil
}

func (m *memRetention) FailRetention(_ context.Context, _ uuid.UUID, _ string, _ int, code string) error {
	m.failed = append(m.failed, code)
	return nil
}

func TestRetentionEnqueueValidation(t *testing.T) {
	t.Parallel()
	e := newM3Env(t, internalKey)
	path := "/internal/v1/channels/" + e.channel.String() + "/retention-jobs"
	old := time.Now().Add(-48 * time.Hour).UTC().Format(time.RFC3339Nano)

	code, out := e.internalCall(retentionKey, http.MethodPost, path, `{"community_id":"`+e.community.String()+`","cutoff_at":"`+old+`"}`)
	if code != http.StatusAccepted || out["state"] != "PENDING" {
		t.Fatalf("enqueue: %d %v", code, out)
	}
	recent := time.Now().Add(-time.Minute).UTC().Format(time.RFC3339Nano)
	if code, _ := e.internalCall(retentionKey, http.MethodPost, path, `{"community_id":"`+e.community.String()+`","cutoff_at":"`+recent+`"}`); code != http.StatusBadRequest {
		t.Fatalf("cutoff within MinAge must be refused: %d", code)
	}
	if code, _ := e.internalCall(retentionKey, http.MethodPost, path, `{"community_id":"x","cutoff_at":"`+old+`"}`); code != http.StatusBadRequest {
		t.Fatalf("bad community: %d", code)
	}
	// The store refuses a channel owned by another community (guard in SQL) → 404.
	e.retRepo.err = ports.ErrNotFound
	if code, _ := e.internalCall(retentionKey, http.MethodPost, path, `{"community_id":"`+e.community.String()+`","cutoff_at":"`+old+`"}`); code != http.StatusNotFound {
		t.Fatalf("foreign channel: %d", code)
	}
}

func TestRetentionWorkerLoop(t *testing.T) {
	t.Parallel()
	repo := &memRetention{batches: []ports.RetentionBatchResult{{Tombstoned: 500}, {Tombstoned: 500}, {Tombstoned: 3, Done: true}}}
	w := &retention.Worker{Repo: repo, Owner: "test:1", Lease: time.Minute, Window: 500, MaxAttempts: 3}
	ran, err := w.RunOnce(context.Background())
	if err != nil || !ran || repo.calls != 3 || len(repo.failed) != 0 {
		t.Fatalf("drive to done: ran=%v err=%v calls=%d failed=%v", ran, err, repo.calls, repo.failed)
	}
	if ran, err := w.RunOnce(context.Background()); ran || err != nil {
		t.Fatalf("nothing due: ran=%v err=%v", ran, err)
	}

	lost := &memRetention{errs: []error{ports.ErrLeaseLost}, batches: []ports.RetentionBatchResult{{}}}
	w.Repo = lost
	if ran, err := w.RunOnce(context.Background()); !ran || err != nil || len(lost.failed) != 0 {
		t.Fatalf("lease lost must stop quietly: ran=%v err=%v failed=%v", ran, err, lost.failed)
	}

	broken := &memRetention{errs: []error{errors.New("db down")}, batches: []ports.RetentionBatchResult{{}}}
	w.Repo = broken
	if _, err := w.RunOnce(context.Background()); err == nil || len(broken.failed) != 1 || broken.failed[0] != "batch_failed" {
		t.Fatalf("batch error must release the job: err=%v failed=%v", err, broken.failed)
	}

	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	stopped := &memRetention{batches: []ports.RetentionBatchResult{{}}}
	w.Repo = stopped
	if _, err := w.RunOnce(ctx); err != nil || stopped.calls != 0 || len(stopped.failed) != 1 {
		t.Fatalf("shutdown must release the lease without a batch: err=%v calls=%d failed=%v", err, stopped.calls, stopped.failed)
	}
}

type memPurge struct {
	jobs   []ports.PurgeJob
	marked []uuid.UUID
}

func (m *memPurge) LeasePurge(context.Context, int, time.Duration) ([]ports.PurgeJob, error) {
	return m.jobs, nil
}

func (m *memPurge) MarkPurged(_ context.Context, ids []uuid.UUID) error {
	m.marked = append(m.marked, ids...)
	return nil
}

type memDeleter struct{ fail map[string]bool }

func (d memDeleter) DeleteObject(_ context.Context, key string) error {
	if d.fail[key] {
		return errors.New("storage down")
	}
	return nil
}

func TestPurgeJanitorMarksOnlyDeletedObjects(t *testing.T) {
	t.Parallel()
	ok, bad := uuid.Must(uuid.NewV7()), uuid.Must(uuid.NewV7())
	repo := &memPurge{jobs: []ports.PurgeJob{{AssetID: ok, ObjectKey: "a"}, {AssetID: bad, ObjectKey: "b"}}}
	j := &purgeassets.Janitor{Repo: repo, Store: memDeleter{fail: map[string]bool{"b": true}}, Batch: 10, Lease: time.Minute}
	n, err := j.RunOnce(context.Background())
	if err == nil || n != 1 || len(repo.marked) != 1 || repo.marked[0] != ok {
		t.Fatalf("n=%d err=%v marked=%v", n, err, repo.marked)
	}
}

type recordingSNS struct {
	err  error
	seen []string
}

func (r *recordingSNS) PublishSNS(_ context.Context, env relay.Envelope) error {
	r.seen = append(r.seen, env.EventType)
	return r.err
}

func TestSNSPublisherGuardsAndOrdering(t *testing.T) {
	t.Parallel()
	for _, bad := range []string{"https://sns.ap-southeast-1.amazonaws.com", "http://example.com", "not a url",
		"http://localstack.attacker.example", "http://mylocalstack.corp:4566"} {
		if err := snspub.ValidateLocalEndpoint(bad); err == nil {
			t.Fatalf("endpoint %q must be refused", bad)
		}
	}
	for _, good := range []string{"http://localhost:4566", "http://127.0.0.1:4566", "http://localstack:4566"} {
		if err := snspub.ValidateLocalEndpoint(good); err != nil {
			t.Fatalf("endpoint %q: %v", good, err)
		}
	}
	if _, err := snspub.New(snspub.Config{Endpoint: "http://localhost:4566"}); err == nil {
		t.Fatal("missing topic must be refused")
	}
	for ev, want := range map[string]bool{
		"message.created": true, "message.deleted": true, "thread.updated": true,
		"reaction.changed": false, "read_cursor.advanced": false, "attachment.scanned": false,
	} {
		if snspub.Durable(ev) != want {
			t.Fatalf("Durable(%s) != %v", ev, want)
		}
	}

	// An SNS outage must not delay realtime: Redis is published first, and the
	// SNS error still fails the event so the durable bus is retried.
	redis := &relay.RecordingPublisher{}
	sns := &recordingSNS{err: errors.New("sns down")}
	pub := &relay.MultiPublisher{Redis: redis, SNS: sns}
	env := relay.Envelope{EventType: "message.created"}
	if err := pub.Publish(context.Background(), "rt:ch:x", env); err == nil || len(redis.Calls) != 1 {
		t.Fatalf("err=%v redis=%d", err, len(redis.Calls))
	}
	sns.err = nil
	if err := pub.Publish(context.Background(), "rt:ch:x", env); err != nil || len(redis.Calls) != 2 || len(sns.seen) != 2 {
		t.Fatalf("retry: err=%v redis=%d sns=%d", err, len(redis.Calls), len(sns.seen))
	}
	// A Redis failure fails the event before SNS is tried.
	redis.Err = errors.New("redis down")
	if err := pub.Publish(context.Background(), "rt:ch:x", env); err == nil || len(sns.seen) != 2 {
		t.Fatalf("redis failure must fail the event without SNS: err=%v sns=%d", err, len(sns.seen))
	}
}

func TestInternalKeysAreScopedPerCaller(t *testing.T) {
	t.Parallel()
	e := newM3Env(t, internalKey)
	target := uuid.Must(uuid.NewV7()).String()
	deletion := "/internal/v1/users/" + target + "/content-deletion"
	retentionPath := "/internal/v1/channels/" + e.channel.String() + "/retention-jobs"
	old := time.Now().Add(-48 * time.Hour).UTC().Format(time.RFC3339Nano)
	retBody := `{"community_id":"` + e.community.String() + `","cutoff_at":"` + old + `"}`
	read := `{"channel_ids":["` + e.channel.String() + `"]}`

	for name, c := range map[string]struct{ key, method, path, body string }{
		"read key cannot delete content": {internalKey, http.MethodPost, deletion, ""},
		"read key cannot run retention":  {internalKey, http.MethodPost, retentionPath, retBody},
		"deletion key cannot read":       {deletionKey, http.MethodPost, "/internal/v1/channels/last-seq", read},
		"deletion key cannot retention":  {deletionKey, http.MethodPost, retentionPath, retBody},
		"retention key cannot delete":    {retentionKey, http.MethodPost, deletion, ""},
		"retention key cannot batch-get": {retentionKey, http.MethodPost, "/internal/v1/messages/batch-get", `{"ids":["` + target + `"]}`},
	} {
		if code, _ := e.internalCall(c.key, c.method, c.path, c.body); code != http.StatusUnauthorized {
			t.Fatalf("%s: want 401, got %d", name, code)
		}
	}
	if len(e.internal.deletion) != 0 || len(e.retRepo.enqueued) != 0 {
		t.Fatal("a wrongly scoped key reached a destructive store")
	}
}

func TestConfigRejectsWeakInternalKeys(t *testing.T) {
	base := map[string]string{
		"DATABASE_URL": "postgres://x", "AUTH_ISSUER": "https://auth.glitch.test",
		"AUTH_CLIENT_ID": "c", "JWKS_URL": "https://x/jwks",
	}
	for k, v := range base {
		t.Setenv(k, v)
	}
	strong := strings.Repeat("a", 32)
	for name, env := range map[string]map[string]string{
		"placeholder": {"MESSAGING_INTERNAL_API_KEY": "<generate-locally-messaging-read-key>"},
		"too short":   {"MESSAGING_CONTENT_DELETION_KEY": "short"},
		"reused key":  {"MESSAGING_INTERNAL_API_KEY": strong, "MESSAGING_RETENTION_KEY": strong},
	} {
		for _, k := range []string{"MESSAGING_INTERNAL_API_KEY", "MESSAGING_CONTENT_DELETION_KEY", "MESSAGING_RETENTION_KEY"} {
			t.Setenv(k, "")
		}
		for k, v := range env {
			t.Setenv(k, v)
		}
		if _, err := config.Load(config.DefaultPort); err == nil {
			t.Fatalf("%s: config must be refused", name)
		}
	}
	t.Setenv("MESSAGING_INTERNAL_API_KEY", strong)
	t.Setenv("MESSAGING_RETENTION_KEY", strings.Repeat("b", 32))
	t.Setenv("MESSAGING_CONTENT_DELETION_KEY", "")
	if _, err := config.Load(config.DefaultPort); err != nil {
		t.Fatalf("valid keys: %v", err)
	}
}

func TestRangePagesInSeqOrderAndHidesDeletedBodies(t *testing.T) {
	t.Parallel()
	e := newM3Env(t, internalKey)
	body := "hello"
	for seq := int64(1); seq <= 5; seq++ {
		st := message.StatusActive
		if seq == 3 {
			st = message.StatusDeleted
		}
		var pinned *time.Time
		if seq == 4 {
			at := time.Now()
			pinned = &at
		}
		e.internal.rows = append(e.internal.rows, message.Message{
			ID: uuid.Must(uuid.NewV7()), CommunityID: e.channel, ChannelID: e.channel, ChannelSeq: seq,
			AuthorUserID: &e.user, BodyText: &body, Status: st, ModerationState: message.ModerationVisible,
			ContentRevision: 1, CreatedAt: time.Now(), PinnedAt: pinned,
		})
	}
	call := func(body string) (int, map[string]any) {
		return e.internalCall(internalKey, http.MethodPost, "/internal/v1/messages/range", body)
	}
	code, out := call(`{"channel_id":"` + e.channel.String() + `","after_seq":0,"limit":2}`)
	if code != http.StatusOK {
		t.Fatalf("code %d", code)
	}
	items := out["items"].([]any)
	if len(items) != 2 || out["next_after_seq"].(float64) != 2 {
		t.Fatalf("page 1: %v", out)
	}
	code, out = call(`{"channel_id":"` + e.channel.String() + `","after_seq":2,"limit":2}`)
	items = out["items"].([]any)
	third := items[0].(map[string]any)
	if code != http.StatusOK || third["seq"].(float64) != 3 || third["deleted"] != true || third["body"] != nil {
		t.Fatalf("deleted row must carry no body: %v", third)
	}
	if third["pinned"] != false || items[1].(map[string]any)["pinned"] != true {
		t.Fatalf("pinned flag: %v", items)
	}
	code, out = call(`{"channel_id":"` + e.channel.String() + `","after_seq":4}`)
	if code != http.StatusOK || len(out["items"].([]any)) != 1 || out["next_after_seq"] != nil {
		t.Fatalf("last page: %d %v", code, out)
	}
	for name, body := range map[string]string{
		"bad-id":        `{"channel_id":"x","after_seq":0}`,
		"neg-after":     `{"channel_id":"` + e.channel.String() + `","after_seq":-1}`,
		"over-limit":    `{"channel_id":"` + e.channel.String() + `","after_seq":0,"limit":501}`,
		"before<=after": `{"channel_id":"` + e.channel.String() + `","after_seq":4,"before_seq":4}`,
	} {
		if code, _ := call(body); code != http.StatusBadRequest {
			t.Fatalf("%s: want 400, got %d", name, code)
		}
	}
	if code, _ := e.internalCall(retentionKey, http.MethodPost, "/internal/v1/messages/range",
		`{"channel_id":"`+e.channel.String()+`","after_seq":0}`); code != http.StatusUnauthorized {
		t.Fatalf("retention key must not read range: %d", code)
	}
}
