// Package live is the Realtime live lane (GL-ADR-041): one WebSocket per
// viewer of a GLITCH Live broadcast, admitted by a Broadcast Control ticket,
// fanned out over its own Redis (redis-live, rt:live:{broadcast}). Chat is
// rate limited (slow mode from the ticket and live updates), reactions are
// folded into 250 ms buckets per node, viewers are counted per node with a
// TTL (no roster). Financial frames (gift receipts) are never sampled.
package live

import (
	"context"
	"encoding/json"
	"errors"
	"log"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/coder/websocket"
	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"
	"github.com/redis/go-redis/v9"
)

// Limits of the lane.
const (
	MaxChat       = 300
	ChatEvery     = time.Second // baseline: one message per second per viewer
	ReactBucket   = 250 * time.Millisecond
	ViewerTTL     = 15 * time.Second
	ViewerEvery   = 5 * time.Second
	SendQueue     = 256
	MaxReactKinds = 8
	maxFrameBytes = 4 << 10
	writeTimeout  = 5 * time.Second
	// A busy room (BusyRoom viewers or more) collects its frames for
	// BatchLinger and sends them as one shared "batch" message: one socket
	// write per viewer per flush instead of one per frame (the write syscall
	// is what a big room spends its CPU on).
	BusyRoom       = 200
	BatchLinger    = 100 * time.Millisecond
	MaxBatch       = 64
	allowedReacts  = "like,fire,laugh,wow,clap,heart"
	ticketTyp      = "ticket"
	channelPrefix  = "rt:live:"
	viewersPrefix  = ":viewers:"
	closeEnded     = websocket.StatusCode(4000)
	closeBadTicket = websocket.StatusCode(4001)
)

// Ticket is a verified Broadcast Control ticket.
type Ticket struct {
	Broadcast uuid.UUID
	User      uuid.UUID
	CanChat   bool
	Slow      int
}

type claims struct {
	Typ       string `json:"typ"`
	Broadcast string `json:"bid"`
	User      string `json:"uid"`
	CanChat   bool   `json:"chat"`
	Slow      int    `json:"slow"`
	jwt.RegisteredClaims
}

// Verify checks an HS256 ticket signed with the shared LIVE_GRANT_SECRET.
func Verify(secret []byte, tok string, now time.Time) (Ticket, error) {
	var c claims
	if len(secret) < 32 {
		return Ticket{}, errors.New("live: no secret")
	}
	_, err := jwt.ParseWithClaims(tok, &c, func(*jwt.Token) (any, error) { return secret, nil },
		jwt.WithValidMethods([]string{"HS256"}), jwt.WithExpirationRequired(), jwt.WithTimeFunc(func() time.Time { return now }))
	if err != nil || c.Typ != ticketTyp {
		return Ticket{}, errors.New("live: bad ticket")
	}
	b, err1 := uuid.Parse(c.Broadcast)
	u, err2 := uuid.Parse(c.User)
	if err1 != nil || err2 != nil {
		return Ticket{}, errors.New("live: bad ticket ids")
	}
	return Ticket{Broadcast: b, User: u, CanChat: c.CanChat, Slow: c.Slow}, nil
}

// Lane is one node's live lane.
type Lane struct {
	Redis  *redis.Client
	Node   string
	Secret []byte

	mu    sync.Mutex
	rooms map[uuid.UUID]*room
}

// GlobalChannel carries platform-wide frames (a LEGENDARY gift announced on
// every live). Each node subscribes once and hands the frame to all its rooms.
const GlobalChannel = "rt:live:global"

// Global frames per node: at most 2 per second (burst 10); more are dropped
// so a gift spree never floods every room.
const (
	globalEvery = 500 * time.Millisecond
	globalBurst = 10
)

// RunGlobal relays the global channel to every local room until ctx ends.
func (l *Lane) RunGlobal(ctx context.Context) {
	sub := l.Redis.Subscribe(ctx, GlobalChannel)
	defer func() { _ = sub.Close() }()
	seen := map[uuid.UUID]struct{}{}
	var ring []uuid.UUID
	tokens, last := float64(globalBurst), time.Now()
	for {
		select {
		case <-ctx.Done():
			return
		case m, ok := <-sub.Channel():
			if !ok {
				return
			}
			var f struct {
				GiftSendID uuid.UUID `json:"gift_send_id"`
			}
			raw := []byte(m.Payload)
			if json.Unmarshal(raw, &f) != nil {
				continue
			}
			if f.GiftSendID != uuid.Nil { // at-least-once relay: each gift once
				if _, dup := seen[f.GiftSendID]; dup {
					continue
				}
				seen[f.GiftSendID] = struct{}{}
				ring = append(ring, f.GiftSendID)
				if len(ring) > giftMemory {
					delete(seen, ring[0])
					ring = ring[1:]
				}
			}
			now := time.Now()
			tokens = min(float64(globalBurst), tokens+now.Sub(last).Seconds()/globalEvery.Seconds())
			last = now
			if tokens < 1 {
				continue
			}
			tokens--
			l.mu.Lock()
			rooms := make([]*room, 0, len(l.rooms))
			for _, r := range l.rooms {
				rooms = append(rooms, r)
			}
			l.mu.Unlock()
			for _, r := range rooms {
				r.fanout(raw)
			}
		}
	}
}

