package unit_test

import (
	"context"
	"crypto/rand"
	"crypto/rsa"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"

	httpapi "github.com/devcldkai229/glitch/services/realtime/internal/adapters/inbound/http"
	"github.com/devcldkai229/glitch/services/realtime/internal/adapters/inbound/ws"
	"github.com/devcldkai229/glitch/services/realtime/internal/adapters/outbound/communityclient"
	"github.com/devcldkai229/glitch/services/realtime/internal/adapters/outbound/identityclient"
	"github.com/devcldkai229/glitch/services/realtime/internal/application/issueticket"
	"github.com/devcldkai229/glitch/services/realtime/internal/auth"
	"github.com/devcldkai229/glitch/services/realtime/internal/hub"
	"github.com/devcldkai229/glitch/services/realtime/internal/protocol"
)

type recEphemeral struct {
	mu    sync.Mutex
	typed []uuid.UUID
}

func (r *recEphemeral) PublishTyping(_ context.Context, ch, _ uuid.UUID) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.typed = append(r.typed, ch)
	return nil
}

type memPresence struct {
	mu sync.Mutex
	n  map[uuid.UUID]int
}

func (p *memPresence) Connect(_ context.Context, id uuid.UUID) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.n[id]++
	return nil
}
func (p *memPresence) Refresh(context.Context, uuid.UUID) error { return nil }
func (p *memPresence) Disconnect(_ context.Context, id uuid.UUID) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.n[id]--
	return nil
}
func (p *memPresence) Online(_ context.Context, ids []uuid.UUID) (map[uuid.UUID]bool, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	out := map[uuid.UUID]bool{}
	for _, id := range ids {
		out[id] = p.n[id] > 0
	}
	return out, nil
}

type rtEnv struct {
	*wsEnv
	eph  *recEphemeral
	pres *memPresence
	bob  uuid.UUID
}

func newRTEnv(t *testing.T) *rtEnv {
	t.Helper()
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	alice, bob := uuid.Must(uuid.NewV7()), uuid.Must(uuid.NewV7())
	users := &identityclient.MemoryResolver{Users: map[string]struct {
		ID     uuid.UUID
		Status string
	}{
		identityclient.Key(testIssuer, "alice"): {ID: alice, Status: "ACTIVE"},
		identityclient.Key(testIssuer, "bob"):   {ID: bob, Status: "ACTIVE"},
	}}
	tickets := &memTickets{}
	authz := &communityclient.MemoryAuthz{Allowed: map[uuid.UUID]bool{}}
	eph := &recEphemeral{}
	pres := &memPresence{n: map[uuid.UUID]int{}}
	h := hub.New(&fakePubSub{}, hub.Options{})
	mux := httpapi.NewMux(httpapi.Deps{
		Verifier:    &auth.StaticVerifier{Issuer: testIssuer, ClientID: testClient, PublicKey: &key.PublicKey},
		IssueTicket: &issueticket.Handler{Users: users, Tickets: tickets, TTL: 30 * time.Second, WSURL: "ws://test/ws"},
		Tickets:     tickets, Hub: h, Authz: authz, Presence: pres, Ephemeral: eph, ReauthLead: time.Second,
		MaxFrame: 16 << 10, MaxSubs: 3, Heartbeat: 30 * time.Second, IdleTimeout: 10 * time.Second,
		Recheck: (&ws.Revalidator{Hub: h, Authz: authz}).Recheck,
	})
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	return &rtEnv{wsEnv: &wsEnv{srv: srv, hub: h, authz: authz, tickets: tickets, key: key, userID: alice}, eph: eph, pres: pres, bob: bob}
}

func (e *rtEnv) ticketFor(t *testing.T, sub string, exp time.Time) string {
	t.Helper()
	res, out := e.issue(t, signToken(t, e.key, sub, "access", exp))
	if res.StatusCode != http.StatusOK {
		t.Fatalf("issue: %d", res.StatusCode)
	}
	return out["ticket"]
}

// reauth_required arrives a minute before expiry; a fresh ticket of the same
// user extends the session; another user's ticket is refused.
func TestReauthExtendsSession(t *testing.T) {
	t.Parallel()
	e := newRTEnv(t)
	// Token expires in 3s; reauth_required comes 1s before (ReauthLead in the env).
	c, _, err := e.dial(t, e.ticketFor(t, "alice", time.Now().Add(3*time.Second)))
	if err != nil {
		t.Fatal(err)
	}
	defer c.CloseNow()
	if f := readFrame(t, c); f.Op != protocol.OpHello {
		t.Fatalf("hello: %s", f.Op)
	}
	if f := readFrame(t, c); f.Op != protocol.OpReauthRequired {
		t.Fatalf("want reauth_required, got %s", f.Op)
	}
	writeFrame(t, c, `{"op":"reauth","ref":"r1","d":{"ticket":"`+e.ticketFor(t, "bob", time.Now().Add(time.Hour))+`"}}`)
	if f := readFrame(t, c); f.Op != protocol.OpError || !strings.Contains(string(f.D), protocol.ErrReauthFailed) {
		t.Fatalf("other user's ticket: %s %s", f.Op, f.D)
	}
	writeFrame(t, c, `{"op":"reauth","ref":"r2","d":{"ticket":"`+e.ticketFor(t, "alice", time.Now().Add(time.Hour))+`"}}`)
	f := readFrame(t, c)
	if f.Op != protocol.OpReauthOK || f.Ref != "r2" {
		t.Fatalf("reauth: %s %s", f.Op, f.D)
	}
	// Past the original expiry the connection is still alive.
	time.Sleep(3 * time.Second)
	writeFrame(t, c, `{"op":"ping","ref":"p"}`)
	if f := readFrame(t, c); f.Op != protocol.OpPong {
		t.Fatalf("after original expiry: %s", f.Op)
	}
}

