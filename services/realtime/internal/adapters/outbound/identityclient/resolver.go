package identityclient

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"sync"
	"time"

	identityv1 "github.com/devcldkai229/glitch/services/realtime/internal/gen/identity/v1"
	"github.com/devcldkai229/glitch/services/realtime/internal/ports"
	"github.com/google/uuid"
	"golang.org/x/sync/singleflight"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

// Errors are the ports sentinels so use cases never import this adapter.
var (
	// ErrUnavailable means Identity could not be reached or returned a non-success status.
	ErrUnavailable = ports.ErrUnavailable
	// ErrNotFound means no profile for the OIDC pair; for Realtime that is an inactive actor.
	ErrNotFound = fmt.Errorf("%w: no profile for subject", ports.ErrInactive)
	// ErrInactive means the account exists but status ≠ ACTIVE.
	ErrInactive = ports.ErrInactive
)

// Resolver resolves (issuer, subject) via Identity GET /internal/users/by-oidc
// with an in-process TTL cache and singleflight.
type Resolver struct {
	BaseURL     string
	InternalKey string
	Client      *http.Client
	TTL         time.Duration
	// GRPC, when set, resolves over gRPC (GL-ADR-027) instead of REST.
	GRPC identityv1.UsersServiceClient

	group singleflight.Group
	mu    sync.Mutex
	cache map[string]cacheEntry
}

type cacheEntry struct {
	UserID    uuid.UUID
	Status    string
	ExpiresAt time.Time
}

type byOIDCResponse struct {
	ID     string `json:"id"`
	Status string `json:"status"`
}

// Resolve returns the Identity user id when status is ACTIVE.
func (r *Resolver) Resolve(ctx context.Context, issuer, subject string) (uuid.UUID, string, error) {
	if r.BaseURL == "" || r.InternalKey == "" {
		return uuid.Nil, "", ErrUnavailable
	}
	key := issuer + "\x00" + subject
	r.mu.Lock()
	if e, ok := r.cache[key]; ok && time.Now().Before(e.ExpiresAt) {
		r.mu.Unlock()
		if e.Status != "ACTIVE" {
			return e.UserID, e.Status, ErrInactive
		}
		return e.UserID, e.Status, nil
	}
	r.mu.Unlock()

	v, err, _ := r.group.Do(key, func() (any, error) {
		return r.fetch(ctx, issuer, subject)
	})
	if err != nil {
		return uuid.Nil, "", err
	}
	e := v.(cacheEntry)
	r.mu.Lock()
	// Bounded: past maxResolverEntries the map restarts empty (entries are short-lived).
	if r.cache == nil || len(r.cache) >= maxResolverEntries {
		r.cache = make(map[string]cacheEntry)
	}
	r.cache[key] = e
	r.mu.Unlock()
	if e.Status != "ACTIVE" {
		return e.UserID, e.Status, ErrInactive
	}
	return e.UserID, e.Status, nil
}

func (r *Resolver) fetch(ctx context.Context, issuer, subject string) (cacheEntry, error) {
	client := r.Client
	if client == nil {
		client = &http.Client{Timeout: 5 * time.Second}
	}
	ttl := r.TTL
	if ttl <= 0 {
		ttl = 60 * time.Second
	}
	if r.GRPC != nil {
		return r.fetchGRPC(ctx, issuer, subject, ttl)
	}
	u, err := url.Parse(r.BaseURL)
	if err != nil {
		return cacheEntry{}, fmt.Errorf("%w: bad base url", ErrUnavailable)
	}
	u.Path = "/internal/users/by-oidc"
	q := u.Query()
	q.Set("issuer", issuer)
	q.Set("subject", subject)
	u.RawQuery = q.Encode()

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
	if err != nil {
		return cacheEntry{}, fmt.Errorf("%w: %v", ErrUnavailable, err)
	}
	req.Header.Set("X-Glitch-Internal-Key", r.InternalKey)

	resp, err := client.Do(req)
	if err != nil {
		return cacheEntry{}, fmt.Errorf("%w: %v", ErrUnavailable, err)
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return cacheEntry{}, fmt.Errorf("%w: %v", ErrUnavailable, err)
	}
	switch resp.StatusCode {
	case http.StatusOK:
		var out byOIDCResponse
		if err := json.Unmarshal(body, &out); err != nil {
			return cacheEntry{}, fmt.Errorf("%w: decode", ErrUnavailable)
		}
		id, err := uuid.Parse(out.ID)
		if err != nil || out.Status == "" {
			return cacheEntry{}, fmt.Errorf("%w: bad payload", ErrUnavailable)
		}
		return cacheEntry{UserID: id, Status: out.Status, ExpiresAt: time.Now().Add(ttl)}, nil
	case http.StatusNotFound:
		return cacheEntry{}, ErrNotFound
	default:
		return cacheEntry{}, fmt.Errorf("%w: status %d", ErrUnavailable, resp.StatusCode)
	}
}

// MemoryResolver is an in-memory UserResolver for unit tests (no network).
type MemoryResolver struct {
	Users map[string]struct {
		ID     uuid.UUID
		Status string
	}
	Err error
}

// Resolve implements ports.UserResolver.
func (m *MemoryResolver) Resolve(_ context.Context, issuer, subject string) (uuid.UUID, string, error) {
	if m.Err != nil {
		return uuid.Nil, "", m.Err
	}
	key := issuer + "\x00" + subject
	u, ok := m.Users[key]
	if !ok {
		return uuid.Nil, "", ErrNotFound
	}
	if u.Status != "ACTIVE" {
		return u.ID, u.Status, ErrInactive
	}
	return u.ID, u.Status, nil
}

// Key builds the cache/map key for tests.
func Key(issuer, subject string) string {
	return issuer + "\x00" + subject
}

// maxResolverEntries caps the in-process resolver cache.
const maxResolverEntries = 50_000

// fetchGRPC is fetch over gRPC: NotFound maps to ErrNotFound, anything else
// is ErrUnavailable (fail closed).
func (r *Resolver) fetchGRPC(ctx context.Context, issuer, subject string, ttl time.Duration) (cacheEntry, error) {
	cctx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	out, err := r.GRPC.ResolveByOIDC(cctx, &identityv1.ResolveByOIDCRequest{Issuer: issuer, Subject: subject})
	if status.Code(err) == codes.NotFound {
		return cacheEntry{}, ErrNotFound
	}
	if err != nil {
		return cacheEntry{}, fmt.Errorf("%w: grpc: %v", ErrUnavailable, status.Code(err))
	}
	id, perr := uuid.Parse(out.GetId())
	if perr != nil {
		return cacheEntry{}, fmt.Errorf("%w: bad payload", ErrUnavailable)
	}
	return cacheEntry{UserID: id, Status: out.GetStatus(), ExpiresAt: time.Now().Add(ttl)}, nil
}