// New builds a lane.
func New(rdb *redis.Client, node string, secret []byte) *Lane {
	return &Lane{Redis: rdb, Node: node, Secret: secret, rooms: map[uuid.UUID]*room{}}
}

type viewer struct {
	user     uuid.UUID
	canChat  bool
	slow     time.Duration
	lastChat time.Time
	send     chan []byte
	done     chan struct{}
	once     sync.Once
}

func (v *viewer) kill() { v.once.Do(func() { close(v.done) }) }

// push queues a frame; a full queue means a slow consumer, which is dropped.
func (v *viewer) push(frame []byte) {
	select {
	case v.send <- frame:
	default:
		v.kill()
	}
}

type room struct {
	id      uuid.UUID
	lane    *Lane
	mu      sync.Mutex
	viewers map[*viewer]struct{}
	reacts  map[string]int
	banned  map[uuid.UUID]time.Time
	slow    time.Duration
	cancel  context.CancelFunc
	// gifts remembers recent gift_send_ids: the Commerce relay is
	// at-least-once, a viewer must see each gift once.
	gifts    map[uuid.UUID]struct{}
	giftRing []uuid.UUID
	// pending holds a busy room's frames until the next flush: one shared
	// batch per BatchLinger for every viewer instead of one write per frame.
	pending [][]byte
}

// giftMemory bounds the per-room duplicate filter.
const giftMemory = 512

// seenGift records id and reports whether it was already delivered.
func (r *room) seenGift(id uuid.UUID) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	if _, ok := r.gifts[id]; ok {
		return true
	}
	if r.gifts == nil {
		r.gifts = make(map[uuid.UUID]struct{}, giftMemory)
	}
	if len(r.giftRing) >= giftMemory {
		delete(r.gifts, r.giftRing[0])
		r.giftRing = r.giftRing[1:]
	}
	r.gifts[id] = struct{}{}
	r.giftRing = append(r.giftRing, id)
	return false
}

func channel(id uuid.UUID) string { return channelPrefix + id.String() }

// join attaches a viewer, opening the room (Redis subscription + timers) on first use.
func (l *Lane) join(id uuid.UUID, v *viewer) *room {
	l.mu.Lock()
	defer l.mu.Unlock()
	r := l.rooms[id]
	if r == nil {
		ctx, cancel := context.WithCancel(context.Background())
		r = &room{id: id, lane: l, viewers: map[*viewer]struct{}{}, reacts: map[string]int{}, banned: map[uuid.UUID]time.Time{},
			slow: v.slow, cancel: cancel}
		l.rooms[id] = r
		go r.run(ctx)
	}
	r.mu.Lock()
	r.viewers[v] = struct{}{}
	r.mu.Unlock()
	return r
}

func (l *Lane) leave(r *room, v *viewer) {
	l.mu.Lock()
	defer l.mu.Unlock()
	r.mu.Lock()
	delete(r.viewers, v)
	empty := len(r.viewers) == 0
	r.mu.Unlock()
	if empty {
		r.cancel()
		delete(l.rooms, r.id)
		_ = l.Redis.Del(context.Background(), channel(r.id)+viewersPrefix+l.Node).Err()
	}
}

func (r *room) count() int {
	r.mu.Lock()
	defer r.mu.Unlock()
	return len(r.viewers)
}

// fanout delivers a frame to every local viewer; a full queue drops that
// viewer (slow consumer), never the room. A busy room queues the frame for
// the next shared batch (flush).
func (r *room) fanout(frame []byte) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if len(r.viewers) >= BusyRoom {
		r.pending = append(r.pending, frame)
		if len(r.pending) >= MaxBatch {
			r.flushLocked()
		}
		return
	}
	r.sendLocked(frame)
}

// flush sends the pending frames as one message shared by every viewer.
func (r *room) flush() {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.flushLocked()
}

