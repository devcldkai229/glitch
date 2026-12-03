// Package internalapi calls Identity and Community internal routes with the
// shared internal key. Every non-2xx or transport error is ErrUnavailable
// (callers fail closed). Short-lived caches bound the load of hot lists:
// decisions are cached for at most the TTL Community returns (5 s).
package internalapi

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/devcldkai229/glitch/services/publishing/internal/ports"
	"github.com/google/uuid"
	"golang.org/x/sync/singleflight"

	"github.com/devcldkai229/glitch/libs/go/platform/obs"
)

type client struct {
	base, key string
	http      *http.Client
}

// newClient guards each dependency with its own circuit breaker (GL-ADR-049).
func newClient(base, key, target string) client {
	return client{base: strings.TrimRight(base, "/"), key: key, http: obs.BreakerClient(3*time.Second, obs.NewBreaker("publishing", target))}
}

func (c client) do(ctx context.Context, method, path string, body, out any) (int, error) {
	if c.base == "" || c.key == "" {
		return 0, ports.ErrUnavailable
	}
	var rd io.Reader
	if body != nil {
		raw, err := json.Marshal(body)
		if err != nil {
			return 0, err
		}
		rd = bytes.NewReader(raw)
	}
	req, err := http.NewRequestWithContext(ctx, method, c.base+path, rd)
	if err != nil {
		return 0, fmt.Errorf("%w: %v", ports.ErrUnavailable, err)
	}
	req.Header.Set("X-Glitch-Internal-Key", c.key)
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := c.http.Do(req)
	if err != nil {
		return 0, fmt.Errorf("%w: %v", ports.ErrUnavailable, err)
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if resp.StatusCode == http.StatusNotFound {
		return resp.StatusCode, nil
	}
	if resp.StatusCode/100 != 2 {
		return resp.StatusCode, fmt.Errorf("%w: status %d", ports.ErrUnavailable, resp.StatusCode)
	}
	if out != nil {
		if err := json.Unmarshal(raw, out); err != nil {
			return resp.StatusCode, fmt.Errorf("%w: decode", ports.ErrUnavailable)
		}
	}
	return resp.StatusCode, nil
}

// ttlCache is a small mutex map with expiry (bounded by reset).
type ttlCache[V any] struct {
	mu  sync.Mutex
	m   map[string]ttlEntry[V]
	ttl time.Duration
}

type ttlEntry[V any] struct {
	v   V
	exp time.Time
}

func (c *ttlCache[V]) get(k string) (V, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	e, ok := c.m[k]
	if !ok || time.Now().After(e.exp) {
		var zero V
		return zero, false
	}
	return e.v, true
}

func (c *ttlCache[V]) put(k string, v V) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.m == nil || len(c.m) > 50_000 {
		c.m = make(map[string]ttlEntry[V], 1024)
	}
	c.m[k] = ttlEntry[V]{v: v, exp: time.Now().Add(c.ttl)}
}

// ---------------------------------------------------------------------------

// Identity implements ports.Users.
type Identity struct {
	c         client
	group     singleflight.Group
	users     ttlCache[resolved]
	friends   ttlCache[bool]
	followees ttlCache[[]uuid.UUID]
}

type resolved struct {
	id     uuid.UUID
	active bool
}

// NewIdentity builds the Identity client.
func NewIdentity(base, key string) *Identity {
	return &Identity{c: newClient(base, key, "identity"), users: ttlCache[resolved]{ttl: 60 * time.Second}, friends: ttlCache[bool]{ttl: 5 * time.Second},
		followees: ttlCache[[]uuid.UUID]{ttl: 30 * time.Second}}
}

// FollowingIDs pages GET /internal/users/{id}/following up to
// ports.MaxFollowees (cached 30 s per viewer). Visibility is still decided
// per Glint, so a stale entry never reveals anything.
func (i *Identity) FollowingIDs(ctx context.Context, viewer uuid.UUID) ([]uuid.UUID, error) {
	if v, ok := i.followees.get(viewer.String()); ok {
		return v, nil
	}
	out := []uuid.UUID{}
	cursor := ""
	for len(out) < ports.MaxFollowees {
		q := url.Values{"limit": {"50"}}
		if cursor != "" {
			q.Set("cursor", cursor)
		}
		var resp struct {
			UserIDs    []string `json:"user_ids"`
			NextCursor string   `json:"next_cursor"`
		}
		if _, err := i.c.do(ctx, http.MethodGet, "/internal/users/"+viewer.String()+"/following?"+q.Encode(), nil, &resp); err != nil {
			return nil, err
		}
		for _, s := range resp.UserIDs {
			if id, err := uuid.Parse(s); err == nil && len(out) < ports.MaxFollowees {
				out = append(out, id)
			}
		}
		if resp.NextCursor == "" || len(resp.UserIDs) == 0 {
			break
		}
		cursor = resp.NextCursor
	}
	i.followees.put(viewer.String(), out)
	return out, nil
}

