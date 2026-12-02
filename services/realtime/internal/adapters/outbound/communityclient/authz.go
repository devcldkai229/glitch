// Package communityclient calls Community internal authz (#58 check-batch).
package communityclient

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"sync"
	"time"

	communityv1 "github.com/devcldkai229/glitch/services/realtime/internal/gen/community/v1"
	"github.com/devcldkai229/glitch/services/realtime/internal/ports"
	"github.com/google/uuid"

	"github.com/devcldkai229/glitch/libs/go/platform/obs"
)

// subscribeNeed: receiving channel events is reading the channel's history.
var subscribeNeed = []string{"VIEW_CHANNEL", "READ_HISTORY"}

const (
	maxBatch        = 100
	maxCacheEntries = 100_000
)

// BatchAuthz implements ports.Authorizer with a per-(user, channel) TTL cache.
// Cache misses of one call go to Community in a single request.
type BatchAuthz struct {
	BaseURL     string
	InternalKey string
	Client      *http.Client
	DefaultTTL  time.Duration
	Now         func() time.Time
	// GRPC, when set, checks over gRPC (GL-ADR-027) instead of REST.
	GRPC communityv1.AuthzServiceClient
	// Breaker (optional) fails fast while Community is down (GL-ADR-049):
	// subscriptions are refused at once instead of each waiting the timeout.
	Breaker *obs.Breaker

	mu    sync.Mutex
	cache map[cacheKey]cacheEntry
}

var _ ports.Authorizer = (*BatchAuthz)(nil)

type cacheKey struct {
	user, channel uuid.UUID
}

type cacheEntry struct {
	allowed bool
	expires time.Time
}

type batchRequest struct {
	UserID     string   `json:"user_id"`
	ChannelIDs []string `json:"channel_ids"`
	Need       []string `json:"need"`
}

type batchResponse struct {
	Items []struct {
		ChannelID string `json:"channel_id"`
		Allowed   bool   `json:"allowed"`
	} `json:"items"`
	TTLMS int `json:"ttl_ms"`
}

// CheckBatch returns allowed per channel; any failure is ports.ErrUnavailable (callers deny).
func (a *BatchAuthz) CheckBatch(ctx context.Context, userID uuid.UUID, channelIDs []uuid.UUID) (map[uuid.UUID]bool, error) {
	if len(channelIDs) > maxBatch {
		return nil, fmt.Errorf("communityclient: batch of %d exceeds %d", len(channelIDs), maxBatch)
	}
	now := a.now()
	out := make(map[uuid.UUID]bool, len(channelIDs))
	var misses []uuid.UUID
	a.mu.Lock()
	for _, id := range channelIDs {
		if e, ok := a.cache[cacheKey{userID, id}]; ok && now.Before(e.expires) {
			out[id] = e.allowed
		} else {
			misses = append(misses, id)
		}
	}
	a.mu.Unlock()
	if len(misses) == 0 {
		return out, nil
	}

	var resp batchResponse
	err := a.guard(ctx, func(ctx context.Context) error {
		var ferr error
		resp, ferr = a.fetch(ctx, userID, misses)
		return ferr
	})
	if err != nil {
		return nil, err
	}
	ttl := a.DefaultTTL
	if resp.TTLMS > 0 {
		ttl = time.Duration(resp.TTLMS) * time.Millisecond
	}
	if ttl <= 0 {
		ttl = 5 * time.Second
	}
	expires := now.Add(ttl)
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.cache == nil || len(a.cache) > maxCacheEntries {
		a.cache = make(map[cacheKey]cacheEntry, len(misses))
	}
	for _, it := range resp.Items {
		id, err := uuid.Parse(it.ChannelID)
		if err != nil {
			continue
		}
		out[id] = it.Allowed
		a.cache[cacheKey{userID, id}] = cacheEntry{allowed: it.Allowed, expires: expires}
	}
	return out, nil
}

// guard runs fn through the breaker when one is set; an open breaker is ErrUnavailable.
func (a *BatchAuthz) guard(ctx context.Context, fn func(context.Context) error) error {
	if a.Breaker == nil {
		return fn(ctx)
	}
	err := a.Breaker.Do(ctx, fn)
	if errors.Is(err, obs.ErrOpen) {
		return fmt.Errorf("%w: %v", ports.ErrUnavailable, err)
	}
	return err
}

