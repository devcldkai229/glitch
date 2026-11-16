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

	"github.com/devcldkai229/glitch/services/messaging/internal/ports"
	"github.com/google/uuid"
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
		return c.fetch(ctx, userID, channelID, need)
	})
	if err != nil {
		return ports.AuthzResult{}, err
	}
	e := v.(cacheEntry)
	c.mu.Lock()
	if c.cache == nil {
		c.cache = make(map[string]cacheEntry)
	}
	c.cache[key] = e
	c.mu.Unlock()
	return e.Result, nil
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

func normalizeNeed(need []string) string {
	cp := append([]string(nil), need...)
	for i := range cp {
		cp[i] = strings.ToUpper(strings.TrimSpace(cp[i]))
	}
	sort.Strings(cp)
	return strings.Join(cp, ",")
}

func (c *AuthzClient) fetch(ctx context.Context, userID, channelID uuid.UUID, need []string) (cacheEntry, error) {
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
	Err     error
}

// Check implements ports.AuthzChecker.
func (m *MemoryAuthz) Check(_ context.Context, userID, channelID uuid.UUID, _ []string) (ports.AuthzResult, error) {
	if m.Err != nil {
		return ports.AuthzResult{}, m.Err
	}
	key := userID.String() + "|" + channelID.String()
	if r, ok := m.Results[key]; ok {
		return r, nil
	}
	return ports.AuthzResult{Allowed: false}, nil
}

// Key builds the MemoryAuthz map key.
func Key(userID, channelID uuid.UUID) string {
	return userID.String() + "|" + channelID.String()
}
