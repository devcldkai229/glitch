package integration_test

import (
	"context"
	"crypto/rand"
	"crypto/rsa"
	"database/sql"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	_ "github.com/jackc/pgx/v5/stdlib"
	"github.com/pressly/goose/v3"

	httpapi "github.com/devcldkai229/glitch/services/notification/internal/adapters/inbound/http"
	"github.com/devcldkai229/glitch/services/notification/internal/adapters/outbound/communityclient"
	"github.com/devcldkai229/glitch/services/notification/internal/adapters/outbound/identityclient"
	"github.com/devcldkai229/glitch/services/notification/internal/adapters/outbound/postgres"
	"github.com/devcldkai229/glitch/services/notification/internal/application/fanout"
	"github.com/devcldkai229/glitch/services/notification/internal/application/inbox"
	"github.com/devcldkai229/glitch/services/notification/internal/application/janitor"
	"github.com/devcldkai229/glitch/services/notification/internal/application/prefs"
	"github.com/devcldkai229/glitch/services/notification/internal/application/pushdevices"
	"github.com/devcldkai229/glitch/services/notification/internal/auth"
	"github.com/devcldkai229/glitch/services/notification/migrations"
)

const (
	iss      = "https://auth.glitch.test"
	clientID = "notification-test-client"
)

type env struct {
	t         *testing.T
	db        *sql.DB
	store     *postgres.Store
	community *communityclient.Memory
	blocks    *identityclient.MemoryBlocks
	fan       *fanout.Handler
	me, other uuid.UUID
	comm, ch  uuid.UUID
	priv      *rsa.PrivateKey
	srv       *httptest.Server
}