// A reauth re-checks every subscription: a channel the user lost access to
// is revoked before reauth_ok.
func TestReauthRechecksSubscriptions(t *testing.T) {
	t.Parallel()
	e := newRTEnv(t)
	ch := uuid.Must(uuid.NewV7())
	e.authz.SetAllowed(ch, true)
	c, _, err := e.dial(t, e.ticketFor(t, "alice", time.Now().Add(time.Hour)))
	if err != nil {
		t.Fatal(err)
	}
	defer c.CloseNow()
	readFrame(t, c) // hello
	writeFrame(t, c, `{"op":"sub","ref":"s","d":{"channel_ids":["`+ch.String()+`"]}}`)
	if f := readFrame(t, c); f.Op != protocol.OpSubOK {
		t.Fatalf("sub: %s", f.Op)
	}
	e.authz.SetAllowed(ch, false)
	writeFrame(t, c, `{"op":"reauth","ref":"r","d":{"ticket":"`+e.ticketFor(t, "alice", time.Now().Add(2*time.Hour))+`"}}`)
	f := readFrame(t, c)
	if f.Op != protocol.OpRevoked || !strings.Contains(string(f.D), ch.String()) {
		t.Fatalf("want revoked first, got %s %s", f.Op, f.D)
	}
	if f := readFrame(t, c); f.Op != protocol.OpReauthOK {
		t.Fatalf("reauth: %s", f.Op)
	}
}

// Typing is accepted only for subscribed channels and throttled; presence
// counts the connection while it lives.
func TestTypingAndPresence(t *testing.T) {
	t.Parallel()
	e := newRTEnv(t)
	ch, other := uuid.Must(uuid.NewV7()), uuid.Must(uuid.NewV7())
	e.authz.Allowed[ch] = true
	c, _, err := e.dial(t, e.ticketFor(t, "alice", time.Now().Add(time.Hour)))
	if err != nil {
		t.Fatal(err)
	}
	readFrame(t, c) // hello
	writeFrame(t, c, `{"op":"sub","ref":"s","d":{"channel_ids":["`+ch.String()+`"]}}`)
	if f := readFrame(t, c); f.Op != protocol.OpSubOK {
		t.Fatalf("sub: %s", f.Op)
	}
	writeFrame(t, c, `{"op":"typing","ref":"t0","d":{"channel_id":"`+other.String()+`"}}`)
	if f := readFrame(t, c); f.Op != protocol.OpError || !strings.Contains(string(f.D), protocol.ErrNotSubscribed) {
		t.Fatalf("typing in an unsubscribed channel: %s %s", f.Op, f.D)
	}
	for i := 0; i < 5; i++ {
		writeFrame(t, c, `{"op":"typing","d":{"channel_id":"`+ch.String()+`"}}`)
	}
	writeFrame(t, c, `{"op":"ping","ref":"p"}`)
	readFrame(t, c) // pong: all typing frames were handled
	e.eph.mu.Lock()
	n := len(e.eph.typed)
	e.eph.mu.Unlock()
	if n != 1 {
		t.Fatalf("typing must be throttled to one per %s, got %d", "3s", n)
	}

	// Presence query over HTTP sees the open connection.
	body := `{"user_ids":["` + e.userID.String() + `","` + e.bob.String() + `"]}`
	req, _ := http.NewRequest(http.MethodPost, e.srv.URL+"/v1/presence/query", strings.NewReader(body))
	req.Header.Set("Authorization", "Bearer "+signToken(t, e.key, "bob", "access", time.Now().Add(time.Hour)))
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	var out struct {
		Items []struct {
			UserID string `json:"user_id"`
			Online *bool  `json:"online"`
		} `json:"items"`
	}
	_ = json.NewDecoder(res.Body).Decode(&out)
	res.Body.Close()
	if len(out.Items) != 2 || out.Items[0].Online == nil || !*out.Items[0].Online || *out.Items[1].Online {
		t.Fatalf("presence: %+v", out.Items)
	}
	c.CloseNow()
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		e.pres.mu.Lock()
		n := e.pres.n[e.userID]
		e.pres.mu.Unlock()
		if n == 0 {
			return
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatal("presence must be released when the connection closes")
}
