// Package subscriptionclient talks to Subscription, the authority for plan
// limits: entitlements (#13) and metered quota (#14 reserve, #15 commit,
// #16 release). Writes call it directly; failures are ErrUnavailable and
// callers fail closed.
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

	"github.com/devcldkai229/glitch/services/messaging/internal/ports"
	"github.com/google/uuid"
)

// ErrUnavailable means Subscription could not answer.
var ErrUnavailable = errors.New("subscriptionclient: unavailable")

// Client holds the two internal keys (resolve and quota are separate grants).
type Client struct {
	BaseURL    string
	ResolveKey string // SUBSCRIPTION_INTERNAL_API_KEY
	QuotaKey   string // SUBSCRIPTION_QUOTA_KEY
	HTTP       *http.Client
}

var _ ports.PlanQuota = (*Client)(nil)

func (c *Client) post(ctx context.Context, key, path string, body any, out any) (int, error) {
	if c == nil || c.BaseURL == "" || key == "" {
		return 0, ErrUnavailable
	}
	hc := c.HTTP
	if hc == nil {
		hc = &http.Client{Timeout: 3 * time.Second}
	}
	var r io.Reader = http.NoBody
	if body != nil {
		b, _ := json.Marshal(body)
		r = bytes.NewReader(b)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.BaseURL+path, r)
	if err != nil {
		return 0, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Glitch-Internal-Key", key)
	resp, err := hc.Do(req)
	if err != nil {
		return 0, fmt.Errorf("%w: %v", ErrUnavailable, err)
	}
	defer resp.Body.Close()
	if resp.StatusCode/100 != 2 {
		var e struct {
			Error string `json:"error"`
		}
		_ = json.NewDecoder(io.LimitReader(resp.Body, 4096)).Decode(&e)
		if resp.StatusCode == http.StatusConflict && e.Error == "QUOTA_EXCEEDED" {
			return resp.StatusCode, ports.ErrQuotaExceeded
		}
		return resp.StatusCode, fmt.Errorf("%w: status %d", ErrUnavailable, resp.StatusCode)
	}
	if out != nil {
		if err := json.NewDecoder(io.LimitReader(resp.Body, 1<<16)).Decode(out); err != nil {
			return resp.StatusCode, fmt.Errorf("%w: decode: %v", ErrUnavailable, err)
		}
	}
	return resp.StatusCode, nil
}

// Feature implements ports.PlanQuota (#13).
func (c *Client) Feature(ctx context.Context, subscriberType string, subscriberID uuid.UUID, feature string) (ports.Entitlement, error) {
	var out struct {
		Features map[string]struct {
			Allowed bool   `json:"allowed"`
			Limit   *int64 `json:"limit"`
		} `json:"features"`
	}
	if _, err := c.post(ctx, c.ResolveKey, "/internal/v1/entitlements/resolve",
		map[string]any{"subscriber_type": subscriberType, "subscriber_id": subscriberID, "features": []string{feature}}, &out); err != nil {
		return ports.Entitlement{}, err
	}
	f := out.Features[feature]
	return ports.Entitlement{Allowed: f.Allowed, Limit: f.Limit}, nil
}

// Reserve implements ports.PlanQuota (#14); ErrQuotaExceeded when over the limit.
func (c *Client) Reserve(ctx context.Context, op uuid.UUID, subscriberType string, subscriberID uuid.UUID, feature string, units int64, lease time.Duration) error {
	_, err := c.post(ctx, c.QuotaKey, "/internal/v1/quota/reserve", map[string]any{
		"operation_key": op, "subscriber_type": subscriberType, "subscriber_id": subscriberID,
		"feature": feature, "units": units, "lease_seconds": int64(lease.Seconds()),
	}, nil)
	return err
}

// Commit implements ports.PlanQuota (#15).
func (c *Client) Commit(ctx context.Context, op uuid.UUID, units int64) error {
	_, err := c.post(ctx, c.QuotaKey, "/internal/v1/quota/"+op.String()+"/commit", map[string]any{"units_actual": units}, nil)
	return err
}

// Release implements ports.PlanQuota (#16).
func (c *Client) Release(ctx context.Context, op uuid.UUID) error {
	_, err := c.post(ctx, c.QuotaKey, "/internal/v1/quota/"+op.String()+"/release", nil, nil)
	return err
}