func newEnv(t *testing.T) *env {
	t.Helper()
	dsn, cleanup := startPostgres(t)
	t.Cleanup(cleanup)
	db, err := sql.Open("pgx", dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	if _, err := db.Exec(`CREATE SCHEMA IF NOT EXISTS notification`); err != nil {
		t.Fatal(err)
	}
	if err := goose.SetDialect("postgres"); err != nil {
		t.Fatal(err)
	}
	goose.SetBaseFS(migrations.Files)
	goose.SetTableName("notification.goose_db_version")
	if err := goose.Up(db, "."); err != nil {
		t.Fatalf("goose up: %v", err)
	}
	pool, err := pgxpool.New(context.Background(), dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	e := &env{t: t, db: db, store: postgres.NewStore(pool), me: uuid.Must(uuid.NewV7()), other: uuid.Must(uuid.NewV7()),
		comm: uuid.Must(uuid.NewV7()), ch: uuid.Must(uuid.NewV7())}
	e.community = &communityclient.Memory{Allowed: map[uuid.UUID]map[uuid.UUID]bool{e.ch: {e.me: true, e.other: true}}}
	e.blocks = &identityclient.MemoryBlocks{}
	e.fan = &fanout.Handler{Store: e.store, Prefs: e.store, Community: e.community, Blocks: e.blocks}
	inactive := uuid.Must(uuid.NewV7())
	users := &identityclient.MemoryResolver{Users: map[string]struct {
		ID     uuid.UUID
		Status string
	}{
		identityclient.Key(iss, "me"):       {ID: e.me, Status: "ACTIVE"},
		identityclient.Key(iss, "other"):    {ID: e.other, Status: "ACTIVE"},
		identityclient.Key(iss, "inactive"): {ID: inactive, Status: "SUSPENDED"},
	}}
	if e.priv, err = rsa.GenerateKey(rand.Reader, 2048); err != nil {
		t.Fatal(err)
	}
	e.srv = httptest.NewServer(httpapi.NewMux(httpapi.Deps{
		Verifier: &auth.StaticVerifier{Issuer: iss, ClientID: clientID, PublicKey: &e.priv.PublicKey},
		Inbox:    &inbox.Handler{Users: users, Store: e.store, Community: e.community},
		Prefs:    &prefs.Handler{Users: users, Store: e.store},
		Push:     &pushdevices.Handler{Users: users, Store: e.store},
	}))
	t.Cleanup(e.srv.Close)
	return e
}

func (e *env) token(sub string) string {
	s, _ := jwt.NewWithClaims(jwt.SigningMethodRS256, jwt.MapClaims{
		"sub": sub, "iss": iss, "client_id": clientID, "token_use": "access",
		"exp": time.Now().Add(time.Hour).Unix(), "iat": time.Now().Unix(),
	}).SignedString(e.priv)
	return s
}

func (e *env) do(sub, method, path, body string, hdr ...string) (int, map[string]any, http.Header) {
	e.t.Helper()
	req, _ := http.NewRequest(method, e.srv.URL+path, strings.NewReader(body))
	if body != "" {
		req.Header.Set("Content-Type", "application/json")
	}
	if sub != "" {
		req.Header.Set("Authorization", "Bearer "+e.token(sub))
	}
	for i := 0; i+1 < len(hdr); i += 2 {
		req.Header.Set(hdr[i], hdr[i+1])
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		e.t.Fatal(err)
	}
	defer resp.Body.Close()
	var out map[string]any
	_ = json.NewDecoder(resp.Body).Decode(&out)
	return resp.StatusCode, out, resp.Header
}

func (e *env) count(q string, args ...any) int {
	e.t.Helper()
	var n int
	if err := e.db.QueryRow(q, args...).Scan(&n); err != nil {
		e.t.Fatal(err)
	}
	return n
}

// mention sends message.created mentioning users through the real fan-out.
func (e *env) mention(author uuid.UUID, seq int64, users ...uuid.UUID) (uuid.UUID, uuid.UUID) {
	e.t.Helper()
	msg, evID := uuid.Must(uuid.NewV7()), uuid.Must(uuid.NewV7())
	payload, _ := json.Marshal(map[string]any{"id": msg, "channel_id": e.ch, "community_id": e.comm, "author_id": author,
		"body": fmt.Sprintf("ping %d", seq), "seq": seq, "mentions": map[string]any{"user_ids": users}})
	body, _ := json.Marshal(map[string]any{"event_id": evID, "event_type": "message.created", "schema_version": 1, "payload": json.RawMessage(payload)})
	envl, err := fanout.Decode(body)
	if err != nil {
		e.t.Fatal(err)
	}
	if _, err := e.fan.Handle(context.Background(), envl); err != nil {
		e.t.Fatal(err)
	}
	return msg, evID
}

func TestFanoutStoreIdempotentWithOutbox(t *testing.T) {
	e := newEnv(t)
	author := uuid.Must(uuid.NewV7())
	msg, evID := e.mention(author, 1, e.me, e.other)
	// Redelivery of the same event (F-005).
	payload, _ := json.Marshal(map[string]any{"id": msg, "channel_id": e.ch, "community_id": e.comm, "author_id": author,
		"seq": 1, "mentions": map[string]any{"user_ids": []uuid.UUID{e.me, e.other}}})
	body, _ := json.Marshal(map[string]any{"event_id": evID, "event_type": "message.created", "schema_version": 1, "payload": json.RawMessage(payload)})
	for i := 0; i < 3; i++ {
		envl, _ := fanout.Decode(body)
		if res, err := e.fan.Handle(context.Background(), envl); err != nil || len(res.Inserted) != 0 {
			t.Fatalf("redelivery %d: %v %d", i, err, len(res.Inserted))
		}
	}
	if n := e.count(`SELECT count(*) FROM notification.notifications`); n != 2 {
		t.Fatalf("rows=%d", n)
	}
	if n := e.count(`SELECT count(*) FROM notification.outbox_events WHERE event_type='notification.created'`); n != 2 {
		t.Fatalf("outbox=%d (one push per inserted row, none on replay)", n)
	}
	var routed string
	if err := e.db.QueryRow(`SELECT payload->>'user_id' FROM notification.outbox_events WHERE aggregate_id IN
		(SELECT id FROM notification.notifications WHERE recipient_user_id=$1)`, e.me).Scan(&routed); err != nil || routed != e.me.String() {
		t.Fatalf("outbox routes to recipient: %q %v", routed, err)
	}
	ctx := context.Background()
	preview := func() string {
		var p sql.NullString
		if err := e.db.QueryRow(`SELECT body_preview FROM notification.notifications WHERE recipient_user_id=$1`, e.me).Scan(&p); err != nil {
			t.Fatal(err)
		}
		return p.String
	}
	// Out-of-order edits: rev 3 then rev 2 → rev 3 stays.
	v3, v2 := "third", "second"
	if _, err := e.store.OnMessageChanged(ctx, msg, 3, &v3, false, time.Now()); err != nil {
		t.Fatal(err)
	}
	if _, err := e.store.OnMessageChanged(ctx, msg, 2, &v2, false, time.Now()); err != nil {
		t.Fatal(err)
	}
	if p := preview(); p != "third" {
		t.Fatalf("stale edit won: %q", p)
	}
	// Delete is final: a later (re-delivered) edit cannot restore the text,
	// and the outbox payload no longer carries the preview.
	if _, err := e.store.OnMessageChanged(ctx, msg, 0, nil, true, time.Now()); err != nil {
		t.Fatal(err)
	}
	v9 := "resurrected"
	if _, err := e.store.OnMessageChanged(ctx, msg, 9, &v9, false, time.Now()); err != nil {
		t.Fatal(err)
	}
	if n := e.count(`SELECT count(*) FROM notification.notifications WHERE state='CANCELLED' AND body_preview IS NULL`); n != 2 {
		t.Fatalf("deleted message rows=%d", n)
	}
	if n := e.count(`SELECT count(*) FROM notification.outbox_events WHERE payload->'notification' ? 'body_preview'`); n != 0 {
		t.Fatalf("outbox still carries %d previews", n)
	}
	// message.created arriving after its delete creates nothing; after an
	// edit it keeps the edited preview.
	late, lateEdit := uuid.Must(uuid.NewV7()), uuid.Must(uuid.NewV7())
	if _, err := e.store.OnMessageChanged(ctx, late, 0, nil, true, time.Now()); err != nil {
		t.Fatal(err)
	}
	v4 := "edited before created"
	if _, err := e.store.OnMessageChanged(ctx, lateEdit, 4, &v4, false, time.Now()); err != nil {
		t.Fatal(err)
	}
	for _, m := range []uuid.UUID{late, lateEdit} {
		payload, _ := json.Marshal(map[string]any{"id": m, "channel_id": e.ch, "community_id": e.comm, "author_id": author,
			"body": "original", "seq": 3, "mentions": map[string]any{"user_ids": []uuid.UUID{e.other}}})
		body, _ := json.Marshal(map[string]any{"event_id": uuid.Must(uuid.NewV7()), "event_type": "message.created", "schema_version": 1, "payload": json.RawMessage(payload)})
		envl, _ := fanout.Decode(body)
		if _, err := e.fan.Handle(ctx, envl); err != nil {
			t.Fatal(err)
		}
	}
	if n := e.count(`SELECT count(*) FROM notification.notifications WHERE object_id=$1`, late); n != 0 {
		t.Fatal("created after delete must not create rows")
	}
	var p string
	if err := e.db.QueryRow(`SELECT body_preview FROM notification.notifications WHERE object_id=$1`, lateEdit).Scan(&p); err != nil || p != v4 {
		t.Fatalf("created after edit keeps the edit: %q %v", p, err)
	}
	// Kick: the member's previews of that community disappear.
	if n, err := e.store.CancelMemberMessages(ctx, e.other, e.comm, time.Now()); err != nil || n != 1 {
		t.Fatalf("kick: %d %v", n, err)
	}
}

func TestInboxHTTPContractAndAuthz(t *testing.T) {
	e := newEnv(t)
	author := uuid.Must(uuid.NewV7())
	for i := int64(1); i <= 5; i++ {
		e.mention(author, i, e.me)
	}
	e.mention(author, 9, e.other)

	if code, _, _ := e.do("", "GET", "/v1/notifications", ""); code != 401 {
		t.Fatalf("no token: %d", code)
	}
	if code, _, _ := e.do("inactive", "GET", "/v1/notifications", ""); code != 403 {
		t.Fatalf("inactive: %d", code)
	}
	// #1 paging: 2 + 2 + 1, newest first.
	code, out, hdr := e.do("me", "GET", "/v1/notifications?limit=2", "")
	if code != 200 || len(out["items"].([]any)) != 2 || out["next_cursor"] == nil || hdr.Get("Cache-Control") != "no-store" {
		t.Fatalf("page1: %d %v", code, out)
	}
	first := out["items"].([]any)[0].(map[string]any)
	if first["object_seq"].(float64) != 5 || first["read"].(bool) {
		t.Fatalf("newest first: %v", first)
	}
	seen := 2
	for cur := out["next_cursor"]; cur != nil; {
		_, out, _ = e.do("me", "GET", "/v1/notifications?limit=2&cursor="+cur.(string), "")
		seen += len(out["items"].([]any))
		cur = out["next_cursor"]
	}
	if seen != 5 {
		t.Fatalf("paged %d", seen)
	}
	if code, _, _ := e.do("me", "GET", "/v1/notifications?cursor=not-a-cursor", ""); code != 400 {
		t.Fatalf("bad cursor: %d", code)
	}
	// #2, #3.
	if _, out, _ = e.do("me", "GET", "/v1/notifications/unread-count", ""); out["count"].(float64) != 5 {
		t.Fatalf("count: %v", out)
	}
	_, out, _ = e.do("me", "POST", "/v1/notifications/badges", `{"community_ids":["`+e.comm.String()+`"]}`)
	comms := out["communities"].([]any)
	if len(comms) != 1 || comms[0].(map[string]any)["count"].(float64) != 5 {
		t.Fatalf("badges: %v", out)
	}
	// #4 own row; another user's row is 404 (IDOR).
	nid := first["id"].(string)
	var otherID string
	if err := e.db.QueryRow(`SELECT id FROM notification.notifications WHERE recipient_user_id=$1`, e.other).Scan(&otherID); err != nil {
		t.Fatal(err)
	}
	if code, out, _ = e.do("me", "POST", "/v1/notifications/"+nid+"/read", ""); code != 200 || !out["read"].(bool) {
		t.Fatalf("mark read: %d %v", code, out)
	}
	for _, path := range []string{"/" + otherID + "/read", "/" + otherID + "/target"} {
		method := "POST"
		if strings.HasSuffix(path, "target") {
			method = "GET"
		}
		if code, _, _ = e.do("me", method, "/v1/notifications"+path, ""); code != 404 {
			t.Fatalf("%s other's: %d", path, code)
		}
	}
	if code, _, _ = e.do("me", "DELETE", "/v1/notifications/"+otherID, ""); code != 404 {
		t.Fatalf("hide other's: %d", code)
	}
	// #7 ACL rechecked at click: allowed → seq; Community down → 503; revoked → 404.
	code, out, _ = e.do("me", "GET", "/v1/notifications/"+nid+"/target", "")
	if code != 200 || out["seq"].(float64) != 5 || out["channel_id"] != e.ch.String() {
		t.Fatalf("target: %d %v", code, out)
	}
	e.community.Down = true
	if code, _, _ = e.do("me", "GET", "/v1/notifications/"+nid+"/target", ""); code != 503 {
		t.Fatalf("target community down: %d", code)
	}
	e.community.Down = false
	delete(e.community.Allowed[e.ch], e.me)
	if code, _, _ = e.do("me", "GET", "/v1/notifications/"+nid+"/target", ""); code != 404 {
		t.Fatalf("target after kick: %d", code)
	}
	// #5 by channel needs the community; then everything is read.
	if code, _, _ = e.do("me", "POST", "/v1/notifications/read", `{"channel_id":"`+e.ch.String()+`"}`); code != 400 {
		t.Fatalf("channel without community: %d", code)
	}
	_, out, _ = e.do("me", "POST", "/v1/notifications/read", `{"community_id":"`+e.comm.String()+`","channel_id":"`+e.ch.String()+`"}`)
	if out["marked"].(float64) != 4 {
		t.Fatalf("mark many: %v", out)
	}
	if n := e.count(`SELECT count(*) FROM notification.outbox_events WHERE event_type='notification.read'`); n != 2 {
		t.Fatalf("read pushes=%d", n)
	}
	if _, out, _ = e.do("other", "GET", "/v1/notifications/unread-count", ""); out["count"].(float64) != 1 {
		t.Fatal("other user's unread untouched")
	}
	// #6 hide.
	if code, _, _ = e.do("me", "DELETE", "/v1/notifications/"+nid, ""); code != 204 {
		t.Fatalf("hide: %d", code)
	}
	if _, out, _ = e.do("me", "GET", "/v1/notifications", ""); len(out["items"].([]any)) != 4 {
		t.Fatal("hidden row must leave the inbox")
	}
}

func TestPreferencesHTTPAndFanoutEffect(t *testing.T) {
	e := newEnv(t)
	base := "/v1/notification-preferences/"
	if code, _, _ := e.do("me", "PUT", base+"GLOBAL", `{"community_id":"`+e.comm.String()+`"}`); code != 400 {
		t.Fatalf("global with ids: %d", code)
	}
	if code, _, _ := e.do("me", "PUT", base+"COMMUNITY", `{"quiet_hours":{"start":"25:00","end":"07:00","tz":"Asia/Ho_Chi_Minh"}}`); code != 400 {
		t.Fatalf("bad quiet hours: %d", code)
	}
	mute := time.Now().Add(time.Hour).UTC().Format(time.RFC3339)
	body := `{"community_id":"` + e.comm.String() + `","channel_id":"` + e.ch.String() + `","mute_until":"` + mute + `"}`
	code, out, hdr := e.do("me", "PUT", base+"CHANNEL", body)
	if code != 200 || hdr.Get("ETag") != `"1"` || out["deliver_in_app"] != true {
		t.Fatalf("create: %d %v", code, out)
	}
	if code, _, _ = e.do("me", "PUT", base+"CHANNEL", body); code != 412 {
		t.Fatalf("create twice without If-Match: %d", code)
	}
	if code, _, _ = e.do("me", "PUT", base+"CHANNEL", body, "If-Match", `"7"`); code != 412 {
		t.Fatalf("stale If-Match: %d", code)
	}
	if code, _, _ = e.do("me", "PUT", base+"GLOBAL", `{}`, "If-Match", `"1"`); code != 412 {
		t.Fatalf("If-Match on a missing row must not create it: %d", code)
	}
	if n := e.count(`SELECT count(*) FROM notification.notification_preferences WHERE scope_type='GLOBAL'`); n != 0 {
		t.Fatal("If-Match create rolled back")
	}

	// Muted channel → no row for me; the other user still gets one (FR-052).
	e.mention(uuid.Must(uuid.NewV7()), 1, e.me, e.other)
	if n := e.count(`SELECT count(*) FROM notification.notifications WHERE recipient_user_id=$1`, e.me); n != 0 {
		t.Fatal("muted channel created a row")
	}
	// Blocked author → nothing (FR-005).
	blockedAuthor := uuid.Must(uuid.NewV7())
	e.blocks.Pairs = map[uuid.UUID]map[uuid.UUID]bool{e.other: {blockedAuthor: true}}
	e.mention(blockedAuthor, 2, e.other)
	if n := e.count(`SELECT count(*) FROM notification.notifications WHERE recipient_user_id=$1`, e.other); n != 1 {
		t.Fatalf("blocked author notified: %d", n)
	}

	// Update with If-Match, list, delete back to inherit.
	unmute := `{"community_id":"` + e.comm.String() + `","channel_id":"` + e.ch.String() + `","mentions_only":true}`
	if code, out, hdr = e.do("me", "PUT", base+"CHANNEL", unmute, "If-Match", `"1"`); code != 200 || hdr.Get("ETag") != `"2"` || out["mute_until"] != nil {
		t.Fatalf("update: %d %v", code, out)
	}
	_, out, _ = e.do("me", "GET", "/v1/notification-preferences?community_id="+e.comm.String(), "")
	if len(out["items"].([]any)) != 1 || out["defaults"] == nil {
		t.Fatalf("list: %v", out)
	}
	if _, out, _ = e.do("other", "GET", "/v1/notification-preferences", ""); len(out["items"].([]any)) != 0 {
		t.Fatal("preferences are per user")
	}
	if code, _, _ = e.do("me", "DELETE", base+"CHANNEL?community_id="+e.comm.String()+"&channel_id="+e.ch.String(), ""); code != 204 {
		t.Fatalf("delete: %d", code)
	}
	if code, _, _ = e.do("me", "DELETE", base+"NOPE", ""); code != 404 {
		t.Fatalf("unknown scope: %d", code)
	}
}

// v7At is a UUIDv7 of instant t (as if generated then).
func v7At(t time.Time) uuid.UUID {
	u := postgres.V7Floor(t)
	r := uuid.New()
	copy(u[9:], r[9:])
	u[7] = r[7]
	return u
}

// seedAt inserts an unread MENTION for user created at t, with a v7 id of t.
func (e *env) seedAt(user uuid.UUID, t time.Time) {
	e.t.Helper()
	if _, err := e.db.Exec(`INSERT INTO notification.notifications (id, recipient_user_id, source_event_id,
		notification_type, created_at, updated_at) VALUES ($1, $2, $3, 'MENTION', $4, $4)`,
		v7At(t), user, uuid.New(), t); err != nil {
		e.t.Fatal(err)
	}
}

func TestJanitorRetention(t *testing.T) {
	e := newEnv(t)
	now := time.Now()
	e.seedAt(e.me, now.Add(-91*24*time.Hour))
	e.seedAt(e.other, now.Add(-31*24*time.Hour))
	e.seedAt(e.other, now.Add(-time.Hour))
	d, a, err := (&janitor.Janitor{Store: e.store}).Sweep(context.Background())
	if err != nil || d != 1 || a != 1 {
		t.Fatalf("sweep: deleted=%d auto_read=%d %v", d, a, err)
	}
}

// EXPLAIN the hot paths on 10k rows for one user plus noise (plan §7).
func TestExplainNotificationHotPaths(t *testing.T) {
	e := newEnv(t)
	if _, err := e.db.Exec(`
		INSERT INTO notification.notifications (id, recipient_user_id, source_event_id, notification_type,
		    community_id, channel_id, read_at, created_at, updated_at)
		SELECT gen_random_uuid(), CASE WHEN g % 10 = 0 THEN $1::uuid ELSE gen_random_uuid() END, gen_random_uuid(),
		       CASE WHEN g % 3 = 0 THEN 'REPLY' ELSE 'MENTION' END, $2, $3,
		       CASE WHEN g % 30 = 0 THEN NULL ELSE now() END, now() - make_interval(secs => g), now()
		  FROM generate_series(1, 100000) g`, e.me, e.comm, e.ch); err != nil {
		t.Fatal(err)
	}
	if _, err := e.db.Exec(`ANALYZE notification.notifications`); err != nil {
		t.Fatal(err)
	}
	plan := func(q string, args ...any) string {
		rows, err := e.db.Query("EXPLAIN (ANALYZE, BUFFERS) "+q, args...)
		if err != nil {
			t.Fatal(err)
		}
		defer rows.Close()
		var b strings.Builder
		for rows.Next() {
			var line string
			_ = rows.Scan(&line)
			b.WriteString(line + "\n")
		}
		return b.String()
	}
	cases := []struct {
		name, q, index string
		args           []any
	}{
		{"#1 all", `SELECT id FROM notification.notifications WHERE recipient_user_id = $1 AND state <> 'CANCELLED'
			ORDER BY created_at DESC, id DESC LIMIT 31`, "idx_notifications_inbox", []any{e.me}},
		{"#1 unread", `SELECT id FROM notification.notifications WHERE recipient_user_id = $1 AND read_at IS NULL AND state <> 'CANCELLED'
			ORDER BY created_at DESC, id DESC LIMIT 31`, "idx_notifications_unread", []any{e.me}},
		{"#2 count", strings.Replace(postgres.UnreadCountSQL, "$2", "100", 1), "idx_notifications_unread", []any{e.me}},
		{"#3 badges", postgres.BadgesSQL, "idx_notifications_unread", []any{e.me}},
	}
	for _, c := range cases {
		p := plan(c.q, c.args...)
		if !strings.Contains(p, c.index) || strings.Contains(p, "Seq Scan") {
			t.Fatalf("%s: want %s, no Seq Scan:\n%s", c.name, c.index, p)
		}
		if c.name != "#3 badges" && strings.Contains(p, "Sort") {
			t.Fatalf("%s: unexpected Sort:\n%s", c.name, p)
		}
		t.Logf("%s:\n%s", c.name, p)
	}
	if p := plan(`SELECT 1 FROM notification.notifications WHERE object_id = $1 AND object_type = 'message'`, uuid.New()); !strings.Contains(p, "idx_notifications_object") {
		t.Fatalf("object lookup:\n%s", p)
	}
	// Retention and auto-read walk time-ordered keys, not the heap.
	old := time.Now().Add(-30 * 24 * time.Hour)
	for _, c := range []struct{ name, q, index string }{
		{"retention", "SELECT id FROM notification.notifications WHERE id < $1 AND created_at < $2 ORDER BY id LIMIT 1000", "notifications_pkey"},
		{"auto-read", "SELECT id FROM notification.notifications WHERE id < $1 AND created_at < $2 AND read_at IS NULL AND state <> 'CANCELLED' ORDER BY id LIMIT 1000", "idx_notifications_unread_id"},
	} {
		if p := plan(c.q, postgres.V7Floor(old), old); !strings.Contains(p, c.index) || strings.Contains(p, "Seq Scan") {
			t.Fatalf("%s: want %s:\n%s", c.name, c.index, p)
		}
	}
}
