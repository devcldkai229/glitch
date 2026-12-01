package integration_test

import (
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"
	"github.com/redis/go-redis/v9"
)

func roleTicket(t *testing.T, bid, uid uuid.UUID, role string) string {
	t.Helper()
	tok, err := jwt.NewWithClaims(jwt.SigningMethodHS256, jwt.MapClaims{
		"typ": "ticket", "bid": bid.String(), "uid": uid.String(), "chat": true, "role": role, "exp": time.Now().Add(time.Minute).Unix(),
	}).SignedString(liveSecret)
	if err != nil {
		t.Fatal(err)
	}
	return tok
}

// TestLiveChatHistoryRepliesPins (GL-ADR-045): chat lines carry the author's
// stage role; a reply quotes the message as the lane keeps it (not the
// client's copy); a late joiner on another node gets the recent history and
// the pinned message in hello; only the stage pins and unpins; a forged role
// claim is dropped.
func TestLiveChatHistoryRepliesPins(t *testing.T) {
	url := startRedis(t)
	opt, _ := redis.ParseURL(url)
	rdb := redis.NewClient(opt)
	t.Cleanup(func() { _ = rdb.Close() })
	n1, n2 := liveNode(t, rdb, "n1"), liveNode(t, rdb, "n2")
	bid := uuid.Must(uuid.NewV7())
	host, fan := uuid.Must(uuid.NewV7()), uuid.Must(uuid.NewV7())

	h, _ := dialLive(t, n1, roleTicket(t, bid, host, "HOST"))
	f, _ := dialLive(t, n2, roleTicket(t, bid, fan, "SUPERADMIN"))
	if hello := f.waitFor("hello", nil, 3*time.Second); hello == nil || hello["role"] != "" {
		t.Fatalf("a forged role is dropped: %v", hello)
	}
	h.waitFor("hello", nil, 3*time.Second)

	f.send(map[string]any{"type": "chat", "text": "first question?", "nonce": "n1"})
	q := h.waitFor("chat", func(m map[string]any) bool { return m["text"] == "first question?" }, 3*time.Second)
	if q == nil || q["role"] != nil {
		t.Fatalf("viewer chat without role: %v", q)
	}
	qid := q["id"].(string)

	time.Sleep(1100 * time.Millisecond) // per-viewer rate limit
	h.send(map[string]any{"type": "chat", "text": "answer", "reply_to": qid})
	a := f.waitFor("chat", func(m map[string]any) bool { return m["text"] == "answer" }, 3*time.Second)
	if a == nil || a["role"] != "HOST" {
		t.Fatalf("host line carries the HOST badge: %v", a)
	}
	rep, _ := a["reply"].(map[string]any)
	if rep == nil || rep["id"] != qid || rep["text"] != "first question?" || rep["user_id"] != fan.String() {
		t.Fatalf("reply quotes the lane's copy: %v", a["reply"])
	}

	// Only the stage pins.
	f.send(map[string]any{"type": "pin", "id": qid})
	if e := f.waitFor("error", nil, 3*time.Second); e == nil || e["code"] != "not_allowed" {
		t.Fatalf("a viewer may not pin: %v", e)
	}
	h.send(map[string]any{"type": "pin", "id": uuid.Must(uuid.NewV7()).String()})
	if e := h.waitFor("error", nil, 3*time.Second); e == nil || e["code"] != "not_found" {
		t.Fatalf("pin of an unknown message: %v", e)
	}
	h.send(map[string]any{"type": "pin", "id": qid})
	p := f.waitFor("pinned", nil, 3*time.Second)
	msg, _ := p["message"].(map[string]any)
	if msg == nil || msg["text"] != "first question?" {
		t.Fatalf("pinned frame: %v", p)
	}

	// A late joiner on the other node: history (oldest first) and the pin.
	late, _ := dialLive(t, n1, roleTicket(t, bid, uuid.Must(uuid.NewV7()), ""))
	hello := late.waitFor("hello", nil, 3*time.Second)
	hist, _ := hello["history"].([]any)
	if len(hist) != 2 || hist[0].(map[string]any)["text"] != "first question?" || hist[1].(map[string]any)["text"] != "answer" {
		t.Fatalf("history in hello: %v", hello["history"])
	}
	if pm, _ := hello["pinned"].(map[string]any); pm == nil || pm["id"] != qid {
		t.Fatalf("pinned in hello: %v", hello["pinned"])
	}

	h.send(map[string]any{"type": "unpin"})
	if p := late.waitFor("pinned", nil, 3*time.Second); p == nil || p["message"] != nil {
		t.Fatalf("unpin frame: %v", p)
	}
	again, _ := dialLive(t, n2, roleTicket(t, bid, uuid.Must(uuid.NewV7()), ""))
	if hello := again.waitFor("hello", nil, 3*time.Second); hello["pinned"] != nil {
		t.Fatalf("no pin after unpin: %v", hello["pinned"])
	}
}