func (r *room) flushLocked() {
	switch len(r.pending) {
	case 0:
		return
	case 1:
		r.sendLocked(r.pending[0])
	default:
		r.sendLocked(joinBatch(r.pending))
	}
	r.pending = nil
}

func (r *room) sendLocked(frame []byte) {
	for v := range r.viewers {
		select {
		case v.send <- frame:
		default:
			v.kill()
		}
	}
}

// run: Redis subscription → local fanout; reaction buckets; viewer counter.
func (r *room) run(ctx context.Context) {
	sub := r.lane.Redis.Subscribe(ctx, channel(r.id))
	defer func() { _ = sub.Close() }()
	msgs := sub.Channel()
	react := time.NewTicker(ReactBucket)
	defer react.Stop()
	views := time.NewTicker(ViewerEvery)
	defer views.Stop()
	batch := time.NewTicker(BatchLinger)
	defer batch.Stop()
	r.heartbeat(ctx)
	for {
		select {
		case <-ctx.Done():
			return
		case m, ok := <-msgs:
			if !ok {
				return
			}
			if r.control([]byte(m.Payload)) {
				r.fanout([]byte(m.Payload))
			}
		case <-react.C:
			r.mu.Lock()
			if len(r.reacts) == 0 {
				r.mu.Unlock()
				continue
			}
			counts := r.reacts
			r.reacts = map[string]int{}
			r.mu.Unlock()
			raw, _ := json.Marshal(map[string]any{"type": "reactions", "counts": counts})
			_ = r.lane.Redis.Publish(ctx, channel(r.id), raw).Err()
		case <-views.C:
			r.heartbeat(ctx)
		case <-batch.C:
			r.flush()
		}
	}
}

// heartbeat stores this node's viewer count (TTL) and announces the total.
func (r *room) heartbeat(ctx context.Context) {
	key := channel(r.id) + viewersPrefix + r.lane.Node
	_ = r.lane.Redis.Set(ctx, key, r.count(), ViewerTTL).Err()
	total := 0
	iter := r.lane.Redis.Scan(ctx, 0, channel(r.id)+viewersPrefix+"*", 100).Iterator()
	for iter.Next(ctx) {
		if s, err := r.lane.Redis.Get(ctx, iter.Val()).Result(); err == nil {
			n, _ := strconv.Atoi(s)
			total += n
		}
	}
	raw, _ := json.Marshal(map[string]any{"type": "viewers", "n": total})
	r.fanout(raw)
}

// control applies moderation / settings frames from Broadcast Control locally
// and reports whether the frame should reach the viewers.
func (r *room) control(raw []byte) bool {
	var f struct {
		Type    string    `json:"type"`
		Action  string    `json:"action"`
		UserID  uuid.UUID `json:"user_id"`
		Until   time.Time `json:"until"`
		Seconds int       `json:"seconds"`
		// Gift frames from Commerce (GL-ADR-042): never sampled or bucketed.
		GiftSendID uuid.UUID `json:"gift_send_id"`
	}
	if json.Unmarshal(raw, &f) != nil {
		return false
	}
	switch {
	case f.Type == "gift":
		return f.GiftSendID != uuid.Nil && !r.seenGift(f.GiftSendID)
	case f.Type == "ended":
		r.mu.Lock()
		for v := range r.viewers {
			select {
			case v.send <- raw:
			default:
			}
			go func(v *viewer) { time.Sleep(200 * time.Millisecond); v.kill() }(v)
		}
		r.mu.Unlock()
	case f.Type == "moderation" && f.Action == "BAN_CHAT":
		r.mu.Lock()
		r.banned[f.UserID] = time.Now().Add(100 * 365 * 24 * time.Hour)
		r.mu.Unlock()
	case f.Type == "moderation" && f.Action == "TIMEOUT_CHAT":
		r.mu.Lock()
		r.banned[f.UserID] = f.Until
		r.mu.Unlock()
	case f.Type == "moderation" && f.Action == "UNBAN_CHAT":
		r.mu.Lock()
		delete(r.banned, f.UserID)
		r.mu.Unlock()
	case f.Type == "moderation" && f.Action == "BAN_WATCH":
		// The removed viewer's sockets are told and closed; the others only see the frame.
		removed, _ := json.Marshal(map[string]any{"type": "removed"})
		r.mu.Lock()
		for v := range r.viewers {
			if v.user != f.UserID {
				continue
			}
			select {
			case v.send <- removed:
			default:
			}
			go func(v *viewer) { time.Sleep(200 * time.Millisecond); v.kill() }(v)
		}
		r.mu.Unlock()
		return false
	case f.Type == "moderation" && f.Action == "UNBAN_WATCH":
		return false
	case f.Type == "moderation" && f.Action == "SLOW_MODE":
		r.mu.Lock()
		r.slow = time.Duration(f.Seconds) * time.Second
		r.mu.Unlock()
	}
	return true
}

