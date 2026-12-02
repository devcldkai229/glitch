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

	communityv1 "github.com/devcldkai229/glitch/services/messaging/internal/gen/community/v1"
	"github.com/devcldkai229/glitch/services/messaging/internal/ports"
	"github.com/google/uuid"

	"github.com/devcldkai229/glitch/libs/go/platform/obs"
	"golang.org/x/sync/errgroup"
	"golang.org/x/sync/singleflight"
)

var (
	// ErrUnavailable means Community could not be reached or returned 5xx.
	ErrUnavailable = errors.New("communityclient: unavailable")
	// ErrDenied means the check returned allowed=false (or 4xx that maps to deny).
	ErrDenied = errors.New("communityclient: denied")
)

// AuthzClient calls Community POST /internal/v1/authz/check with TTL cache.
type AuthzClient struct {
	BaseURL     string
	InternalKey string
	Client      *http.Client
	DefaultTTL  time.Duration
	// GRPC, when set, checks over gRPC (GL-ADR-027) instead of REST.
	GRPC communityv1.AuthzServiceClient
	// Breaker (optional) fails fast while Community is down (GL-ADR-049):
	// sends and reads answer 503 at once instead of each waiting the timeout.
	Breaker *obs.Breaker

	group singleflight.Group
	mu    sync.Mutex
	cache map[string]cacheEntry
}

type cacheEntry struct {
	Result    ports.AuthzResult
	ExpiresAt time.Time
}

type checkRequest struct {
	UserID    string   `json:"user_id"`
	ChannelID string   `json:"channel_id"`
	Need      []string `json:"need"`
}

type checkResponse struct {
	Allowed         bool    `json:"allowed"`
	CommunityID     *string `json:"community_id"`
	ChannelType     string  `json:"channel_type"`
	ChannelState    string  `json:"channel_state"`
	SlowmodeSeconds *int    `json:"slowmode_seconds"`
	MutedUntil      *string `json:"muted_until"`
	TTLMS           int     `json:"ttl_ms"`
}

// Check implements ports.AuthzChecker.
func (c *AuthzClient) Check(ctx context.Context, userID, channelID uuid.UUID, need []string) (ports.AuthzResult, error) {
	if c.BaseURL == "" || c.InternalKey == "" {
		return ports.AuthzResult{}, ErrUnavailable
	}
	needKey := normalizeNeed(need)
	key := userID.String() + "|" + channelID.String() + "|" + needKey
	c.mu.Lock()
	if e, ok := c.cache[key]; ok && time.Now().Before(e.ExpiresAt) {
		c.mu.Unlock()
		return e.Result, nil
	}
	c.mu.Unlock()

	v, err, _ := c.group.Do(key, func() (any, error) {
		// Shared by every waiter: detach from the first caller's cancellation.
		fctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), fetchTimeout)
		defer cancel()
		var e cacheEntry
		err := c.guard(fctx, func(ctx context.Context) error {
			var ferr error
			e, ferr = c.fetch(ctx, userID, channelID, need)
			return ferr
		})
		return e, err
	})
	if err != nil {
		return ports.AuthzResult{}, err
	}
	e := v.(cacheEntry)
	c.mu.Lock()
	if c.cache == nil || len(c.cache) >= maxAuthzEntries {
		c.cache = make(map[string]cacheEntry)
	}
	c.cache[key] = e
	c.mu.Unlock()
	return e.Result, nil
}

const (
	fetchTimeout = 5 * time.Second
	// maxBatch is Community #58's cap per request.
	maxBatch = 100
)

type checkBatchRequest struct {
	UserID     string   `json:"user_id"`
	ChannelIDs []string `json:"channel_ids"`
	Need       []string `json:"need"`
}

type checkBatchResponse struct {
	Items []struct {
		ChannelID string `json:"channel_id"`
		Allowed   bool   `json:"allowed"`
	} `json:"items"`
	TTLMS int `json:"ttl_ms"`
}

