package integration_test

import (
	"context"
	"encoding/json"
	"fmt"
	"github.com/devcldkai229/glitch/libs/go/platform/testenv"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/coder/websocket"
	httpapi "github.com/devcldkai229/glitch/services/realtime/internal/adapters/inbound/http"
	"github.com/devcldkai229/glitch/services/realtime/internal/adapters/outbound/communityclient"
	"github.com/devcldkai229/glitch/services/realtime/internal/adapters/outbound/redisx"
	"github.com/devcldkai229/glitch/services/realtime/internal/domain/ticket"
	"github.com/devcldkai229/glitch/services/realtime/internal/hub"
	"github.com/google/uuid"
	"github.com/redis/go-redis/v9"
	"github.com/testcontainers/testcontainers-go"
	"github.com/testcontainers/testcontainers-go/wait"
)

func startRedis(t *testing.T) string {
	t.Helper()
	ctx := context.Background()
	c, err := testcontainers.GenericContainer(ctx, testcontainers.GenericContainerRequest{
		ContainerRequest: testcontainers.ContainerRequest{
			Image:        "redis:7.4.2-alpine",
			ExposedPorts: []string{"6379/tcp"},
			WaitingFor:   wait.ForLog("Ready to accept connections").WithStartupTimeout(60 * time.Second),
		},
		Started: true,
	})
	if err != nil {
		testenv.Unavailable(t, "docker", err)
	}
	t.Cleanup(func() { _ = c.Terminate(context.Background()) })
	host, err := c.Host(ctx)
	if err != nil {
		t.Fatal(err)
	}
	port, err := c.MappedPort(ctx, "6379")
	if err != nil {
		t.Fatal(err)
	}
	return fmt.Sprintf("redis://%s:%s/0", host, port.Port())
}

type node struct {
	srv     *httptest.Server
	hub     *hub.Hub
	tickets *redisx.TicketStore
}

// startNode is one Realtime node: its own Redis subscribe connection, hub, and HTTP server.
func startNode(t *testing.T, ctx context.Context, url string, authz *communityclient.MemoryAuthz) node {
	t.Helper()
	rdb, err := redisx.Open(ctx, url)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = rdb.Close() })
	ps := redisx.NewPubSub(ctx, rdb)
	t.Cleanup(func() { _ = ps.Close() })
	h := hub.New(ps, hub.Options{})
	go ps.Run(ctx, h)
	tickets := &redisx.TicketStore{Client: rdb}
	srv := httptest.NewServer(httpapi.NewMux(httpapi.Deps{
		Tickets: tickets, Hub: h, Authz: authz,
		MaxFrame: 16 << 10, MaxSubs: 100, Heartbeat: 30 * time.Second, IdleTimeout: 75 * time.Second,
	}))
	t.Cleanup(srv.Close)
	return node{srv: srv, hub: h, tickets: tickets}
}

func connect(t *testing.T, ctx context.Context, n node, userID uuid.UUID) *websocket.Conn {
	t.Helper()
	raw, hash, err := ticket.New()
	if err != nil {
		t.Fatal(err)
	}
	if err := n.tickets.Issue(ctx, hash, ticket.Ticket{UserID: userID, TokenExp: time.Now().Add(time.Hour)}, 30*time.Second); err != nil {
		t.Fatal(err)
	}
	conn, _, err := websocket.Dial(ctx, "ws"+strings.TrimPrefix(n.srv.URL, "http")+"/ws?ticket="+raw, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { conn.CloseNow() })
	return conn
}

func expectOp(t *testing.T, conn *websocket.Conn, op string) json.RawMessage {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	_, data, err := conn.Read(ctx)
	if err != nil {
		t.Fatalf("read (want %s): %v", op, err)
	}
	var f struct {
		Op string          `json:"op"`
		D  json.RawMessage `json:"d"`
	}
	if err := json.Unmarshal(data, &f); err != nil || f.Op != op {
		t.Fatalf("want op %s, got %s", op, data)
	}
	return f.D
}

