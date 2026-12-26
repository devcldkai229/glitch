// Package hub is the transport-agnostic core of the Realtime gateway: a sharded
// channel → clients registry, broker subscription reference counting, and
// encode-once fan-out with bounded per-client queues (realtime-api-plan §4.2–4.3).
package hub

import (
	"context"
	"hash/fnv"
	"log"
	"math/rand/v2"
	"sync"
	"sync/atomic"
	"time"

	"github.com/devcldkai229/glitch/services/realtime/internal/ports"
	"github.com/devcldkai229/glitch/services/realtime/internal/protocol"
	"github.com/google/uuid"

	"github.com/devcldkai229/glitch/libs/go/platform/obs"
)

const shardCount = 64

// Options are per-node limits (defaults: realtime-api-plan §5).
type Options struct {
	SendQueue  int
	MaxDrops   int           // drops tolerated inside DropWindow before closing 4008
	DropWindow time.Duration // sliding window for MaxDrops
	Now        func() time.Time
}

type shard struct {
	mu   sync.RWMutex
	subs map[uuid.UUID]map[*Client]struct{}
}

// Hub implements ports.Sink.
type Hub struct {
	ps   ports.PubSub
	opts Options

	shards [shardCount]shard
	// users is the per-user stream registry (rt:user:{id}), keyed by user id.
	users [shardCount]shard
	// comms is the community stream registry (rt:comm:{id}).
	comms [shardCount]shard

	hook    PermissionHook
	hookSem chan struct{}

	// subMu orders "registry change + broker (UN)SUBSCRIBE" so a last-unsubscribe
	// and a first-subscribe of the same channel cannot reach Redis out of order.
	// Fan-out never takes it: Dispatch only read-locks one shard.
	subMu sync.Mutex

	clientsMu sync.Mutex
	clients   map[*Client]struct{}
	draining  atomic.Bool
	dropped   atomic.Uint64
}

var _ ports.Sink = (*Hub)(nil)

// New builds a hub over the node's broker connection.
func New(ps ports.PubSub, opts Options) *Hub {
	if opts.SendQueue <= 0 {
		opts.SendQueue = 256
	}
	if opts.MaxDrops <= 0 {
		opts.MaxDrops = 3
	}
	if opts.DropWindow <= 0 {
		opts.DropWindow = 30 * time.Second
	}
	if opts.Now == nil {
		opts.Now = time.Now
	}
	h := &Hub{ps: ps, opts: opts, clients: make(map[*Client]struct{})}
	for i := range h.shards {
		h.shards[i].subs = make(map[uuid.UUID]map[*Client]struct{})
		h.users[i].subs = make(map[uuid.UUID]map[*Client]struct{})
		h.comms[i].subs = make(map[uuid.UUID]map[*Client]struct{})
	}
	return h
}

func (h *Hub) shardFor(id uuid.UUID) *shard { return &h.shards[shardIndex(id)] }

func (h *Hub) userShardFor(id uuid.UUID) *shard { return &h.users[shardIndex(id)] }

func shardIndex(id uuid.UUID) uint32 {
	f := fnv.New32a()
	_, _ = f.Write(id[:])
	return f.Sum32() % shardCount
}

// Draining reports whether the node stopped accepting connections.
func (h *Hub) Draining() bool { return h.draining.Load() }

// Register creates a client for a verified user and attaches it to the user's
// private stream. The first local connection of a user SUBSCRIBEs rt:user:{id};
// on broker failure nothing is registered (the caller closes the socket).
// No authz is needed: the stream belongs to the ticket holder.
func (h *Hub) Register(ctx context.Context, userID uuid.UUID) (*Client, error) {
	id := uuid.Must(uuid.NewV7()).String()
	c := newClient(id, userID, h.opts.SendQueue, h.opts.MaxDrops, h.opts.DropWindow)

	h.subMu.Lock()
	s := h.userShardFor(userID)
	s.mu.Lock()
	set := s.subs[userID]
	if set == nil {
		set = make(map[*Client]struct{})
		s.subs[userID] = set
	}
	set[c] = struct{}{}
	first := len(set) == 1
	s.mu.Unlock()
	if first {
		if err := h.ps.Subscribe(ctx, protocol.UserChannelName(userID)); err != nil {
			h.removeUserLocked(c)
			h.subMu.Unlock()
			return nil, err
		}
	}
	h.subMu.Unlock()

	h.clientsMu.Lock()
	h.clients[c] = struct{}{}
	h.clientsMu.Unlock()
	return c, nil
}