// CheckBatch implements ports.AuthzBatchChecker: cached decisions first, then the
// misses in chunks of 100 sent in parallel (one Community round trip per chunk).
// Any failure is ErrUnavailable; callers fail closed.
func (c *AuthzClient) CheckBatch(ctx context.Context, userID uuid.UUID, channelIDs []uuid.UUID, need []string) (map[uuid.UUID]bool, error) {
	if c.BaseURL == "" || c.InternalKey == "" {
		return nil, ErrUnavailable
	}
	needKey := normalizeNeed(need)
	out := make(map[uuid.UUID]bool, len(channelIDs))
	var misses []uuid.UUID
	now := time.Now()
	c.mu.Lock()
	for _, id := range channelIDs {
		if e, ok := c.cache[batchKey(userID, id, needKey)]; ok && now.Before(e.ExpiresAt) {
			out[id] = e.Result.Allowed
		} else {
			misses = append(misses, id)
		}
	}
	c.mu.Unlock()

	g, gctx := errgroup.WithContext(ctx)
	for start := 0; start < len(misses); start += maxBatch {
		chunk := misses[start:min(start+maxBatch, len(misses))]
		g.Go(func() error {
			var res checkBatchResponse
			err := c.guard(gctx, func(ctx context.Context) error {
				var ferr error
				res, ferr = c.fetchBatch(ctx, userID, chunk, need)
				return ferr
			})
			if err != nil {
				return err
			}
			ttl := c.DefaultTTL
			if res.TTLMS > 0 {
				ttl = time.Duration(res.TTLMS) * time.Millisecond
			}
			if ttl <= 0 {
				ttl = 5 * time.Second
			}
			exp := time.Now().Add(ttl)
			c.mu.Lock()
			if c.cache == nil || len(c.cache) >= maxAuthzEntries {
				c.cache = make(map[string]cacheEntry)
			}
			for _, it := range res.Items {
				id, err := uuid.Parse(it.ChannelID)
				if err != nil {
					continue
				}
				c.cache[batchKey(userID, id, needKey)] = cacheEntry{
					Result: ports.AuthzResult{Allowed: it.Allowed, TTL: ttl}, ExpiresAt: exp,
				}
				out[id] = it.Allowed // guarded by c.mu
			}
			c.mu.Unlock()
			return nil
		})
	}
	if err := g.Wait(); err != nil {
		return nil, err
	}
	return out, nil
}

func (c *AuthzClient) fetchBatch(ctx context.Context, userID uuid.UUID, ids []uuid.UUID, need []string) (checkBatchResponse, error) {
	if c.GRPC != nil {
		return c.fetchBatchGRPC(ctx, userID, ids, need)
	}
	client := c.Client
	if client == nil {
		client = &http.Client{Timeout: fetchTimeout}
	}
	body := checkBatchRequest{UserID: userID.String(), ChannelIDs: make([]string, len(ids)), Need: need}
	for i, id := range ids {
		body.ChannelIDs[i] = id.String()
	}
	payload, _ := json.Marshal(body)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.BaseURL+"/internal/v1/authz/check-batch", bytes.NewReader(payload))
	if err != nil {
		return checkBatchResponse{}, fmt.Errorf("%w: %v", ErrUnavailable, err)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Glitch-Internal-Key", c.InternalKey)
	resp, err := client.Do(req)
	if err != nil {
		return checkBatchResponse{}, fmt.Errorf("%w: %v", ErrUnavailable, err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 1<<16))
		return checkBatchResponse{}, fmt.Errorf("%w: check-batch status %d", ErrUnavailable, resp.StatusCode)
	}
	var out checkBatchResponse
	if err := json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&out); err != nil {
		return checkBatchResponse{}, fmt.Errorf("%w: decode", ErrUnavailable)
	}
	return out, nil
}

// InvalidateChannel drops cached entries for a channel (event-driven later).
func (c *AuthzClient) InvalidateChannel(channelID uuid.UUID) {
	c.mu.Lock()
	defer c.mu.Unlock()
	mid := "|" + channelID.String() + "|"
	for k := range c.cache {
		if strings.Contains(k, mid) {
			delete(c.cache, k)
		}
	}
}