// Resolve maps (issuer, subject) to an ACTIVE user id (cached 60 s).
func (i *Identity) Resolve(ctx context.Context, issuer, subject string) (uuid.UUID, error) {
	k := issuer + "\x00" + subject
	if r, ok := i.users.get(k); ok {
		if !r.active {
			return uuid.Nil, ports.ErrInactive
		}
		return r.id, nil
	}
	v, err, _ := i.group.Do(k, func() (any, error) {
		var out struct {
			ID     string `json:"id"`
			Status string `json:"status"`
		}
		q := url.Values{"issuer": {issuer}, "subject": {subject}}
		st, err := i.c.do(ctx, http.MethodGet, "/internal/users/by-oidc?"+q.Encode(), nil, &out)
		if err != nil {
			return resolved{}, err
		}
		if st == http.StatusNotFound {
			return resolved{}, nil
		}
		id, err := uuid.Parse(out.ID)
		if err != nil {
			return resolved{}, ports.ErrUnavailable
		}
		return resolved{id: id, active: out.Status == "ACTIVE"}, nil
	})
	if err != nil {
		return uuid.Nil, err
	}
	r := v.(resolved)
	i.users.put(k, r)
	if !r.active {
		return uuid.Nil, ports.ErrInactive
	}
	return r.id, nil
}

func strs(ids []uuid.UUID) []string {
	out := make([]string, len(ids))
	for i, id := range ids {
		out[i] = id.String()
	}
	return out
}

func idset(in []string) map[uuid.UUID]bool {
	out := make(map[uuid.UUID]bool, len(in))
	for _, s := range in {
		if id, err := uuid.Parse(s); err == nil {
			out[id] = true
		}
	}
	return out
}

// Blocked asks POST /internal/users/blocks/check (≤ 500 per call).
func (i *Identity) Blocked(ctx context.Context, actor uuid.UUID, users []uuid.UUID) (map[uuid.UUID]bool, error) {
	out := map[uuid.UUID]bool{}
	for start := 0; start < len(users); start += 500 {
		part := users[start:min(start+500, len(users))]
		var resp struct {
			BlockedBy []string `json:"blocked_by"`
			Blocking  []string `json:"blocking"`
		}
		st, err := i.c.do(ctx, http.MethodPost, "/internal/users/blocks/check", map[string]any{"actor_id": actor.String(), "user_ids": strs(part)}, &resp)
		if err != nil {
			return nil, err
		}
		if st == http.StatusNotFound {
			return nil, ports.ErrUnavailable
		}
		for id := range idset(resp.BlockedBy) {
			out[id] = true
		}
		for id := range idset(resp.Blocking) {
			out[id] = true
		}
	}
	return out, nil
}

// Following asks POST /internal/users/follows/check (GL-ADR-039).
func (i *Identity) Following(ctx context.Context, viewer uuid.UUID, authors []uuid.UUID) (map[uuid.UUID]bool, error) {
	out := map[uuid.UUID]bool{}
	for start := 0; start < len(authors); start += 500 {
		part := authors[start:min(start+500, len(authors))]
		var resp struct {
			Following []string `json:"following"`
		}
		if _, err := i.c.do(ctx, http.MethodPost, "/internal/users/follows/check", map[string]any{"viewer_id": viewer.String(), "user_ids": strs(part)}, &resp); err != nil {
			return nil, err
		}
		for id := range idset(resp.Following) {
			out[id] = true
		}
	}
	return out, nil
}

// Friends asks POST /internal/users/dm-eligibility (its `friends` flag).
func (i *Identity) Friends(ctx context.Context, a, b uuid.UUID) (bool, error) {
	k := a.String() + b.String()
	if v, ok := i.friends.get(k); ok {
		return v, nil
	}
	var resp struct {
		Friends bool `json:"friends"`
	}
	if _, err := i.c.do(ctx, http.MethodPost, "/internal/users/dm-eligibility", map[string]any{"sender_id": a.String(), "recipient_id": b.String()}, &resp); err != nil {
		return false, err
	}
	i.friends.put(k, resp.Friends)
	return resp.Friends, nil
}

// ---------------------------------------------------------------------------

// Community implements ports.Communities.
type Community struct {
	c        client
	member   ttlCache[bool]
	channels ttlCache[ports.ChannelDecision]
	public   ttlCache[bool]
	trending ttlCache[[]uuid.UUID]
}

// NewCommunity builds the Community client.
func NewCommunity(base, key string) *Community {
	return &Community{c: newClient(base, key, "community"),
		member: ttlCache[bool]{ttl: 5 * time.Second}, channels: ttlCache[ports.ChannelDecision]{ttl: 5 * time.Second},
		public: ttlCache[bool]{ttl: 30 * time.Second}, trending: ttlCache[[]uuid.UUID]{ttl: 30 * time.Second}}
}

func needKey(need []string) string { return strings.Join(need, ",") }