func errFrame(code string) []byte {
	raw, _ := json.Marshal(map[string]any{"type": "error", "code": code})
	return raw
}

// handle applies one client frame.
func (r *room) handle(ctx context.Context, v *viewer, raw []byte) {
	var in struct {
		Type  string `json:"type"`
		Text  string `json:"text"`
		Key   string `json:"key"`
		Nonce string `json:"nonce"`
	}
	if json.Unmarshal(raw, &in) != nil {
		return
	}
	switch in.Type {
	case "chat":
		text := strings.TrimSpace(in.Text)
		if text == "" || utf8.RuneCountInString(text) > MaxChat {
			v.push(errFrame("invalid_message"))
			return
		}
		now := time.Now()
		r.mu.Lock()
		until, banned := r.banned[v.user]
		slow := r.slow
		r.mu.Unlock()
		if !v.canChat || (banned && until.After(now)) {
			v.push(errFrame("chat_not_allowed"))
			return
		}
		every := ChatEvery
		if slow > every {
			every = slow
		}
		if now.Sub(v.lastChat) < every {
			v.push(errFrame("rate_limited"))
			return
		}
		v.lastChat = now
		out, _ := json.Marshal(map[string]any{"type": "chat", "id": uuid.Must(uuid.NewV7()), "user_id": v.user,
			"text": text, "nonce": in.Nonce, "at": now.UTC().Format(time.RFC3339Nano)})
		if err := r.lane.Redis.Publish(ctx, channel(r.id), out).Err(); err != nil {
			v.push(errFrame("unavailable"))
		}
	case "react":
		if !strings.Contains(","+allowedReacts+",", ","+in.Key+",") {
			return
		}
		r.mu.Lock()
		if len(r.reacts) < MaxReactKinds || r.reacts[in.Key] > 0 {
			r.reacts[in.Key]++
		}
		r.mu.Unlock()
	}
}

// Serve runs one viewer's connection until it closes or the broadcast ends.
func (l *Lane) Serve(ctx context.Context, conn *websocket.Conn, t Ticket) {
	conn.SetReadLimit(maxFrameBytes)
	v := &viewer{user: t.User, canChat: t.CanChat, slow: time.Duration(t.Slow) * time.Second,
		send: make(chan []byte, SendQueue), done: make(chan struct{})}
	r := l.join(t.Broadcast, v)
	defer l.leave(r, v)

	hello, _ := json.Marshal(map[string]any{"type": "hello", "can_chat": t.CanChat, "slow": t.Slow, "viewers": r.count()})
	v.push(hello)

	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	go func() {
		defer v.kill()
		for {
			typ, raw, err := conn.Read(ctx)
			if err != nil {
				return
			}
			if typ == websocket.MessageText {
				r.handle(ctx, v, raw)
			}
		}
	}()
	for {
		select {
		case <-v.done:
			_ = conn.Close(closeEnded, "")
			return
		case <-ctx.Done():
			return
		case frame := <-v.send:
			out := frame
			if batch := gather(v, frame); len(batch) > 1 {
				out = joinBatch(batch)
			}
			wctx, wcancel := context.WithTimeout(ctx, writeTimeout)
			err := conn.Write(wctx, websocket.MessageText, out)
			wcancel()
			if err != nil {
				log.Printf("live: write: %v", err)
				return
			}
		}
	}
}

// gather adds the frames already queued for v (a slow reader catching up)
// to first, at most MaxBatch: one socket write for all of them.
func gather(v *viewer, first []byte) [][]byte {
	batch := [][]byte{first}
	for len(batch) < MaxBatch {
		select {
		case f := <-v.send:
			batch = append(batch, f)
		default:
			return batch
		}
	}
	return batch
}

// joinBatch wraps already-encoded frames as {"type":"batch","frames":[…]}
// without decoding them again.
func joinBatch(frames [][]byte) []byte {
	n := 32
	for _, f := range frames {
		n += len(f) + 1
	}
	out := make([]byte, 0, n)
	out = append(out, `{"type":"batch","frames":[`...)
	for i, f := range frames {
		if i > 0 {
			out = append(out, ',')
		}
		out = append(out, f...)
	}
	return append(out, "]}"...)
}

// BadTicket is the close code for a refused ticket.
const BadTicket = closeBadTicket
