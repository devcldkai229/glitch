package integration_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/coder/websocket"
	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"
	"github.com/redis/go-redis/v9"

	"github.com/devcldkai229/glitch/services/realtime/internal/live"
)

var liveSecret = []byte("0123456789abcdef0123456789abcdef-live")

func liveTicket(t *testing.T, bid, uid uuid.UUID, chat bool, slow int, typ string, ttl time.Duration) string {
	t.Helper()
	tok, err := jwt.NewWithClaims(jwt.SigningMethodHS256, jwt.MapClaims{
		"typ": typ, "bid": bid.String(), "uid": uid.String(), "chat": chat, "slow": slow, "exp": time.Now().Add(ttl).Unix(),
	}).SignedString(liveSecret)
	if err != nil {
		t.Fatal(err)
	}
	return tok
}

func liveNode(t *testing.T, rdb *redis.Client, name string) *httptest.Server {
	lane := live.New(rdb, name, liveSecret)
	gctx, stop := context.WithCancel(context.Background())
	t.Cleanup(stop)
	go lane.RunGlobal(gctx)
	go lane.RunBoard(gctx)
	mux := http.NewServeMux()
	mux.HandleFunc("GET /live/board", func(w http.ResponseWriter, r *http.Request) {
		conn, err := websocket.Accept(w, r, &websocket.AcceptOptions{InsecureSkipVerify: true})
		if err != nil {
			return
		}
		lane.ServeBoard(r.Context(), conn)
	})
	mux.HandleFunc("GET /live/ws", func(w http.ResponseWriter, r *http.Request) {
		tk, err := live.Verify(liveSecret, r.URL.Query().Get("ticket"), time.Now())
		if err != nil {
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return
		}
		conn, err := websocket.Accept(w, r, &websocket.AcceptOptions{InsecureSkipVerify: true})
		if err != nil {
			return
		}
		lane.Serve(r.Context(), conn, tk)
	})
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	return srv
}

type liveClient struct {
	t       *testing.T
	conn    *websocket.Conn
	pending []map[string]any // frames unpacked from a batch, not read yet
}

func dialLive(t *testing.T, srv *httptest.Server, ticket string) (*liveClient, int) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	conn, resp, err := websocket.Dial(ctx, "ws"+strings.TrimPrefix(srv.URL, "http")+"/live/ws?ticket="+ticket, nil)
	if err != nil {
		if resp != nil {
			return nil, resp.StatusCode
		}
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = conn.CloseNow() })
	return &liveClient{t: t, conn: conn}, 101
}

func (c *liveClient) send(v any) {
	raw, _ := json.Marshal(v)
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	if err := c.conn.Write(ctx, websocket.MessageText, raw); err != nil {
		c.t.Fatal(err)
	}
}

// waitFor reads frames until one of type typ matches pred (or the timeout).
func (c *liveClient) waitFor(typ string, pred func(map[string]any) bool, within time.Duration) map[string]any {
	ctx, cancel := context.WithTimeout(context.Background(), within)
	defer cancel()
	for {
		var f map[string]any
		if len(c.pending) > 0 {
			f, c.pending = c.pending[0], c.pending[1:]
		} else {
			_, raw, err := c.conn.Read(ctx)
			if err != nil {
				return nil
			}
			_ = json.Unmarshal(raw, &f)
			// A busy room coalesces frames: {"type":"batch","frames":[…]}.
			if f["type"] == "batch" {
				var b struct {
					Frames []map[string]any `json:"frames"`
				}
				_ = json.Unmarshal(raw, &b)
				c.pending = append(c.pending, b.Frames...)
				continue
			}
		}
		if f["type"] == typ && (pred == nil || pred(f)) {
			return f
		}
	}
}