// Unregister removes all subscriptions of a closed client, including its user stream.
func (h *Hub) Unregister(ctx context.Context, c *Client) {
	if ids := c.subscribedIDs(); len(ids) > 0 {
		if err := h.Unsubscribe(ctx, c, ids); err != nil {
			obs.Logf(ctx, "realtime: unsubscribe on close: %v", err)
		}
	}
	h.unregisterCommunities(ctx, c)
	h.subMu.Lock()
	if h.removeUserLocked(c) {
		if err := h.ps.Unsubscribe(ctx, protocol.UserChannelName(c.UserID)); err != nil {
			obs.Logf(ctx, "realtime: unsubscribe user stream on close: %v", err)
		}
	}
	h.subMu.Unlock()
	h.clientsMu.Lock()
	delete(h.clients, c)
	h.clientsMu.Unlock()
}

// removeUserLocked drops c from its user stream and reports whether it was the
// last local connection of that user. Caller holds subMu.
func (h *Hub) removeUserLocked(c *Client) (last bool) {
	s := h.userShardFor(c.UserID)
	s.mu.Lock()
	defer s.mu.Unlock()
	set := s.subs[c.UserID]
	if set == nil {
		return false
	}
	if _, ok := set[c]; !ok {
		return false
	}
	delete(set, c)
	if len(set) == 0 {
		delete(s.subs, c.UserID)
		return true
	}
	return false
}

// Subscribe adds already-authorized channels. Channels that gain their first
// local subscriber are SUBSCRIBEd in one broker command; on broker failure the
// registry change is rolled back so state never claims a subscription Redis lacks.
func (h *Hub) Subscribe(ctx context.Context, c *Client, ids []uuid.UUID) error {
	if len(ids) == 0 {
		return nil
	}
	h.subMu.Lock()
	defer h.subMu.Unlock()

	var added []uuid.UUID
	var first []string
	for _, id := range ids {
		s := h.shardFor(id)
		s.mu.Lock()
		set := s.subs[id]
		if set == nil {
			set = make(map[*Client]struct{})
			s.subs[id] = set
		}
		if _, dup := set[c]; !dup {
			set[c] = struct{}{}
			added = append(added, id)
			if len(set) == 1 {
				first = append(first, protocol.ChannelName(id))
			}
		}
		s.mu.Unlock()
	}
	if len(first) > 0 {
		if err := h.ps.Subscribe(ctx, first...); err != nil {
			h.removeLocked(c, added)
			return err
		}
	}
	c.mu.Lock()
	for _, id := range added {
		c.subs[id] = struct{}{}
	}
	c.mu.Unlock()
	return nil
}

// Unsubscribe removes channels; the last local subscriber UNSUBSCRIBEs the broker.
func (h *Hub) Unsubscribe(ctx context.Context, c *Client, ids []uuid.UUID) error {
	if len(ids) == 0 {
		return nil
	}
	h.subMu.Lock()
	defer h.subMu.Unlock()
	c.mu.Lock()
	for _, id := range ids {
		delete(c.subs, id)
		delete(c.resync, id)
	}
	c.mu.Unlock()
	if last := h.removeLocked(c, ids); len(last) > 0 {
		return h.ps.Unsubscribe(ctx, last...)
	}
	return nil
}

// removeLocked drops c from the given channels and returns broker channels left empty. Caller holds subMu.
func (h *Hub) removeLocked(c *Client, ids []uuid.UUID) []string {
	var last []string
	for _, id := range ids {
		s := h.shardFor(id)
		s.mu.Lock()
		if set := s.subs[id]; set != nil {
			if _, ok := set[c]; ok {
				delete(set, c)
				if len(set) == 0 {
					delete(s.subs, id)
					last = append(last, protocol.ChannelName(id))
				}
			}
		}
		s.mu.Unlock()
	}
	return last
}