// batchKey keys batch decisions apart from Check's: a batch item carries only
// allowed, while a Check result also carries the community, the channel state,
// slow mode and the caller's mute. Sharing one key let a Check after a batch
// return a result without them (no community: a 404 for a channel the caller
// moderates; no mute: a muted member could post).
func batchKey(userID, channelID uuid.UUID, needKey string) string {
	return "b|" + userID.String() + "|" + channelID.String() + "|" + needKey
}

// guard runs fn through the breaker when one is set; an open breaker is ErrUnavailable.
func (c *AuthzClient) guard(ctx context.Context, fn func(context.Context) error) error {
	if c.Breaker == nil {
		return fn(ctx)
	}
	err := c.Breaker.Do(ctx, fn)
	if errors.Is(err, obs.ErrOpen) {
		return fmt.Errorf("%w: %v", ErrUnavailable, err)
	}
	return err
}

func normalizeNeed(need []string) string {
	cp := append([]string(nil), need...)
	for i := range cp {
		cp[i] = strings.ToUpper(strings.TrimSpace(cp[i]))
	}
	sort.Strings(cp)
	return strings.Join(cp, ",")
}

func (c *AuthzClient) fetch(ctx context.Context, userID, channelID uuid.UUID, need []string) (cacheEntry, error) {
	if c.GRPC != nil {
		return c.fetchGRPC(ctx, userID, channelID, need)
	}
	client := c.Client
	if client == nil {
		client = &http.Client{Timeout: 5 * time.Second}
	}
	payload, _ := json.Marshal(checkRequest{
		UserID: userID.String(), ChannelID: channelID.String(), Need: need,
	})
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.BaseURL+"/internal/v1/authz/check", bytes.NewReader(payload))
	if err != nil {
		return cacheEntry{}, fmt.Errorf("%w: %v", ErrUnavailable, err)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Glitch-Internal-Key", c.InternalKey)

	resp, err := client.Do(req)
	if err != nil {
		return cacheEntry{}, fmt.Errorf("%w: %v", ErrUnavailable, err)
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return cacheEntry{}, fmt.Errorf("%w: %v", ErrUnavailable, err)
	}
	if resp.StatusCode >= 500 {
		return cacheEntry{}, fmt.Errorf("%w: status %d", ErrUnavailable, resp.StatusCode)
	}
	if resp.StatusCode != http.StatusOK {
		return cacheEntry{}, fmt.Errorf("%w: status %d", ErrUnavailable, resp.StatusCode)
	}
	var out checkResponse
	if err := json.Unmarshal(body, &out); err != nil {
		return cacheEntry{}, fmt.Errorf("%w: decode", ErrUnavailable)
	}
	ttl := c.DefaultTTL
	if ttl <= 0 {
		ttl = 5 * time.Second
	}
	if out.TTLMS > 0 {
		ttl = time.Duration(out.TTLMS) * time.Millisecond
	}
	res := ports.AuthzResult{
		Allowed:         out.Allowed,
		ChannelType:     out.ChannelType,
		ChannelState:    out.ChannelState,
		SlowmodeSeconds: out.SlowmodeSeconds,
		TTL:             ttl,
	}
	if out.CommunityID != nil && *out.CommunityID != "" {
		if id, err := uuid.Parse(*out.CommunityID); err == nil {
			res.CommunityID = id
		}
	}
	if out.MutedUntil != nil && *out.MutedUntil != "" {
		if t, err := time.Parse(time.RFC3339Nano, *out.MutedUntil); err == nil {
			res.MutedUntil = &t
		} else if t, err := time.Parse(time.RFC3339, *out.MutedUntil); err == nil {
			res.MutedUntil = &t
		}
	}
	return cacheEntry{Result: res, ExpiresAt: time.Now().Add(ttl)}, nil
}

// MemoryAuthz is an in-memory AuthzChecker for unit tests.
type MemoryAuthz struct {
	Results map[string]ports.AuthzResult
	// Lacking lists permission names the user does NOT hold on a channel (key
	// = Key(user, channel)); a request needing any of them is denied.
	Lacking map[string][]string
	Err     error
}