// TestLiveLane: tickets gate the socket; chat crosses nodes through
// redis-live; the per-viewer rate limit, ban frames and slow mode hold;
// reactions arrive folded into buckets; viewers are counted across nodes;
// an ended frame closes everyone.
func TestLiveLane(t *testing.T) {
	url := startRedis(t)
	opt, _ := redis.ParseURL(url)
	rdb := redis.NewClient(opt)
	t.Cleanup(func() { _ = rdb.Close() })
	n1, n2 := liveNode(t, rdb, "n1"), liveNode(t, rdb, "n2")
	bid := uuid.Must(uuid.NewV7())
	alice, bob, muted := uuid.Must(uuid.NewV7()), uuid.Must(uuid.NewV7()), uuid.Must(uuid.NewV7())

	if _, code := dialLive(t, n1, liveTicket(t, bid, alice, true, 0, "play", time.Minute)); code != http.StatusUnauthorized {
		t.Fatalf("a playback grant is not a ticket: %d", code)
	}
	if _, code := dialLive(t, n1, liveTicket(t, bid, alice, true, 0, "ticket", -time.Second)); code != http.StatusUnauthorized {
		t.Fatalf("expired ticket: %d", code)
	}

	a, _ := dialLive(t, n1, liveTicket(t, bid, alice, true, 0, "ticket", time.Minute))
	b, _ := dialLive(t, n2, liveTicket(t, bid, bob, true, 0, "ticket", time.Minute))
	m, _ := dialLive(t, n2, liveTicket(t, bid, muted, false, 0, "ticket", time.Minute))
	for _, c := range []*liveClient{a, b, m} {
		if c.waitFor("hello", nil, 3*time.Second) == nil {
			t.Fatal("hello")
		}
	}

	a.send(map[string]any{"type": "chat", "text": "hi from n1", "nonce": "1"})
	if f := b.waitFor("chat", func(f map[string]any) bool { return f["text"] == "hi from n1" }, 3*time.Second); f == nil || f["user_id"] != alice.String() {
		t.Fatal("chat must cross nodes with the sender's id")
	}
	a.send(map[string]any{"type": "chat", "text": "too fast"})
	if a.waitFor("error", func(f map[string]any) bool { return f["code"] == "rate_limited" }, 2*time.Second) == nil {
		t.Fatal("second message within a second is rate limited")
	}
	m.send(map[string]any{"type": "chat", "text": "no"})
	if m.waitFor("error", func(f map[string]any) bool { return f["code"] == "chat_not_allowed" }, 2*time.Second) == nil {
		t.Fatal("a ticket without chat cannot chat")
	}

	for i := 0; i < 20; i++ {
		b.send(map[string]any{"type": "react", "key": "fire"})
	}
	b.send(map[string]any{"type": "react", "key": "<script>"})
	total := 0.0
	deadline := time.Now().Add(3 * time.Second)
	for total < 20 && time.Now().Before(deadline) {
		f := a.waitFor("reactions", nil, time.Second)
		if f == nil {
			continue
		}
		counts := f["counts"].(map[string]any)
		if _, bad := counts["<script>"]; bad {
			t.Fatal("unknown reaction keys are dropped")
		}
		if v, ok := counts["fire"].(float64); ok {
			total += v
		}
	}
	if total != 20 {
		t.Fatalf("reactions folded into buckets must keep the count: %v", total)
	}

	if f := a.waitFor("viewers", func(f map[string]any) bool { return f["n"].(float64) == 3 }, 7*time.Second); f == nil {
		t.Fatal("viewers counted across both nodes")
	}

	ban, _ := json.Marshal(map[string]any{"type": "moderation", "action": "BAN_CHAT", "user_id": bob})
	rdb.Publish(context.Background(), "rt:live:"+bid.String(), ban)
	time.Sleep(300 * time.Millisecond)
	b.send(map[string]any{"type": "chat", "text": "banned?"})
	if b.waitFor("error", func(f map[string]any) bool { return f["code"] == "chat_not_allowed" }, 2*time.Second) == nil {
		t.Fatal("a ban frame stops chat at once")
	}

	// Gift frames (Commerce relay, at-least-once): delivered unsampled, once.
	gid := uuid.Must(uuid.NewV7())
	gift, _ := json.Marshal(map[string]any{"type": "gift", "gift_send_id": gid, "sku": "firework", "quantity": 3})
	rdb.Publish(context.Background(), "rt:live:"+bid.String(), gift)
	rdb.Publish(context.Background(), "rt:live:"+bid.String(), gift)
	isGift := func(f map[string]any) bool { return f["gift_send_id"] == gid.String() }
	if f := b.waitFor("gift", isGift, 2*time.Second); f == nil || f["quantity"].(float64) != 3 {
		t.Fatal("gift frame delivered to every viewer")
	}
	if a.waitFor("gift", isGift, 2*time.Second) == nil {
		t.Fatal("gift frame delivered on the other node")
	}
	if b.waitFor("gift", isGift, 700*time.Millisecond) != nil {
		t.Fatal("a re-published gift is delivered once")
	}

	ended, _ := json.Marshal(map[string]any{"type": "ended", "reason": "HOST_ENDED"})
	rdb.Publish(context.Background(), "rt:live:"+bid.String(), ended)
	if a.waitFor("ended", nil, 2*time.Second) == nil {
		t.Fatal("ended frame delivered")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	closed := false
	for !closed {
		if _, _, err := a.conn.Read(ctx); err != nil {
			closed = ctx.Err() == nil // closed by the server, not by our timeout
			break
		}
	}
	if !closed {
		t.Fatal("the socket closes after the broadcast ends")
	}
}

// TestLiveGlobal: a frame on rt:live:global (a LEGENDARY gift) reaches the
// viewers of every room on every node, once even when relayed twice.
func TestLiveGlobal(t *testing.T) {
	url := startRedis(t)
	opt, _ := redis.ParseURL(url)
	rdb := redis.NewClient(opt)
	t.Cleanup(func() { _ = rdb.Close() })
	n1, n2 := liveNode(t, rdb, "g1"), liveNode(t, rdb, "g2")
	roomA, roomB := uuid.Must(uuid.NewV7()), uuid.Must(uuid.NewV7())
	a, _ := dialLive(t, n1, liveTicket(t, roomA, uuid.Must(uuid.NewV7()), true, 0, "ticket", time.Minute))
	b, _ := dialLive(t, n2, liveTicket(t, roomB, uuid.Must(uuid.NewV7()), true, 0, "ticket", time.Minute))
	a.waitFor("hello", nil, 2*time.Second)
	b.waitFor("hello", nil, 2*time.Second)
	time.Sleep(300 * time.Millisecond) // both nodes subscribed
	gid := uuid.Must(uuid.NewV7())
	frame, _ := json.Marshal(map[string]any{"type": "legendary", "gift_send_id": gid, "broadcast_id": roomA, "gift": map[string]string{"en": "Phoenix"}})
	rdb.Publish(context.Background(), live.GlobalChannel, frame)
	isIt := func(f map[string]any) bool { return f["gift_send_id"] == gid.String() }
	if a.waitFor("legendary", isIt, 3*time.Second) == nil {
		t.Fatal("the giving room's viewer sees the banner")
	}
	if b.waitFor("legendary", isIt, 3*time.Second) == nil {
		t.Fatal("a viewer of another room on another node sees it too")
	}
	rdb.Publish(context.Background(), live.GlobalChannel, frame)
	if a.waitFor("legendary", isIt, 800*time.Millisecond) != nil {
		t.Fatal("a re-published gift is announced once")
	}
}

// TestLiveBoard (GL-ADR-055): a leaderboard hint published once reaches the
// board sockets of every node; a burst of hints is coalesced into one per
// second; the frame carries no data.
func TestLiveBoard(t *testing.T) {
	url := startRedis(t)
	opt, _ := redis.ParseURL(url)
	rdb := redis.NewClient(opt)
	t.Cleanup(func() { _ = rdb.Close() })
	n1, n2 := liveNode(t, rdb, "b1"), liveNode(t, rdb, "b2")
	dial := func(srv *httptest.Server) *liveClient {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		conn, _, err := websocket.Dial(ctx, "ws"+strings.TrimPrefix(srv.URL, "http")+"/live/board", nil)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = conn.CloseNow() })
		return &liveClient{t: t, conn: conn}
	}
	a, b := dial(n1), dial(n2)
	if a.waitFor("hello", nil, 2*time.Second) == nil || b.waitFor("hello", nil, 2*time.Second) == nil {
		t.Fatal("board hello")
	}
	time.Sleep(300 * time.Millisecond) // both nodes subscribed
	for i := 0; i < 20; i++ {
		rdb.Publish(context.Background(), live.BoardChannel, `{"type":"board"}`)
	}
	f := a.waitFor("board", nil, 3*time.Second)
	if f == nil || b.waitFor("board", nil, 3*time.Second) == nil {
		t.Fatal("both nodes' watchers get the hint")
	}
	if len(f) != 1 {
		t.Fatalf("the hint carries no data: %v", f)
	}
	if a.waitFor("board", nil, 1500*time.Millisecond) != nil {
		t.Fatal("a burst of 20 changes is one hint")
	}
}
