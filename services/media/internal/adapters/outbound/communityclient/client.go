// Package communityclient calls Community internal APIs (#57 check, #58
// check-batch, internal channel read) with a short in-process cache.
// Community is the ACL authority; every failure is ErrUnavailable and the
// caller fails closed.
package communityclient

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/devcldkai229/glitch/services/media/internal/ports"
	"github.com/google/uuid"
	"golang.org/x/sync/singleflight"
)

// ErrUnavailable: Community could not answer.
var ErrUnavailable = errors.New("communityclient: unavailable")

const maxEntries = 50_000

// Client implements ports.Authz.
type Client struct {
	BaseURL     string
	InternalKey string
	HTTP        *http.Client
	// TTL bounds a cached decision (Community sends ttl_ms; this is the cap).
	TTL time.Duration

	group singleflight.Group
	mu    sync.Mutex
	cache map[string]entry
}

type entry struct {
	v       any
	expires time.Time
}

func (c *Client) ttl() time.Duration {
	if c.TTL > 0 {
		return c.TTL
	}
	return 5 * time.Second
}

// forget drops one cached entry.
func (c *Client) forget(key string) {
	c.mu.Lock()
	delete(c.cache, key)
	c.mu.Unlock()
}

func (c *Client) cached(key string, load func(context.Context) (any, error), ctx context.Context) (any, error) {
	c.mu.Lock()
	if e, ok := c.cache[key]; ok && time.Now().Before(e.expires) {
		c.mu.Unlock()
		return e.v, nil
	}
	c.mu.Unlock()
	v, err, _ := c.group.Do(key, func() (any, error) {
		fctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 4*time.Second)
		defer cancel()
		return load(fctx)
	})
	if err != nil {
		return nil, err
	}
	c.mu.Lock()
	if c.cache == nil || len(c.cache) >= maxEntries {
		c.cache = make(map[string]entry, 1024)
	}
	c.cache[key] = entry{v: v, expires: time.Now().Add(c.ttl())}
	c.mu.Unlock()
	return v, nil
}

func (c *Client) do(ctx context.Context, method, path string, body, out any) error {
	if c.BaseURL == "" || c.InternalKey == "" {
		return ErrUnavailable
	}
	var rd io.Reader
	if body != nil {
		raw, err := json.Marshal(body)
		if err != nil {
			return err
		}
		rd = bytes.NewReader(raw)
	}
	req, err := http.NewRequestWithContext(ctx, method, strings.TrimRight(c.BaseURL, "/")+path, rd)
	if err != nil {
		return fmt.Errorf("%w: %v", ErrUnavailable, err)
	}
	req.Header.Set("X-Glitch-Internal-Key", c.InternalKey)
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	hc := c.HTTP
	if hc == nil {
		hc = &http.Client{Timeout: 4 * time.Second}
	}
	resp, err := hc.Do(req)
	if err != nil {
		return fmt.Errorf("%w: %v", ErrUnavailable, err)
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return fmt.Errorf("%w: %v", ErrUnavailable, err)
	}
	if resp.StatusCode == http.StatusNotFound {
		return ports.ErrNotFound
	}
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("%w: status %d", ErrUnavailable, resp.StatusCode)
	}
	if err := json.Unmarshal(raw, out); err != nil {
		return fmt.Errorf("%w: decode", ErrUnavailable)
	}
	return nil
}

func needKey(need []string) string {
	n := append([]string(nil), need...)
	sort.Strings(n)
	return strings.Join(n, ",")
}

// Check implements ports.Authz (#57).
func (c *Client) Check(ctx context.Context, userID, channelID uuid.UUID, need []string) (ports.Decision, error) {
	key := "c|" + userID.String() + "|" + channelID.String() + "|" + needKey(need)
	v, err := c.cached(key, func(ctx context.Context) (any, error) {
		var out struct {
			Allowed      bool     `json:"allowed"`
			CommunityID  *string  `json:"community_id"`
			ChannelType  string   `json:"channel_type"`
			ChannelState string   `json:"channel_state"`
			Missing      []string `json:"missing"`
		}
		body := map[string]any{"user_id": userID.String(), "channel_id": channelID.String(), "need": need}
		if err := c.do(ctx, http.MethodPost, "/internal/v1/authz/check", body, &out); err != nil {
			if errors.Is(err, ports.ErrNotFound) {
				return ports.Decision{}, nil // unknown channel: not allowed
			}
			return nil, err
		}
		d := ports.Decision{Allowed: out.Allowed, ChannelType: out.ChannelType, State: out.ChannelState, Missing: out.Missing}
		if out.CommunityID != nil {
			if id, err := uuid.Parse(*out.CommunityID); err == nil {
				d.CommunityID = id
			}
		}
		return d, nil
	}, ctx)
	if err != nil {
		return ports.Decision{}, err
	}
	return v.(ports.Decision), nil
}

