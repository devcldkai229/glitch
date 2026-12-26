package live

import (
	"context"
	"sync"
	"time"

	"github.com/google/uuid"
)

// banTTL bounds how stale a cached ban list may be. The origin authorizes
// every HLS request, so the list is read at most once per broadcast per TTL
// per instance; a ban made on this instance drops the cache at once.
const banTTL = 3 * time.Second

type banEntry struct {
	users map[uuid.UUID]struct{}
	at    time.Time
}

// banCache keeps each broadcast's removed viewers in memory.
type banCache struct {
	mu sync.Mutex
	m  map[uuid.UUID]banEntry
}

func (c *banCache) get(id uuid.UUID, now time.Time) (map[uuid.UUID]struct{}, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	e, ok := c.m[id]
	if !ok || now.Sub(e.at) > banTTL {
		return nil, false
	}
	return e.users, true
}

func (c *banCache) put(id uuid.UUID, users map[uuid.UUID]struct{}, now time.Time) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.m == nil {
		c.m = map[uuid.UUID]banEntry{}
	}
	if len(c.m) > 4096 { // bound memory: drop everything stale
		for k, e := range c.m {
			if now.Sub(e.at) > banTTL {
				delete(c.m, k)
			}
		}
	}
	c.m[id] = banEntry{users: users, at: now}
}

func (c *banCache) forget(id uuid.UUID) {
	c.mu.Lock()
	defer c.mu.Unlock()
	delete(c.m, id)
}

// watchBanned reports whether user was removed from broadcast id.
func (s *Service) watchBanned(ctx context.Context, id, user uuid.UUID) (bool, error) {
	now := time.Now()
	users, ok := s.bans.get(id, now)
	if !ok {
		list, err := s.Store.WatchBans(ctx, id)
		if err != nil {
			return false, err
		}
		users = make(map[uuid.UUID]struct{}, len(list))
		for _, u := range list {
			users[u] = struct{}{}
		}
		s.bans.put(id, users, now)
	}
	_, banned := users[user]
	return banned, nil
}
