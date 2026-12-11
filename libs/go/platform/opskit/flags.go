package opskit

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/devcldkai229/glitch/libs/go/platform/obs"
	"github.com/devcldkai229/glitch/libs/go/platform/opsauth"
)

// Flag is one runtime override set in the operations center.
type Flag struct {
	Key       string          `json:"key"`
	ScopeType string          `json:"scope_type"`
	ScopeID   string          `json:"scope_id"`
	Value     json.RawMessage `json:"value"`
}

// flagTTL bounds how long a service obeys an old value.
const flagTTL = 10 * time.Second

// FlagCache reads the flags at most once per flagTTL, in the background
// after the first read. A failed read keeps the last known values (none at
// start: every switch is on), so the operations center being down never
// stops the product.
type FlagCache struct {
	Load func(ctx context.Context) ([]Flag, error)

	mu      sync.Mutex
	vals    map[string]json.RawMessage
	at      time.Time
	loading bool
}

// Reset reads the flags again at the next use.
func (c *FlagCache) Reset() {
	c.mu.Lock()
	c.at = time.Time{}
	c.mu.Unlock()
}

func (c *FlagCache) refresh(ctx context.Context) {
	ctx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	list, err := c.Load(ctx)
	c.mu.Lock()
	defer c.mu.Unlock()
	c.loading, c.at = false, time.Now()
	if err != nil {
		obs.Logf(ctx, "ops flags: keeping the last known values: %v", err)
		return
	}
	c.vals = make(map[string]json.RawMessage, len(list))
	for _, f := range list {
		if f.ScopeType == "global" {
			c.vals[f.Key] = f.Value
		}
	}
}

// Off reports whether an operator turned a global switch off.
func (c *FlagCache) Off(ctx context.Context, key string) bool {
	if c == nil || c.Load == nil {
		return false
	}
	c.mu.Lock()
	stale := time.Since(c.at) > flagTTL && !c.loading
	first := c.at.IsZero()
	if stale {
		c.loading = true
	}
	c.mu.Unlock()
	if stale {
		ctx := context.WithoutCancel(ctx)
		if first {
			c.refresh(ctx)
		} else {
			go c.refresh(ctx)
		}
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	return string(c.vals[key]) == "false"
}

// Gate answers 503 feature_disabled while the switch is off.
func (c *FlagCache) Gate(key string, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if c.Off(r.Context(), key) {
			opsauth.WriteError(w, http.StatusServiceUnavailable, "feature_disabled", "this feature is turned off for now")
			return
		}
		next.ServeHTTP(w, r)
	})
}

// GateRoutes puts switches in front of app: routes maps a mux pattern to
// the flag that turns it off. Without an ops realm nothing is gated.
func GateRoutes(cfg Config, app http.Handler, routes map[string]string) http.Handler {
	if cfg.Issuer == "" {
		return app
	}
	flags := &FlagCache{Load: httpFlags(cfg.IdentityURL, cfg.ServiceKey)}
	mux := http.NewServeMux()
	mux.Handle("/", app)
	for pattern, key := range routes {
		mux.Handle(pattern, flags.Gate(key, app))
	}
	return mux
}

// httpFlags reads GET /internal/v1/ops/flags of Identity.
func httpFlags(baseURL, key string) func(ctx context.Context) ([]Flag, error) {
	client := &http.Client{Timeout: 2 * time.Second}
	return func(ctx context.Context) ([]Flag, error) {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, strings.TrimRight(baseURL, "/")+"/internal/v1/ops/flags", nil)
		if err != nil {
			return nil, err
		}
		req.Header.Set("X-Glitch-Internal-Key", key)
		res, err := client.Do(req)
		if err != nil {
			return nil, err
		}
		defer res.Body.Close()
		if res.StatusCode != http.StatusOK {
			return nil, fmt.Errorf("status %d", res.StatusCode)
		}
		var out struct {
			Flags []Flag `json:"flags"`
		}
		err = json.NewDecoder(http.MaxBytesReader(nil, res.Body, 4<<20)).Decode(&out)
		return out.Flags, err
	}
}
