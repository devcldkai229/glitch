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
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/coder/websocket"
	httpapi "github.com/devcldkai229/glitch/services/realtime/internal/adapters/inbound/http"
	"github.com/devcldkai229/glitch/services/realtime/internal/adapters/outbound/communityclient"
	"github.com/devcldkai229/glitch/services/realtime/internal/adapters/outbound/identityclient"
	"github.com/devcldkai229/glitch/services/realtime/internal/application/issueticket"
	"github.com/devcldkai229/glitch/services/realtime/internal/auth"
	"github.com/devcldkai229/glitch/services/realtime/internal/domain/ticket"
	"github.com/devcldkai229/glitch/services/realtime/internal/hub"
	"github.com/devcldkai229/glitch/services/realtime/internal/ports"
	"github.com/devcldkai229/glitch/services/realtime/internal/protocol"
	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"
)

const (
	testIssuer = "https://auth.glitch.test"
	testClient = "test-client"
)

// memTickets is an in-memory ports.TicketStore with GETDEL semantics.
type memTickets struct {
	mu  sync.Mutex
	m   map[string]ticket.Ticket
	Err error
}

func (s *memTickets) Issue(_ context.Context, hash string, t ticket.Ticket, _ time.Duration) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.Err != nil {
		return s.Err
	}
	if s.m == nil {
		s.m = map[string]ticket.Ticket{}
	}
	s.m[hash] = t
	return nil
}

func (s *memTickets) Redeem(_ context.Context, hash string) (ticket.Ticket, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	t, ok := s.m[hash]
	if !ok {
		return ticket.Ticket{}, ports.ErrTicketNotFound
	}
	delete(s.m, hash)
	return t, nil
}

func signToken(t *testing.T, key *rsa.PrivateKey, sub, tokenUse string, exp time.Time) string {
	t.Helper()
	tok := jwt.NewWithClaims(jwt.SigningMethodRS256, jwt.MapClaims{
		"sub": sub, "iss": testIssuer, "token_use": tokenUse, "client_id": testClient,
		"exp": exp.Unix(), "iat": time.Now().Unix(),
	})
	s, err := tok.SignedString(key)
	if err != nil {
		t.Fatal(err)
	}
	return s
}

type wsEnv struct {
	srv     *httptest.Server
	hub     *hub.Hub
	authz   *communityclient.MemoryAuthz
	tickets *memTickets
	key     *rsa.PrivateKey
	userID  uuid.UUID
}

func newWSEnv(t *testing.T, opts ...func(*httpapi.Deps)) *wsEnv {
	t.Helper()
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	userID := uuid.Must(uuid.NewV7())
	users := &identityclient.MemoryResolver{Users: map[string]struct {
		ID     uuid.UUID
		Status string
	}{
		identityclient.Key(testIssuer, "alice"): {ID: userID, Status: "ACTIVE"},
		identityclient.Key(testIssuer, "gone"):  {ID: uuid.Must(uuid.NewV7()), Status: "DISABLED"},
	}}
	tickets := &memTickets{}
	authz := &communityclient.MemoryAuthz{Allowed: map[uuid.UUID]bool{}}
	h := hub.New(&fakePubSub{}, hub.Options{})
	deps := httpapi.Deps{
		Verifier:    &auth.StaticVerifier{Issuer: testIssuer, ClientID: testClient, PublicKey: &key.PublicKey},
		IssueTicket: &issueticket.Handler{Users: users, Tickets: tickets, TTL: 30 * time.Second, WSURL: "ws://test/ws"},
		Tickets:     tickets, Hub: h, Authz: authz,
		MaxFrame: 16 << 10, MaxSubs: 3, Heartbeat: 30 * time.Second, IdleTimeout: 5 * time.Second,
	}
	for _, o := range opts {
		o(&deps)
	}
	mux := httpapi.NewMux(deps)
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	return &wsEnv{srv: srv, hub: h, authz: authz, tickets: tickets, key: key, userID: userID}
}

