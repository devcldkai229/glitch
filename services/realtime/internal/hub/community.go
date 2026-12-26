package hub

import (
	"context"

	"github.com/devcldkai229/glitch/services/realtime/internal/protocol"
	"github.com/google/uuid"

	"github.com/devcldkai229/glitch/libs/go/platform/obs"
)

// PermissionHook re-authorizes one client after a permission-affecting
// community event (kick, role change, channel overrides). It runs outside
// registry locks, at most maxHookWorkers at a time per node.
type PermissionHook func(c *Client, communityID uuid.UUID, meta protocol.EventMeta)

const maxHookWorkers = 64

// SetPermissionHook installs the revalidation hook (set once at startup).
func (h *Hub) SetPermissionHook(fn PermissionHook) {
	h.hook = fn
	h.hookSem = make(chan struct{}, maxHookWorkers)
}

// userScoped events change one member's access; communityWide ones may
// change anyone's.
var (
	userScoped = map[string]bool{
		"member.kicked": true, "member.banned": true, "member.left": true,
		"member.roles_changed": true, "member.timed_out": true,
	}
	communityWide = map[string]bool{
		"role.updated": true, "role.deleted": true, "role.reordered": true,
		"channel.permissions_changed": true, "channel.archived": true, "channel.deleted": true,
		"community.archived": true, "community.deleting": true,
	}
)

// Removal reports whether an event ends the user's membership of the community.
func Removal(eventType string) bool {
	switch eventType {
	case "member.kicked", "member.banned", "member.left", "community.archived", "community.deleting":
		return true
	}
	return false
}

// SubscribeCommunities adds already-authorized community streams (same
// ordering and rollback rules as channel subscriptions).
func (h *Hub) SubscribeCommunities(ctx context.Context, c *Client, ids []uuid.UUID) error {
	if len(ids) == 0 {
		return nil
	}
	h.subMu.Lock()
	defer h.subMu.Unlock()
	var added []uuid.UUID
	var first []string
	for _, id := range ids {
		s := h.commShardFor(id)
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
				first = append(first, protocol.CommunityChannelName(id))
			}
		}
		s.mu.Unlock()
	}
	if len(first) > 0 {
		if err := h.ps.Subscribe(ctx, first...); err != nil {
			h.removeCommLocked(c, added)
			return err
		}
	}
	c.mu.Lock()
	for _, id := range added {
		c.comms[id] = struct{}{}
	}
	c.mu.Unlock()
	return nil
}

// UnsubscribeCommunities removes community streams.
func (h *Hub) UnsubscribeCommunities(ctx context.Context, c *Client, ids []uuid.UUID) error {
	if len(ids) == 0 {
		return nil
	}
	h.subMu.Lock()
	defer h.subMu.Unlock()
	c.mu.Lock()
	for _, id := range ids {
		delete(c.comms, id)
		delete(c.commResync, id)
	}
	c.mu.Unlock()
	if last := h.removeCommLocked(c, ids); len(last) > 0 {
		return h.ps.Unsubscribe(ctx, last...)
	}
	return nil
}

func (h *Hub) removeCommLocked(c *Client, ids []uuid.UUID) []string {
	var last []string
	for _, id := range ids {
		s := h.commShardFor(id)
		s.mu.Lock()
		if set := s.subs[id]; set != nil {
			if _, ok := set[c]; ok {
				delete(set, c)
				if len(set) == 0 {
					delete(s.subs, id)
					last = append(last, protocol.CommunityChannelName(id))
				}
			}
		}
		s.mu.Unlock()
	}
	return last
}

func (h *Hub) commShardFor(id uuid.UUID) *shard { return &h.comms[shardIndex(id)] }

// dispatchCommunity fans a community event out and schedules revalidation of
// the clients whose access it may have changed.
func (h *Hub) dispatchCommunity(id uuid.UUID, frame, payload []byte) {
	meta := protocol.Meta(payload)
	wide, scoped := communityWide[meta.Type], userScoped[meta.Type]
	now := h.opts.Now()
	var affected []*Client
	s := h.commShardFor(id)
	s.mu.RLock()
	for c := range s.subs[id] {
		if c.deliverCommunity(frame, id, now) {
			h.dropped.Add(1)
		}
		if h.hook != nil && (wide || (scoped && c.UserID == meta.UserID)) {
			affected = append(affected, c)
		}
	}
	s.mu.RUnlock()
	for _, c := range affected {
		c := c
		go func() {
			h.hookSem <- struct{}{}
			defer func() { <-h.hookSem }()
			h.hook(c, id, meta)
		}()
	}
}

// CommunityCount is the number of communities with at least one local subscriber.
func (h *Hub) CommunityCount() int {
	n := 0
	for i := range h.comms {
		s := &h.comms[i]
		s.mu.RLock()
		n += len(s.subs)
		s.mu.RUnlock()
	}
	return n
}

func (h *Hub) unregisterCommunities(ctx context.Context, c *Client) {
	if ids := c.communityIDs(); len(ids) > 0 {
		if err := h.UnsubscribeCommunities(ctx, c, ids); err != nil {
			obs.Logf(ctx, "realtime: unsubscribe communities on close: %v", err)
		}
	}
}