// Check implements ports.AuthzChecker.
func (m *MemoryAuthz) Check(_ context.Context, userID, channelID uuid.UUID, need []string) (ports.AuthzResult, error) {
	if m.Err != nil {
		return ports.AuthzResult{}, m.Err
	}
	key := userID.String() + "|" + channelID.String()
	r, ok := m.Results[key]
	if !ok {
		return ports.AuthzResult{Allowed: false}, nil
	}
	for _, lack := range m.Lacking[key] {
		for _, n := range need {
			if n == lack {
				r.Allowed = false
				return r, nil
			}
		}
	}
	return r, nil
}

// CheckBatch implements ports.AuthzBatchChecker from the same Results map.
func (m *MemoryAuthz) CheckBatch(ctx context.Context, userID uuid.UUID, ids []uuid.UUID, need []string) (map[uuid.UUID]bool, error) {
	if m.Err != nil {
		return nil, m.Err
	}
	out := make(map[uuid.UUID]bool, len(ids))
	for _, id := range ids {
		r, _ := m.Check(ctx, userID, id, need)
		out[id] = r.Allowed
	}
	return out, nil
}

// Key builds the MemoryAuthz map key.
func Key(userID, channelID uuid.UUID) string {
	return userID.String() + "|" + channelID.String()
}

// maxAuthzEntries caps the in-process authz cache (map restarts empty past it).
const maxAuthzEntries = 100_000

// fetchGRPC is #57 over gRPC; any RPC error is ErrUnavailable (fail closed).
func (c *AuthzClient) fetchGRPC(ctx context.Context, userID, channelID uuid.UUID, need []string) (cacheEntry, error) {
	cctx, cancel := context.WithTimeout(ctx, fetchTimeout)
	defer cancel()
	d, err := c.GRPC.Check(cctx, &communityv1.CheckRequest{UserId: userID.String(), ChannelId: channelID.String(), Need: need})
	if err != nil {
		return cacheEntry{}, fmt.Errorf("%w: grpc: %v", ErrUnavailable, err)
	}
	ttl := c.DefaultTTL
	if ttl <= 0 {
		ttl = 5 * time.Second
	}
	if d.GetTtlMs() > 0 {
		ttl = time.Duration(d.GetTtlMs()) * time.Millisecond
	}
	res := ports.AuthzResult{Allowed: d.GetAllowed(), ChannelType: d.GetChannelType(), ChannelState: d.GetChannelState(), TTL: ttl}
	if id, err := uuid.Parse(d.GetCommunityId()); err == nil {
		res.CommunityID = id
	}
	if d.SlowmodeSeconds != nil {
		v := int(d.GetSlowmodeSeconds())
		res.SlowmodeSeconds = &v
	}
	if d.MutedUntilUnixMs != nil {
		t := time.UnixMilli(d.GetMutedUntilUnixMs()).UTC()
		res.MutedUntil = &t
	}
	return cacheEntry{Result: res, ExpiresAt: time.Now().Add(ttl)}, nil
}

// fetchBatchGRPC is #58 over gRPC.
func (c *AuthzClient) fetchBatchGRPC(ctx context.Context, userID uuid.UUID, ids []uuid.UUID, need []string) (checkBatchResponse, error) {
	cctx, cancel := context.WithTimeout(ctx, fetchTimeout)
	defer cancel()
	req := &communityv1.CheckBatchRequest{UserId: userID.String(), Need: need, ChannelIds: make([]string, len(ids))}
	for i, id := range ids {
		req.ChannelIds[i] = id.String()
	}
	r, err := c.GRPC.CheckBatch(cctx, req)
	if err != nil {
		return checkBatchResponse{}, fmt.Errorf("%w: grpc: %v", ErrUnavailable, err)
	}
	out := checkBatchResponse{TTLMS: int(r.GetTtlMs())}
	for _, it := range r.GetItems() {
		out.Items = append(out.Items, struct {
			ChannelID string `json:"channel_id"`
			Allowed   bool   `json:"allowed"`
		}{ChannelID: it.GetChannelId(), Allowed: it.GetAllowed()})
	}
	return out, nil
}
