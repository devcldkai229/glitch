// Package identityclient resolves a verified (issuer, subject) to an ACTIVE
// Identity user id via GET /internal/users/by-oidc, cached 60s.
package identityclient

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

	"github.com/devcldkai229/glitch/services/cosmetics/internal/ports"
	"github.com/google/uuid"
	"golang.org/x/sync/singleflight"
)

// ErrUnavailable: Identity could not answer (callers fail closed).
var ErrUnavailable = errors.New("identityclient: unavailable")

// Resolver implements ports.UserResolver.
type Resolver struct {
	BaseURL     string
	InternalKey string
	HTTP        *http.Client
	TTL         time.Duration

	group singleflight.Group
	mu    sync.Mutex
	cache map[string]cached
}

type cached struct {
	id      uuid.UUID
	active  bool
	expires time.Time
}

// Resolve returns the user id of an ACTIVE account.
func (r *Resolver) Resolve(ctx context.Context, issuer, subject string) (uuid.UUID, error) {
	key := issuer + "\x00" + subject
	r.mu.Lock()
	if c, ok := r.cache[key]; ok && time.Now().Before(c.expires) {
		r.mu.Unlock()
		if !c.active {
			return uuid.Nil, ports.ErrInactive
		}
		return c.id, nil
	}
	r.mu.Unlock()
	v, err, _ := r.group.Do(key, func() (any, error) {
		fctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 4*time.Second)
		defer cancel()
		return r.fetch(fctx, issuer, subject)
	})
	if err != nil {
		return uuid.Nil, err
	}
	c := v.(cached)
	r.mu.Lock()
	if r.cache == nil || len(r.cache) > 50_000 {
		r.cache = make(map[string]cached, 1024)
	}
	r.cache[key] = c
	r.mu.Unlock()
	if !c.active {
		return uuid.Nil, ports.ErrInactive
	}
	return c.id, nil
}

func (r *Resolver) fetch(ctx context.Context, issuer, subject string) (cached, error) {
	if r.BaseURL == "" || r.InternalKey == "" {
		return cached{}, ErrUnavailable
	}
	ttl := r.TTL
	if ttl <= 0 {
		ttl = 60 * time.Second
	}
	q := url.Values{"issuer": {issuer}, "subject": {subject}}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, strings.TrimRight(r.BaseURL, "/")+"/internal/users/by-oidc?"+q.Encode(), nil)
	if err != nil {
		return cached{}, fmt.Errorf("%w: %v", ErrUnavailable, err)
	}
	req.Header.Set("X-Glitch-Internal-Key", r.InternalKey)
	hc := r.HTTP
	if hc == nil {
		hc = &http.Client{Timeout: 4 * time.Second}
	}
	resp, err := hc.Do(req)
	if err != nil {
		return cached{}, fmt.Errorf("%w: %v", ErrUnavailable, err)
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 64<<10))
	switch resp.StatusCode {
	case http.StatusOK:
		var out struct {
			ID     string `json:"id"`
			Status string `json:"status"`
		}
		if err := json.Unmarshal(body, &out); err != nil {
			return cached{}, fmt.Errorf("%w: decode", ErrUnavailable)
		}
		id, err := uuid.Parse(out.ID)
		if err != nil {
			return cached{}, fmt.Errorf("%w: bad id", ErrUnavailable)
		}
		return cached{id: id, active: out.Status == "ACTIVE", expires: time.Now().Add(ttl)}, nil
	case http.StatusNotFound:
		return cached{active: false, expires: time.Now().Add(10 * time.Second)}, nil
	default:
		return cached{}, fmt.Errorf("%w: status %d", ErrUnavailable, resp.StatusCode)
	}
}