func (e *wsEnv) issue(t *testing.T, bearer string) (*http.Response, map[string]string) {
	t.Helper()
	req, _ := http.NewRequest(http.MethodPost, e.srv.URL+"/v1/tickets", nil)
	if bearer != "" {
		req.Header.Set("Authorization", "Bearer "+bearer)
	}
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	out := map[string]string{}
	_ = json.NewDecoder(res.Body).Decode(&out)
	return res, out
}

func (e *wsEnv) ticket(t *testing.T) string {
	t.Helper()
	res, out := e.issue(t, signToken(t, e.key, "alice", "access", time.Now().Add(time.Hour)))
	if res.StatusCode != http.StatusOK || out["ticket"] == "" {
		t.Fatalf("issue=%d %v", res.StatusCode, out)
	}
	return out["ticket"]
}

func (e *wsEnv) dial(t *testing.T, tk string) (*websocket.Conn, *http.Response, error) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	url := "ws" + strings.TrimPrefix(e.srv.URL, "http") + "/ws?ticket=" + tk
	return websocket.Dial(ctx, url, nil)
}

type frame struct {
	Op  string          `json:"op"`
	D   json.RawMessage `json:"d"`
	Ref string          `json:"ref"`
}

func readFrame(t *testing.T, c *websocket.Conn) frame {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	_, data, err := c.Read(ctx)
	if err != nil {
		t.Fatalf("read: %v", err)
	}
	var f frame
	if err := json.Unmarshal(data, &f); err != nil {
		t.Fatalf("decode %s: %v", data, err)
	}
	return f
}

func writeFrame(t *testing.T, c *websocket.Conn, s string) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := c.Write(ctx, websocket.MessageText, []byte(s)); err != nil {
		t.Fatal(err)
	}
}

func TestTicketIssueAuthMatrix(t *testing.T) {
	t.Parallel()
	e := newWSEnv(t)
	cases := []struct {
		name   string
		bearer string
		want   int
	}{
		{"missing_token", "", http.StatusUnauthorized},
		{"id_token_rejected", signToken(t, e.key, "alice", "id", time.Now().Add(time.Hour)), http.StatusUnauthorized},
		{"expired", signToken(t, e.key, "alice", "access", time.Now().Add(-time.Minute)), http.StatusUnauthorized},
		{"inactive_account", signToken(t, e.key, "gone", "access", time.Now().Add(time.Hour)), http.StatusForbidden},
		{"unknown_account", signToken(t, e.key, "nobody", "access", time.Now().Add(time.Hour)), http.StatusForbidden},
		{"ok", signToken(t, e.key, "alice", "access", time.Now().Add(time.Hour)), http.StatusOK},
	}
	for _, tc := range cases {
		res, out := e.issue(t, tc.bearer)
		if res.StatusCode != tc.want {
			t.Fatalf("%s: code=%d body=%v", tc.name, res.StatusCode, out)
		}
		if tc.want == http.StatusOK {
			if ticket.Validate(out["ticket"]) != nil || out["ws_url"] != "ws://test/ws" || res.Header.Get("Cache-Control") != "no-store" {
				t.Fatalf("ok response: %v %v", out, res.Header)
			}
		}
	}
	t.Run("store_down_503", func(t *testing.T) {
		e.tickets.mu.Lock()
		e.tickets.Err = errors.New("redis down")
		e.tickets.mu.Unlock()
		defer func() { e.tickets.mu.Lock(); e.tickets.Err = nil; e.tickets.mu.Unlock() }()
		res, _ := e.issue(t, signToken(t, e.key, "alice", "access", time.Now().Add(time.Hour)))
		if res.StatusCode != http.StatusServiceUnavailable {
			t.Fatalf("code=%d", res.StatusCode)
		}
	})
	t.Run("forwarded_header_mismatch", func(t *testing.T) {
		req, _ := http.NewRequest(http.MethodPost, e.srv.URL+"/v1/tickets", nil)
		req.Header.Set("Authorization", "Bearer "+signToken(t, e.key, "alice", "access", time.Now().Add(time.Hour)))
		req.Header.Set("X-Glitch-Subject", "mallory")
		res, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		res.Body.Close()
		if res.StatusCode != http.StatusUnauthorized {
			t.Fatalf("code=%d", res.StatusCode)
		}
	})
}