// Dispatch implements ports.Sink: decode/encode once, enqueue to every local
// subscriber without blocking (a slow client never delays the others).
func (h *Hub) Dispatch(channel string, payload []byte) {
	kind, id, ok := protocol.ParseName(channel)
	if !ok {
		return
	}
	if kind == protocol.KindUser {
		if status, ok := protocol.UserStatus(payload); ok {
			h.userStatus(id, status)
			return
		}
	}
	frame, _, err := protocol.EventFrame(payload)
	if err != nil {
		log.Printf("realtime: drop malformed event on %s: %v", channel, err)
		return
	}
	if kind == protocol.KindCommunity {
		h.dispatchCommunity(id, frame, payload)
		return
	}
	now := h.opts.Now()
	s := h.shardFor(id)
	if kind == protocol.KindUser {
		s = h.userShardFor(id)
	}
	s.mu.RLock()
	for c := range s.subs[id] {
		var dropped bool
		if kind == protocol.KindUser {
			dropped = c.deliverUser(frame, now)
		} else {
			dropped = c.deliver(frame, id, now)
		}
		if dropped {
			h.dropped.Add(1)
		}
	}
	s.mu.RUnlock()
}

// userStatus closes every socket of a user who is no longer ACTIVE
// (identity.user.status_changed); a reconnect is refused at the ticket.
func (h *Hub) userStatus(id uuid.UUID, status string) {
	if status == "ACTIVE" {
		return
	}
	s := h.userShardFor(id)
	s.mu.RLock()
	clients := make([]*Client, 0, len(s.subs[id]))
	for c := range s.subs[id] {
		clients = append(clients, c)
	}
	s.mu.RUnlock()
	for _, c := range clients {
		c.Kill(4403, "account inactive")
	}
}

// ResyncAll implements ports.Sink.
func (h *Hub) ResyncAll() {
	for _, c := range h.snapshotClients() {
		c.markResyncAll()
	}
}

// Drain stops new connections, asks every client to reconnect with jitter
// (F-009: no reconnect storm), waits for them to leave, then closes the rest.
func (h *Hub) Drain(ctx context.Context) {
	h.draining.Store(true)
	for _, c := range h.snapshotClients() {
		c.Enqueue(protocol.Reconnect(rand.IntN(10_000)))
	}
	t := time.NewTicker(100 * time.Millisecond)
	defer t.Stop()
	for h.ClientCount() > 0 {
		select {
		case <-ctx.Done():
			for _, c := range h.snapshotClients() {
				c.Kill(1001, "server shutting down")
			}
			return
		case <-t.C:
		}
	}
}

// ClientCount is the number of registered clients.
func (h *Hub) ClientCount() int {
	h.clientsMu.Lock()
	defer h.clientsMu.Unlock()
	return len(h.clients)
}

// UserCount is the number of users with at least one local connection.
func (h *Hub) UserCount() int {
	n := 0
	for i := range h.users {
		s := &h.users[i]
		s.mu.RLock()
		n += len(s.subs)
		s.mu.RUnlock()
	}
	return n
}

// ChannelCount is the number of channels with at least one local subscriber.
func (h *Hub) ChannelCount() int {
	n := 0
	for i := range h.shards {
		s := &h.shards[i]
		s.mu.RLock()
		n += len(s.subs)
		s.mu.RUnlock()
	}
	return n
}

// Dropped is the number of events dropped on full client queues.
func (h *Hub) Dropped() uint64 { return h.dropped.Load() }

// QueueDepth is the number of frames waiting in client send queues: the
// total and the deepest single queue.
func (h *Hub) QueueDepth() (total, max int) {
	for _, c := range h.snapshotClients() {
		n := len(c.send)
		total += n
		if n > max {
			max = n
		}
	}
	return total, max
}

func (h *Hub) snapshotClients() []*Client {
	h.clientsMu.Lock()
	defer h.clientsMu.Unlock()
	out := make([]*Client, 0, len(h.clients))
	for c := range h.clients {
		out = append(out, c)
	}
	return out
}