// CanModerate implements ports.Authz through #65 community-check with
// target_user_id. Never cached: a role change applies to the next action.
func (c *Client) CanModerate(ctx context.Context, actorID, targetID, communityID uuid.UUID) (bool, error) {
	var out struct {
		CanModerate bool `json:"can_moderate"`
	}
	body := map[string]any{
		"user_id": actorID.String(), "community_id": communityID.String(),
		"need": []string{"VIEW_CHANNEL"}, "target_user_id": targetID.String(),
	}
	if err := c.do(ctx, http.MethodPost, "/internal/v1/authz/community-check", body, &out); err != nil {
		if errors.Is(err, ports.ErrNotFound) {
			return false, nil
		}
		return false, err
	}
	return out.CanModerate, nil
}

// CheckBatch implements ports.Authz (#58, ≤100 ids).
func (c *Client) CheckBatch(ctx context.Context, userID uuid.UUID, channelIDs []uuid.UUID, need []string) (map[uuid.UUID]bool, error) {
	out := make(map[uuid.UUID]bool, len(channelIDs))
	for start := 0; start < len(channelIDs); start += 100 {
		end := min(start+100, len(channelIDs))
		ids := make([]string, 0, end-start)
		for _, id := range channelIDs[start:end] {
			ids = append(ids, id.String())
		}
		var resp struct {
			Items []struct {
				ChannelID string `json:"channel_id"`
				Allowed   bool   `json:"allowed"`
			} `json:"items"`
		}
		body := map[string]any{"user_id": userID.String(), "channel_ids": ids, "need": need}
		if err := c.do(ctx, http.MethodPost, "/internal/v1/authz/check-batch", body, &resp); err != nil {
			return nil, err
		}
		for _, it := range resp.Items {
			if id, err := uuid.Parse(it.ChannelID); err == nil {
				out[id] = it.Allowed
			}
		}
	}
	return out, nil
}

// UserLimit implements ports.Authz (internal channel read, cached unless fresh).
func (c *Client) UserLimit(ctx context.Context, channelID uuid.UUID, fresh bool) (*int, error) {
	key := "l|" + channelID.String()
	if fresh {
		c.forget(key)
	}
	v, err := c.cached(key, func(ctx context.Context) (any, error) {
		var out struct {
			UserLimit *int `json:"user_limit"`
		}
		if err := c.do(ctx, http.MethodGet, "/internal/v1/channels/"+channelID.String(), nil, &out); err != nil {
			return nil, err
		}
		return out.UserLimit, nil
	}, ctx)
	if err != nil {
		return nil, err
	}
	return v.(*int), nil
}

// GuestVisible implements ports.Authz (Community internal guest-visible check).
func (c *Client) GuestVisible(ctx context.Context, channels map[uuid.UUID]uuid.UUID) (map[uuid.UUID]bool, error) {
	type pair struct {
		ChannelID   uuid.UUID `json:"channel_id"`
		CommunityID uuid.UUID `json:"community_id"`
	}
	body := struct {
		Channels []pair `json:"channels"`
	}{}
	for ch, co := range channels {
		body.Channels = append(body.Channels, pair{ChannelID: ch, CommunityID: co})
	}
	var out struct {
		ChannelIDs []uuid.UUID `json:"channel_ids"`
	}
	if err := c.do(ctx, http.MethodPost, "/internal/v1/channels/guest-visible", body, &out); err != nil {
		return nil, err
	}
	res := make(map[uuid.UUID]bool, len(out.ChannelIDs))
	for _, id := range out.ChannelIDs {
		res[id] = true
	}
	return res, nil
}