func TestWSTicketIsSingleUseAndValidated(t *testing.T) {
	t.Parallel()
	e := newWSEnv(t)
	for name, tk := range map[string]string{"empty": "", "malformed": "abc", "unknown": strings.Repeat("A", 43)} {
		if _, res, err := e.dial(t, tk); err == nil || res == nil || res.StatusCode != http.StatusUnauthorized {
			t.Fatalf("%s: want 401, got res=%v err=%v", name, res, err)
		}
	}
	tk := e.ticket(t)
	conn, _, err := e.dial(t, tk)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.CloseNow()
	if f := readFrame(t, conn); f.Op != "hello" {
		t.Fatalf("first frame=%+v", f)
	}
	if _, res, err := e.dial(t, tk); err == nil || res.StatusCode != http.StatusUnauthorized {
		t.Fatalf("reused ticket must be 401, got %v", res)
	}
}

func TestWSSubscribeAndReceiveEvents(t *testing.T) {
	t.Parallel()
	e := newWSEnv(t)
	allowed, denied, extra := uuid.Must(uuid.NewV7()), uuid.Must(uuid.NewV7()), uuid.Must(uuid.NewV7())
	e.authz.Allowed[allowed] = true
	e.authz.Allowed[extra] = true

	conn, _, err := e.dial(t, e.ticket(t))
	if err != nil {
		t.Fatal(err)
	}
	defer conn.CloseNow()
	var hello struct {
		ConnID  string `json:"conn_id"`
		MaxSubs int    `json:"max_subs"`
	}
	if f := readFrame(t, conn); f.Op != "hello" || json.Unmarshal(f.D, &hello) != nil || hello.MaxSubs != 3 {
		t.Fatalf("hello=%+v", f)
	}

	writeFrame(t, conn, `{"op":"ping","ref":"p1"}`)
	if f := readFrame(t, conn); f.Op != "pong" || f.Ref != "p1" {
		t.Fatalf("pong=%+v", f)
	}

	writeFrame(t, conn, fmt.Sprintf(`{"op":"sub","ref":"s1","d":{"channel_ids":[%q,%q,%q]}}`, allowed, denied, allowed))
	f := readFrame(t, conn)
	var subOK struct {
		OK     []string `json:"ok"`
		Denied []string `json:"denied"`
	}
	if f.Op != "sub_ok" || f.Ref != "s1" || json.Unmarshal(f.D, &subOK) != nil ||
		len(subOK.OK) != 1 || subOK.OK[0] != allowed.String() || len(subOK.Denied) != 1 || subOK.Denied[0] != denied.String() {
		t.Fatalf("sub_ok=%+v %s", f, f.D)
	}

	// Already-subscribed channels do not hit Community again.
	calls := e.authz.Calls()
	writeFrame(t, conn, fmt.Sprintf(`{"op":"sub","ref":"s2","d":{"channel_ids":[%q]}}`, allowed))
	if f := readFrame(t, conn); f.Op != "sub_ok" || e.authz.Calls() != calls {
		t.Fatalf("resub=%+v calls=%d", f, e.authz.Calls())
	}

	e.hub.Dispatch(protocol.ChannelName(denied), relayEnvelope(t, "message.created", denied, 7))
	e.hub.Dispatch(protocol.ChannelName(allowed), relayEnvelope(t, "message.created", allowed, 8))
	f = readFrame(t, conn)
	var ev struct {
		Type      string `json:"type"`
		ChannelID string `json:"channel_id"`
		Seq       int64  `json:"seq"`
	}
	if f.Op != "ev" || json.Unmarshal(f.D, &ev) != nil || ev.ChannelID != allowed.String() || ev.Seq != 8 {
		t.Fatalf("ev=%+v %s (denied channel must never be delivered)", f, f.D)
	}

	t.Run("limits_and_errors", func(t *testing.T) {
		four := []string{}
		for i := 0; i < 4; i++ {
			four = append(four, fmt.Sprintf("%q", uuid.Must(uuid.NewV7())))
		}
		writeFrame(t, conn, `{"op":"sub","ref":"s3","d":{"channel_ids":[`+strings.Join(four, ",")+`]}}`)
		if f := readFrame(t, conn); f.Op != "error" || !strings.Contains(string(f.D), "too_many_subs") {
			t.Fatalf("too many=%+v %s", f, f.D)
		}
		writeFrame(t, conn, `{"op":"sub","ref":"s4","d":{"channel_ids":["nope"]}}`)
		if f := readFrame(t, conn); f.Op != "error" || !strings.Contains(string(f.D), "invalid_channel_id") {
			t.Fatalf("invalid=%+v", f)
		}
		writeFrame(t, conn, `{"op":"what"}`)
		if f := readFrame(t, conn); f.Op != "error" || !strings.Contains(string(f.D), "unknown_op") {
			t.Fatalf("unknown=%+v", f)
		}
		writeFrame(t, conn, `not json`)
		if f := readFrame(t, conn); f.Op != "error" || !strings.Contains(string(f.D), "bad_frame") {
			t.Fatalf("bad=%+v", f)
		}
	})

	t.Run("authz_down_fails_closed", func(t *testing.T) {
		e.authz.SetErr(ports.ErrUnavailable)
		defer e.authz.SetErr(nil)
		writeFrame(t, conn, fmt.Sprintf(`{"op":"sub","ref":"s5","d":{"channel_ids":[%q]}}`, extra))
		if f := readFrame(t, conn); f.Op != "error" || !strings.Contains(string(f.D), "authz_unavailable") {
			t.Fatalf("authz down=%+v", f)
		}
	})

	t.Run("unsub_stops_delivery_and_close_releases", func(t *testing.T) {
		writeFrame(t, conn, fmt.Sprintf(`{"op":"unsub","ref":"u1","d":{"channel_ids":[%q]}}`, allowed))
		if f := readFrame(t, conn); f.Op != "unsub_ok" {
			t.Fatalf("unsub=%+v", f)
		}
		if e.hub.ChannelCount() != 0 {
			t.Fatalf("channels=%d", e.hub.ChannelCount())
		}
		_ = conn.Close(websocket.StatusNormalClosure, "")
		deadline := time.Now().Add(3 * time.Second)
		for e.hub.ClientCount() != 0 && time.Now().Before(deadline) {
			time.Sleep(10 * time.Millisecond)
		}
		if e.hub.ClientCount() != 0 {
			t.Fatal("closed connection must unregister")
		}
	})
}

func TestWSClosesWhenTokenExpires(t *testing.T) {
	t.Parallel()
	e := newWSEnv(t)
	res, out := e.issue(t, signToken(t, e.key, "alice", "access", time.Now().Add(2*time.Second)))
	if res.StatusCode != http.StatusOK {
		t.Fatalf("issue=%d", res.StatusCode)
	}
	conn, _, err := e.dial(t, out["ticket"])
	if err != nil {
		t.Fatal(err)
	}
	defer conn.CloseNow()
	_ = readFrame(t, conn) // hello
	// A client that ignores reauth_required is closed with 4401 at expiry.
	if f := readFrame(t, conn); f.Op != protocol.OpReauthRequired {
		t.Fatalf("want reauth_required first, got %s", f.Op)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	_, _, err = conn.Read(ctx)
	if websocket.CloseStatus(err) != protocol.CloseTokenExpired {
		t.Fatalf("want close %d, got %v", protocol.CloseTokenExpired, err)
	}
}