// TestTwoNodesFanOutFromRelayEnvelope is the realtime-api-plan §8 DoD: client A on
// node 1 and client B on node 2 both receive the event the Messaging relay publishes.
func TestTwoNodesFanOutFromRelayEnvelope(t *testing.T) {
	url := startRedis(t)
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)

	channelID := uuid.Must(uuid.NewV7())
	authz := &communityclient.MemoryAuthz{Allowed: map[uuid.UUID]bool{channelID: true}}
	n1, n2 := startNode(t, ctx, url, authz), startNode(t, ctx, url, authz)

	var conns []*websocket.Conn
	for _, n := range []node{n1, n2} {
		conn := connect(t, ctx, n, uuid.Must(uuid.NewV7()))
		expectOp(t, conn, "hello")
		wctx, wcancel := context.WithTimeout(ctx, 5*time.Second)
		if err := conn.Write(wctx, websocket.MessageText, []byte(fmt.Sprintf(`{"op":"sub","d":{"channel_ids":[%q]}}`, channelID))); err != nil {
			t.Fatal(err)
		}
		wcancel()
		expectOp(t, conn, "sub_ok")
		conns = append(conns, conn)
	}

	pub, err := redisx.Open(ctx, url)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = pub.Close() })
	// Same bytes as services/messaging/internal/relay.RedisPublisher (json.Marshal(Envelope)).
	env, _ := json.Marshal(map[string]any{
		"event_id": uuid.Must(uuid.NewV7()).String(), "event_type": "message.created", "schema_version": 1,
		"aggregate_type": "message", "aggregate_id": uuid.Must(uuid.NewV7()).String(),
		"channel_id": channelID.String(), "occurred_at": time.Now().UTC().Format(time.RFC3339Nano),
		"payload": map[string]any{"id": uuid.Must(uuid.NewV7()).String(), "channel_id": channelID.String(), "seq": 17, "body": "hello"},
	})
	// SUBSCRIBE confirmations are asynchronous: publish until both nodes have a receiver.
	deadline := time.Now().Add(5 * time.Second)
	for {
		n, err := pub.Publish(ctx, "rt:ch:"+channelID.String(), env).Result()
		if err != nil {
			t.Fatal(err)
		}
		if n >= 2 {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("only %d Redis subscribers after 5s", n)
		}
		time.Sleep(50 * time.Millisecond)
	}

	for i, conn := range conns {
		var ev struct {
			Type      string `json:"type"`
			ChannelID string `json:"channel_id"`
			Seq       int64  `json:"seq"`
		}
		d := expectOp(t, conn, "ev")
		for {
			if err := json.Unmarshal(d, &ev); err != nil {
				t.Fatal(err)
			}
			if ev.Seq == 17 {
				break
			}
			d = expectOp(t, conn, "ev")
		}
		if ev.Type != "message.created" || ev.ChannelID != channelID.String() {
			t.Fatalf("node %d ev=%s", i+1, d)
		}
	}
}

// TestBrokerReconnectSendsResync: when the node's subscribe connection drops,
// events published meanwhile are lost, so every subscribed channel gets `resync`
// (client backfills with after_seq) and delivery resumes after go-redis re-subscribes.
func TestBrokerReconnectSendsResync(t *testing.T) {
	url := startRedis(t)
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	channelID := uuid.Must(uuid.NewV7())
	authz := &communityclient.MemoryAuthz{Allowed: map[uuid.UUID]bool{channelID: true}}
	n := startNode(t, ctx, url, authz)
	conn := connect(t, ctx, n, uuid.Must(uuid.NewV7()))
	expectOp(t, conn, "hello")
	if err := conn.Write(ctx, websocket.MessageText, []byte(fmt.Sprintf(`{"op":"sub","d":{"channel_ids":[%q]}}`, channelID))); err != nil {
		t.Fatal(err)
	}
	expectOp(t, conn, "sub_ok")

	admin, err := redisx.Open(ctx, url)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = admin.Close() })
	if err := admin.Do(ctx, "CLIENT", "KILL", "TYPE", "pubsub").Err(); err != nil {
		t.Fatal(err)
	}

	d := expectOp(t, conn, "resync")
	var rs struct {
		ChannelID string `json:"channel_id"`
	}
	if err := json.Unmarshal(d, &rs); err != nil || rs.ChannelID != channelID.String() {
		t.Fatalf("resync=%s", d)
	}
	// The per-user stream lost events too: the client refetches read states.
	if d := expectOp(t, conn, "resync"); !strings.Contains(string(d), `"scope":"user"`) {
		t.Fatalf("user resync=%s", d)
	}

	// After re-subscribe, events flow again.
	env, _ := json.Marshal(map[string]any{
		"event_id": uuid.Must(uuid.NewV7()).String(), "event_type": "message.created",
		"channel_id": channelID.String(), "payload": map[string]any{"seq": 99},
	})
	deadline := time.Now().Add(10 * time.Second)
	for {
		if got, _ := admin.Publish(ctx, "rt:ch:"+channelID.String(), env).Result(); got >= 1 {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("node did not re-subscribe within 10s")
		}
		time.Sleep(100 * time.Millisecond)
	}
	expectOp(t, conn, "ev")
}

