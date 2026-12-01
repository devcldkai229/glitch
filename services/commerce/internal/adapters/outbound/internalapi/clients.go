// Package internalapi calls Identity, Broadcast Control and Cosmetics internal
// routes with their internal keys. Every non-2xx or transport error is
// ports.ErrUnavailable (callers fail closed); 404 is ports.ErrNotFound.
package internalapi

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"
	"golang.org/x/sync/singleflight"

	"github.com/devcldkai229/glitch/services/commerce/internal/platform/obs"
	"github.com/devcldkai229/glitch/services/commerce/internal/ports"
)

type client struct {
	base, key string
	http      *http.Client
	breaker   *obs.Breaker
}

// newClient: 3 s timeout, trace context propagated, one circuit breaker per
// dependency (GL-ADR-049) so a down service fails fast instead of holding
// requests for the full timeout.
func newClient(target, base, key string) client {
	return client{base: strings.TrimRight(base, "/"), key: key, http: obs.Client(3 * time.Second), breaker: obs.NewBreaker("commerce", target)}
}

func (c client) get(ctx context.Context, path string, out any) error {
	if c.base == "" || c.key == "" {
		return ports.ErrUnavailable
	}
	err := c.breaker.Do(ctx, func(ctx context.Context) error {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.base+path, nil)
		if err != nil {
			return obs.Benign(fmt.Errorf("%w: %v", ports.ErrUnavailable, err))
		}
		req.Header.Set("X-Glitch-Internal-Key", c.key)
		resp, err := c.http.Do(req)
		if err != nil {
			return fmt.Errorf("%w: %v", ports.ErrUnavailable, err)
		}
		defer resp.Body.Close()
		raw, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
		if resp.StatusCode == http.StatusNotFound {
			return obs.Benign(ports.ErrNotFound)
		}
		if resp.StatusCode/100 != 2 {
			return fmt.Errorf("%w: status %d", ports.ErrUnavailable, resp.StatusCode)
		}
		if err := json.Unmarshal(raw, out); err != nil {
			return fmt.Errorf("%w: decode", ports.ErrUnavailable)
		}
		return nil
	})
	if errors.Is(err, obs.ErrOpen) {
		return fmt.Errorf("%w: %v", ports.ErrUnavailable, err)
	}
	return err
}

// Identity implements ports.Users (ACTIVE users only, cached 60 s).
type Identity struct {
	c     client
	group singleflight.Group
	mu    sync.Mutex
	cache map[string]resolved
}

type resolved struct {
	id     uuid.UUID
	active bool
	exp    time.Time
}

// NewIdentity builds the Identity client.
func NewIdentity(base, key string) *Identity {
	return &Identity{c: newClient("identity", base, key), cache: map[string]resolved{}}
}

// Resolve maps (issuer, subject) to an ACTIVE user id.
func (i *Identity) Resolve(ctx context.Context, issuer, subject string) (uuid.UUID, error) {
	k := issuer + "\x00" + subject
	i.mu.Lock()
	r, ok := i.cache[k]
	i.mu.Unlock()
	if !ok || time.Now().After(r.exp) {
		v, err, _ := i.group.Do(k, func() (any, error) {
			var out struct {
				ID     string `json:"id"`
				Status string `json:"status"`
			}
			q := url.Values{"issuer": {issuer}, "subject": {subject}}
			err := i.c.get(ctx, "/internal/users/by-oidc?"+q.Encode(), &out)
			if errors.Is(err, ports.ErrNotFound) {
				return resolved{exp: time.Now().Add(60 * time.Second)}, nil
			}
			if err != nil {
				return resolved{}, err
			}
			id, perr := uuid.Parse(out.ID)
			if perr != nil {
				return resolved{}, ports.ErrUnavailable
			}
			return resolved{id: id, active: out.Status == "ACTIVE", exp: time.Now().Add(60 * time.Second)}, nil
		})
		if err != nil {
			return uuid.Nil, err
		}
		r = v.(resolved)
		i.mu.Lock()
		if len(i.cache) > 10000 {
			i.cache = map[string]resolved{}
		}
		i.cache[k] = r
		i.mu.Unlock()
	}
	if !r.active {
		return uuid.Nil, ports.ErrInactive
	}
	return r.id, nil
}

// Broadcast implements ports.Broadcasts. Never cached: the answer decides a
// charge, and a host may switch gifts off at any moment.
type Broadcast struct{ c client }

// NewBroadcast builds the Broadcast Control client.
func NewBroadcast(base, key string) *Broadcast {
	return &Broadcast{c: newClient("broadcast", base, key)}
}

// GiftPolicy asks whether sender may gift in broadcast now.
func (b *Broadcast) GiftPolicy(ctx context.Context, broadcast, sender uuid.UUID) (ports.GiftPolicy, error) {
	var out struct {
		Live         bool      `json:"live"`
		GiftsEnabled bool      `json:"gifts_enabled"`
		MayWatch     bool      `json:"may_watch"`
		Generation   int       `json:"generation"`
		HostUserID   uuid.UUID `json:"host_user_id"`
	}
	path := "/internal/v1/broadcasts/" + broadcast.String() + "/gift-policy?sender_id=" + sender.String()
	if err := b.c.get(ctx, path, &out); err != nil {
		return ports.GiftPolicy{}, err
	}
	return ports.GiftPolicy{Live: out.Live, GiftsEnabled: out.GiftsEnabled, MayWatch: out.MayWatch,
		Generation: out.Generation, HostID: out.HostUserID}, nil
}

// Cosmetics implements ports.Effects.
type Cosmetics struct{ c client }

// NewCosmetics builds the Cosmetics client.
func NewCosmetics(base, key string) *Cosmetics {
	return &Cosmetics{c: newClient("cosmetics", base, key)}
}

// GiftEffects lists published gift effects at their current revision.
func (c *Cosmetics) GiftEffects(ctx context.Context) ([]ports.GiftEffect, error) {
	var out struct {
		Items []struct {
			ItemID   uuid.UUID `json:"item_id"`
			Slug     string    `json:"slug"`
			Revision int       `json:"revision"`
			Name     struct {
				EN string `json:"en"`
				VI string `json:"vi"`
			} `json:"name"`
			Origin string  `json:"origin"`
			Rarity string  `json:"rarity"`
			Price  *int64  `json:"price"`
			Tier   *string `json:"tier"`
		} `json:"items"`
	}
	if err := c.c.get(ctx, "/internal/v1/gift-effects", &out); err != nil {
		return nil, err
	}
	gs := make([]ports.GiftEffect, len(out.Items))
	for i, it := range out.Items {
		gs[i] = ports.GiftEffect{ItemID: it.ItemID, Slug: it.Slug, Revision: it.Revision, NameEN: it.Name.EN, NameVI: it.Name.VI,
			Origin: it.Origin, Rarity: it.Rarity, Price: it.Price, Tier: it.Tier}
	}
	return gs, nil
}
