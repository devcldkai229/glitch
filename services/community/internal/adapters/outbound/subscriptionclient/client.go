// Package subscriptionclient resolves plan entitlements from Subscription
// (#13, the authority for plan limits). Writes call it directly (no cache,
// subscription-api-plan §4.1); any failure is ErrUnavailable and callers
// fail closed.
package subscriptionclient

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"time"

	"github.com/devcldkai229/glitch/services/community/internal/ports"
	"github.com/google/uuid"
)

// ErrUnavailable means Subscription could not answer.
var ErrUnavailable = errors.New("subscriptionclient: unavailable")

// Client calls POST /internal/v1/entitlements/resolve.
type Client struct {
	BaseURL     string
	InternalKey string
	HTTP        *http.Client
}

var _ ports.Entitlements = (*Client)(nil)

// Feature resolves one feature for a subscriber.
func (c *Client) Feature(ctx context.Context, subscriberType string, subscriberID uuid.UUID, feature string) (ports.Entitlement, error) {
	if c == nil || c.BaseURL == "" || c.InternalKey == "" {
		return ports.Entitlement{}, ErrUnavailable
	}
	hc := c.HTTP
	if hc == nil {
		hc = &http.Client{Timeout: 3 * time.Second}
	}
	body, _ := json.Marshal(map[string]any{"subscriber_type": subscriberType, "subscriber_id": subscriberID, "features": []string{feature}})
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.BaseURL+"/internal/v1/entitlements/resolve", bytes.NewReader(body))
	if err != nil {
		return ports.Entitlement{}, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Glitch-Internal-Key", c.InternalKey)
	resp, err := hc.Do(req)
	if err != nil {
		return ports.Entitlement{}, fmt.Errorf("%w: %v", ErrUnavailable, err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 4096))
		return ports.Entitlement{}, fmt.Errorf("%w: status %d", ErrUnavailable, resp.StatusCode)
	}
	var out struct {
		Features map[string]struct {
			Allowed bool   `json:"allowed"`
			Limit   *int64 `json:"limit"`
		} `json:"features"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 1<<16)).Decode(&out); err != nil {
		return ports.Entitlement{}, fmt.Errorf("%w: decode: %v", ErrUnavailable, err)
	}
	f := out.Features[feature]
	return ports.Entitlement{Allowed: f.Allowed, Limit: f.Limit}, nil
}

// Memory is a test double.
type Memory struct {
	Values map[string]ports.Entitlement // key: feature
	Err    error
}

// Feature implements ports.Entitlements.
func (m *Memory) Feature(_ context.Context, _ string, _ uuid.UUID, feature string) (ports.Entitlement, error) {
	if m.Err != nil {
		return ports.Entitlement{}, m.Err
	}
	return m.Values[feature], nil
}