func TestTicketStoreSingleUseAndTTL(t *testing.T) {
	url := startRedis(t)
	ctx := context.Background()
	rdb, err := redisx.Open(ctx, url)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = rdb.Close() })
	store := &redisx.TicketStore{Client: rdb}
	_, hash, _ := ticket.New()
	if err := store.Issue(ctx, hash, ticket.Ticket{UserID: uuid.Must(uuid.NewV7()), TokenExp: time.Now().Add(time.Hour)}, 30*time.Second); err != nil {
		t.Fatal(err)
	}
	if ttl := rdb.TTL(ctx, "rt:ticket:"+hash).Val(); ttl <= 0 || ttl > 30*time.Second {
		t.Fatalf("ttl=%v", ttl)
	}
	if _, err := store.Redeem(ctx, hash); err != nil {
		t.Fatal(err)
	}
	if _, err := store.Redeem(ctx, hash); err == nil {
		t.Fatal("second redeem must fail (GETDEL)")
	}
	if err := rdb.Get(ctx, "rt:ticket:"+hash).Err(); err != redis.Nil {
		t.Fatalf("key must be gone, got %v", err)
	}
}

// TestUserStreamReachesEveryDeviceAcrossNodes: read_cursor.advanced is published on
// rt:user:{id} by the relay; both devices of that user (on different nodes) get it
// without any sub, and another user's connection does not.
func TestUserStreamReachesEveryDeviceAcrossNodes(t *testing.T) {
	url := startRedis(t)
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	authz := &communityclient.MemoryAuthz{Allowed: map[uuid.UUID]bool{}}
	n1, n2 := startNode(t, ctx, url, authz), startNode(t, ctx, url, authz)

	me, stranger := uuid.Must(uuid.NewV7()), uuid.Must(uuid.NewV7())
	laptop, phone := connect(t, ctx, n1, me), connect(t, ctx, n2, me)
	other := connect(t, ctx, n1, stranger)
	for _, c := range []*websocket.Conn{laptop, phone, other} {
		expectOp(t, c, "hello")
	}

	pub, err := redisx.Open(ctx, url)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = pub.Close() })
	channelID := uuid.Must(uuid.NewV7())
	env, _ := json.Marshal(map[string]any{
		"event_id": uuid.Must(uuid.NewV7()).String(), "event_type": "read_cursor.advanced", "schema_version": 1,
		"aggregate_type": "read_cursor", "aggregate_id": me.String(), "channel_id": channelID.String(),
		"occurred_at": time.Now().UTC().Format(time.RFC3339Nano),
		"payload":     map[string]any{"user_id": me.String(), "channel_id": channelID.String(), "last_read_seq": 41},
	})
	deadline := time.Now().Add(5 * time.Second)
	for {
		n, err := pub.Publish(ctx, "rt:user:"+me.String(), env).Result()
		if err != nil {
			t.Fatal(err)
		}
		if n >= 2 {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("only %d user-stream subscribers after 5s", n)
		}
		time.Sleep(50 * time.Millisecond)
	}
	for i, c := range []*websocket.Conn{laptop, phone} {
		var ev struct {
			Type    string `json:"type"`
			Payload struct {
				LastReadSeq int64 `json:"last_read_seq"`
			} `json:"payload"`
		}
		d := expectOp(t, c, "ev")
		if err := json.Unmarshal(d, &ev); err != nil || ev.Type != "read_cursor.advanced" || ev.Payload.LastReadSeq != 41 {
			t.Fatalf("device %d ev=%s err=%v", i+1, d, err)
		}
	}
	rctx, rcancel := context.WithTimeout(ctx, 300*time.Millisecond)
	defer rcancel()
	if _, data, err := other.Read(rctx); err == nil {
		t.Fatalf("another user's event leaked: %s", data)
	}
}
