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
	}
	return h
}

func (h *Hub) shardFor(id uuid.UUID) *shard {
	f := fnv.New32a()
	_, _ = f.Write(id[:])
	return &h.shards[f.Sum32()%shardCount]
}

// Draining reports whether the node stopped accepting connections.
func (h *Hub) Draining() bool { return h.draining.Load() }

// Register creates a client for a verified user.
func (h *Hub) Register(userID uuid.UUID) *Client {
	id := uuid.Must(uuid.NewV7()).String()
	c := newClient(id, userID, h.opts.SendQueue, h.opts.MaxDrops, h.opts.DropWindow)
	h.clientsMu.Lock()
	h.clients[c] = struct{}{}
	h.clientsMu.Unlock()
	return c
}

// Unregister removes all subscriptions of a closed client.
func (h *Hub) Unregister(ctx context.Context, c *Client) {
	if ids := c.subscribedIDs(); len(ids) > 0 {
		if err := h.Unsubscribe(ctx, c, ids); err != nil {
			log.Printf("realtime: unsubscribe on close: %v", err)
		}
	}
	h.clientsMu.Lock()
	delete(h.clients, c)
	h.clientsMu.Unlock()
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
	id, ok := protocol.ParseChannelName(channel)
	if !ok {
		return
	}
	frame, _, err := protocol.EventFrame(payload)
	if err != nil {
		log.Printf("realtime: drop malformed event on %s: %v", channel, err)
		return
	}
	now := h.opts.Now()
	s := h.shardFor(id)
	s.mu.RLock()
	for c := range s.subs[id] {
		if c.deliver(frame, id, now) {
			h.dropped.Add(1)
		}
	}
	s.mu.RUnlock()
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

func (h *Hub) snapshotClients() []*Client {
	h.clientsMu.Lock()
	defer h.clientsMu.Unlock()
	out := make([]*Client, 0, len(h.clients))
	for c := range h.clients {
		out = append(out, c)
	}
	return out
}