func (a *BatchAuthz) fetch(ctx context.Context, userID uuid.UUID, ids []uuid.UUID) (batchResponse, error) {
	if a.GRPC != nil {
		return a.fetchGRPC(ctx, userID, ids)
	}
	if a.BaseURL == "" || a.InternalKey == "" {
		return batchResponse{}, fmt.Errorf("%w: community internal not configured", ports.ErrUnavailable)
	}
	body := batchRequest{UserID: userID.String(), ChannelIDs: make([]string, len(ids)), Need: subscribeNeed}
	for i, id := range ids {
		body.ChannelIDs[i] = id.String()
	}
	raw, err := json.Marshal(body)
	if err != nil {
		return batchResponse{}, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, a.BaseURL+"/internal/v1/authz/check-batch", bytes.NewReader(raw))
	if err != nil {
		return batchResponse{}, fmt.Errorf("%w: %v", ports.ErrUnavailable, err)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Glitch-Internal-Key", a.InternalKey)
	client := a.Client
	if client == nil {
		client = &http.Client{Timeout: 5 * time.Second}
	}
	res, err := client.Do(req)
	if err != nil {
		return batchResponse{}, fmt.Errorf("%w: %v", ports.ErrUnavailable, err)
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		_, _ = io.Copy(io.Discard, io.LimitReader(res.Body, 1<<16))
		return batchResponse{}, fmt.Errorf("%w: check-batch status %d", ports.ErrUnavailable, res.StatusCode)
	}
	var out batchResponse
	if err := json.NewDecoder(io.LimitReader(res.Body, 1<<20)).Decode(&out); err != nil {
		return batchResponse{}, fmt.Errorf("%w: decode: %v", ports.ErrUnavailable, err)
	}
	return out, nil
}

func (a *BatchAuthz) now() time.Time {
	if a.Now != nil {
		return a.Now()
	}
	return time.Now()
}

// MemoryAuthz is a test double: Allowed[channel] decides (set before use);
// SetErr forces failure. Safe for concurrent use.
type MemoryAuthz struct {
	mu      sync.Mutex
	Allowed map[uuid.UUID]bool
	Members map[uuid.UUID]bool
	err     error
	calls   int
}

// SetErr makes subsequent calls fail with err (nil restores).
func (m *MemoryAuthz) SetErr(err error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.err = err
}

// Calls is the number of CheckBatch calls so far.
func (m *MemoryAuthz) Calls() int {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.calls
}

// CheckBatch implements ports.Authorizer.
func (m *MemoryAuthz) CheckBatch(_ context.Context, _ uuid.UUID, ids []uuid.UUID) (map[uuid.UUID]bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.calls++
	if m.err != nil {
		return nil, m.err
	}
	out := make(map[uuid.UUID]bool, len(ids))
	for _, id := range ids {
		out[id] = m.Allowed[id]
	}
	return out, nil
}

// Invalidate implements ports.Authorizer.
func (a *BatchAuthz) Invalidate(userID uuid.UUID) {
	a.mu.Lock()
	defer a.mu.Unlock()
	for k := range a.cache {
		if k.user == userID {
			delete(a.cache, k)
		}
	}
}

// CommunityMember implements ports.Authorizer via #65 (not cached: it gates
// one subscription per community and runs again on every permission change).
func (a *BatchAuthz) CommunityMember(ctx context.Context, userID, communityID uuid.UUID) (bool, error) {
	if a.GRPC != nil {
		r, err := a.GRPC.CommunityCheck(ctx, &communityv1.CommunityCheckRequest{UserId: userID.String(), CommunityId: communityID.String()})
		if err != nil {
			return false, fmt.Errorf("%w: grpc: %v", ports.ErrUnavailable, err)
		}
		return r.GetAllowed(), nil
	}
	if a.BaseURL == "" || a.InternalKey == "" {
		return false, fmt.Errorf("%w: community internal not configured", ports.ErrUnavailable)
	}
	raw, _ := json.Marshal(map[string]any{"user_id": userID.String(), "community_id": communityID.String(), "need": []string{}})
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, a.BaseURL+"/internal/v1/authz/community-check", bytes.NewReader(raw))
	if err != nil {
		return false, fmt.Errorf("%w: %v", ports.ErrUnavailable, err)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Glitch-Internal-Key", a.InternalKey)
	client := a.Client
	if client == nil {
		client = &http.Client{Timeout: 5 * time.Second}
	}
	res, err := client.Do(req)
	if err != nil {
		return false, fmt.Errorf("%w: %v", ports.ErrUnavailable, err)
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		_, _ = io.Copy(io.Discard, io.LimitReader(res.Body, 1<<16))
		return false, fmt.Errorf("%w: community-check status %d", ports.ErrUnavailable, res.StatusCode)
	}
	var out struct {
		Allowed bool `json:"allowed"`
	}
	if err := json.NewDecoder(io.LimitReader(res.Body, 1<<16)).Decode(&out); err != nil {
		return false, fmt.Errorf("%w: decode: %v", ports.ErrUnavailable, err)
	}
	return out.Allowed, nil
}

// CommunityMember implements ports.Authorizer: Members[community] decides.
func (m *MemoryAuthz) CommunityMember(_ context.Context, _, communityID uuid.UUID) (bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.calls++
	if m.err != nil {
		return false, m.err
	}
	return m.Members[communityID], nil
}

// Invalidate implements ports.Authorizer.
func (m *MemoryAuthz) Invalidate(uuid.UUID) {}

// SetAllowed changes one channel decision (safe for concurrent use).
func (m *MemoryAuthz) SetAllowed(channelID uuid.UUID, allowed bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.Allowed[channelID] = allowed
}

// SetMember changes one community decision (safe for concurrent use).
func (m *MemoryAuthz) SetMember(communityID uuid.UUID, member bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.Members == nil {
		m.Members = map[uuid.UUID]bool{}
	}
	m.Members[communityID] = member
}

// fetchGRPC is #58 over gRPC; any RPC error is ErrUnavailable (callers deny).
func (a *BatchAuthz) fetchGRPC(ctx context.Context, userID uuid.UUID, ids []uuid.UUID) (batchResponse, error) {
	req := &communityv1.CheckBatchRequest{UserId: userID.String(), Need: subscribeNeed, ChannelIds: make([]string, len(ids))}
	for i, id := range ids {
		req.ChannelIds[i] = id.String()
	}
	r, err := a.GRPC.CheckBatch(ctx, req)
	if err != nil {
		return batchResponse{}, fmt.Errorf("%w: grpc: %v", ports.ErrUnavailable, err)
	}
	out := batchResponse{TTLMS: int(r.GetTtlMs())}
	for _, it := range r.GetItems() {
		out.Items = append(out.Items, struct {
			ChannelID string `json:"channel_id"`
			Allowed   bool   `json:"allowed"`
		}{ChannelID: it.GetChannelId(), Allowed: it.GetAllowed()})
	}
	return out, nil
}
