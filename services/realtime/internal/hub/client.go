package hub

import (
	"sync"
	"time"

	"github.com/devcldkai229/glitch/services/realtime/internal/protocol"
	"github.com/google/uuid"
)

// Client is one connection as seen by the hub. It owns a bounded send queue;
// the transport (WS adapter) is the only reader of Send/Kick/Dead.
type Client struct {
	ID     string
	UserID uuid.UUID

	send chan []byte
	kick chan struct{} // cap 1: wakes the writer to flush pending resyncs
	dead chan struct{}

	deadOnce    sync.Once
	closeCode   int
	closeReason string

	maxDrops   int
	dropWindow time.Duration

	mu     sync.Mutex
	subs   map[uuid.UUID]struct{}
	resync map[uuid.UUID]struct{}
	// comms / commResync are the community streams (rt:comm:{id}).
	comms      map[uuid.UUID]struct{}
	commResync map[uuid.UUID]struct{}
	// userResync: an event on the user stream was dropped (or the broker
	// reconnected); the client refetches read states (#22).
	userResync bool
	drops      []time.Time
}

func newClient(id string, userID uuid.UUID, queue, maxDrops int, dropWindow time.Duration) *Client {
	return &Client{
		ID: id, UserID: userID,
		send:       make(chan []byte, queue),
		kick:       make(chan struct{}, 1),
		dead:       make(chan struct{}),
		maxDrops:   maxDrops,
		dropWindow: dropWindow,
		subs:       make(map[uuid.UUID]struct{}),
		resync:     make(map[uuid.UUID]struct{}),
		comms:      make(map[uuid.UUID]struct{}),
		commResync: make(map[uuid.UUID]struct{}),
	}
}

// Send is the frame queue the transport writes to the socket.
func (c *Client) Send() <-chan []byte { return c.send }

// Kick fires when resync frames are pending (see TakeResync).
func (c *Client) Kick() <-chan struct{} { return c.kick }

// Dead is closed once the hub or transport decided to close this client.
func (c *Client) Dead() <-chan struct{} { return c.dead }

// CloseStatus is the WS close code/reason chosen by Kill.
func (c *Client) CloseStatus() (int, string) {
	<-c.dead
	return c.closeCode, c.closeReason
}

// Kill marks the client dead (first call wins). It never blocks, so it is safe
// from fan-out paths that hold registry locks.
func (c *Client) Kill(code int, reason string) {
	c.deadOnce.Do(func() {
		c.closeCode, c.closeReason = code, reason
		close(c.dead)
	})
}

// Enqueue offers a control frame (pong, sub_ok, …) without blocking. A full
// queue means the peer is not reading: it is closed as a slow consumer.
func (c *Client) Enqueue(frame []byte) bool {
	select {
	case c.send <- frame:
		return true
	default:
		c.Kill(protocol.CloseSlowConsumer, "slow consumer")
		return false
	}
}

// deliver offers an event frame; on overflow the event is dropped and the
// channel is marked for resync (R3). Too many drops in the window closes the client.
// It reports whether the frame was dropped.
func (c *Client) deliver(frame []byte, channelID uuid.UUID, now time.Time) (dropped bool) {
	return c.offer(frame, now, func() { c.resync[channelID] = struct{}{} })
}

// deliverUser is deliver for the per-user stream (no channel seq to resync from).
func (c *Client) deliverUser(frame []byte, now time.Time) (dropped bool) {
	return c.offer(frame, now, func() { c.userResync = true })
}

// offer enqueues without blocking; on overflow mark runs under c.mu and the
// drop counts toward the slow-consumer threshold.
func (c *Client) offer(frame []byte, now time.Time, mark func()) (dropped bool) {
	select {
	case c.send <- frame:
		return false
	default:
	}
	c.mu.Lock()
	mark()
	c.drops = append(c.drops, now)
	cutoff := now.Add(-c.dropWindow)
	keep := c.drops[:0]
	for _, t := range c.drops {
		if t.After(cutoff) {
			keep = append(keep, t)
		}
	}
	c.drops = keep
	tooMany := len(c.drops) > c.maxDrops
	c.mu.Unlock()
	if tooMany {
		c.Kill(protocol.CloseSlowConsumer, "slow consumer")
		return true
	}
	c.wake()
	return true
}

// markResyncAll flags every subscribed channel (broker reconnect: unknown loss).
func (c *Client) markResyncAll() {
	c.mu.Lock()
	for id := range c.subs {
		c.resync[id] = struct{}{}
	}
	for id := range c.comms {
		c.commResync[id] = struct{}{}
	}
	c.userResync = true
	c.mu.Unlock()
	c.wake()
}

// TakeUserResync reports and clears a pending user-stream resync.
func (c *Client) TakeUserResync() bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	v := c.userResync
	c.userResync = false
	return v
}

func (c *Client) wake() {
	select {
	case c.kick <- struct{}{}:
	default:
	}
}

// TakeResync returns and clears the channels that need a resync frame.
func (c *Client) TakeResync() []uuid.UUID {
	c.mu.Lock()
	defer c.mu.Unlock()
	if len(c.resync) == 0 {
		return nil
	}
	out := make([]uuid.UUID, 0, len(c.resync))
	for id := range c.resync {
		if _, still := c.subs[id]; still {
			out = append(out, id)
		}
		delete(c.resync, id)
	}
	return out
}

// Subscribed reports whether the client already listens to a channel.
func (c *Client) Subscribed(id uuid.UUID) bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	_, ok := c.subs[id]
	return ok
}

// SubCount is the number of channel subscriptions.
func (c *Client) SubCount() int {
	c.mu.Lock()
	defer c.mu.Unlock()
	return len(c.subs)
}

func (c *Client) subscribedIDs() []uuid.UUID {
	c.mu.Lock()
	defer c.mu.Unlock()
	out := make([]uuid.UUID, 0, len(c.subs))
	for id := range c.subs {
		out = append(out, id)
	}
	return out
}

// deliverCommunity is deliver for a community stream.
func (c *Client) deliverCommunity(frame []byte, communityID uuid.UUID, now time.Time) (dropped bool) {
	return c.offer(frame, now, func() { c.commResync[communityID] = struct{}{} })
}

// TakeCommunityResync returns and clears communities needing a resync frame.
func (c *Client) TakeCommunityResync() []uuid.UUID {
	c.mu.Lock()
	defer c.mu.Unlock()
	if len(c.commResync) == 0 {
		return nil
	}
	out := make([]uuid.UUID, 0, len(c.commResync))
	for id := range c.commResync {
		if _, still := c.comms[id]; still {
			out = append(out, id)
		}
		delete(c.commResync, id)
	}
	return out
}

// InCommunity reports whether the client listens to a community stream.
func (c *Client) InCommunity(id uuid.UUID) bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	_, ok := c.comms[id]
	return ok
}

// CommunityCount is the number of community subscriptions.
func (c *Client) CommunityCount() int {
	c.mu.Lock()
	defer c.mu.Unlock()
	return len(c.comms)
}

// SubscribedChannels lists the channel subscriptions.
func (c *Client) SubscribedChannels() []uuid.UUID { return c.subscribedIDs() }

// SubscribedCommunities lists the community-stream subscriptions.
func (c *Client) SubscribedCommunities() []uuid.UUID { return c.communityIDs() }

func (c *Client) communityIDs() []uuid.UUID {
	c.mu.Lock()
	defer c.mu.Unlock()
	out := make([]uuid.UUID, 0, len(c.comms))
	for id := range c.comms {
		out = append(out, id)
	}
	return out
}