// Channels asks POST /internal/v1/authz/check-batch (≤ 100 channels).
func (c *Community) Channels(ctx context.Context, user uuid.UUID, channels []uuid.UUID, need []string) (map[uuid.UUID]ports.ChannelDecision, error) {
	out := make(map[uuid.UUID]ports.ChannelDecision, len(channels))
	var miss []uuid.UUID
	nk := needKey(need)
	for _, ch := range channels {
		if d, ok := c.channels.get(user.String() + ch.String() + nk); ok {
			out[ch] = d
		} else {
			miss = append(miss, ch)
		}
	}
	if len(miss) == 0 {
		return out, nil
	}
	var resp struct {
		Items []struct {
			ChannelID   string `json:"channel_id"`
			Allowed     bool   `json:"allowed"`
			CommunityID string `json:"community_id"`
		} `json:"items"`
	}
	if _, err := c.c.do(ctx, http.MethodPost, "/internal/v1/authz/check-batch", map[string]any{
		"user_id": user.String(), "channel_ids": strs(miss), "need": need}, &resp); err != nil {
		return nil, err
	}
	for _, it := range resp.Items {
		ch, err := uuid.Parse(it.ChannelID)
		if err != nil {
			continue
		}
		d := ports.ChannelDecision{Allowed: it.Allowed}
		if cid, err := uuid.Parse(it.CommunityID); err == nil {
			d.CommunityID = cid
		}
		out[ch] = d
		c.channels.put(user.String()+ch.String()+nk, d)
	}
	return out, nil
}

// Community asks POST /internal/v1/authz/community-check.
func (c *Community) Community(ctx context.Context, user, community uuid.UUID, need []string) (bool, error) {
	k := user.String() + community.String() + needKey(need)
	if v, ok := c.member.get(k); ok {
		return v, nil
	}
	if need == nil {
		need = []string{}
	}
	var resp struct {
		Allowed      bool    `json:"allowed"`
		MemberStatus *string `json:"member_status"`
	}
	if _, err := c.c.do(ctx, http.MethodPost, "/internal/v1/authz/community-check", map[string]any{
		"user_id": user.String(), "community_id": community.String(), "need": need}, &resp); err != nil {
		return false, err
	}
	ok := resp.Allowed && resp.MemberStatus != nil && *resp.MemberStatus == "ACTIVE"
	c.member.put(k, ok)
	return ok, nil
}

// Readable asks POST /internal/v1/channels/readable.
func (c *Community) Readable(ctx context.Context, user, community uuid.UUID, category *uuid.UUID) ([]uuid.UUID, error) {
	body := map[string]any{"user_id": user.String(), "community_id": community.String()}
	if category != nil {
		body["category_id"] = category.String()
	}
	var resp struct {
		ChannelIDs []string `json:"channel_ids"`
	}
	if _, err := c.c.do(ctx, http.MethodPost, "/internal/v1/channels/readable", body, &resp); err != nil {
		return nil, err
	}
	out := make([]uuid.UUID, 0, len(resp.ChannelIDs))
	for _, s := range resp.ChannelIDs {
		if id, err := uuid.Parse(s); err == nil {
			out = append(out, id)
		}
	}
	return out, nil
}

// TrendingGlints asks GET /internal/v1/discovery/trending-glints (cached 30 s:
// the ranking changes slowly and every viewer shares it).
func (c *Community) TrendingGlints(ctx context.Context, limit int) ([]uuid.UUID, error) {
	k := strconv.Itoa(limit)
	if v, ok := c.trending.get(k); ok {
		return v, nil
	}
	var resp struct {
		GlintIDs []string `json:"glint_ids"`
	}
	if _, err := c.c.do(ctx, http.MethodGet, "/internal/v1/discovery/trending-glints?limit="+k, nil, &resp); err != nil {
		return nil, err
	}
	out := make([]uuid.UUID, 0, len(resp.GlintIDs))
	for _, s := range resp.GlintIDs {
		if id, err := uuid.Parse(s); err == nil {
			out = append(out, id)
		}
	}
	c.trending.put(k, out)
	return out, nil
}

// Public asks POST /internal/v1/communities/public (cached 30 s).
func (c *Community) Public(ctx context.Context, communities []uuid.UUID) (map[uuid.UUID]bool, error) {
	out := map[uuid.UUID]bool{}
	var miss []uuid.UUID
	for _, id := range communities {
		if v, ok := c.public.get(id.String()); ok {
			out[id] = v
		} else {
			miss = append(miss, id)
		}
	}
	for start := 0; start < len(miss); start += 200 {
		part := miss[start:min(start+200, len(miss))]
		var resp struct {
			CommunityIDs []string `json:"community_ids"`
		}
		if _, err := c.c.do(ctx, http.MethodPost, "/internal/v1/communities/public", map[string]any{"community_ids": strs(part)}, &resp); err != nil {
			return nil, err
		}
		pub := idset(resp.CommunityIDs)
		for _, id := range part {
			out[id] = pub[id]
			c.public.put(id.String(), pub[id])
		}
	}
	return out, nil
}
