// Package communityclient calls Community's internal API (the authority for
// community ownership). Only the deletion guard (#61) uses it.
package communityclient

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"time"

	"github.com/devcldkai229/glitch/services/identity/internal/ports"
	"github.com/google/uuid"
)

// ErrUnavailable means Community could not answer (callers fail closed).
var ErrUnavailable = errors.New("communityclient: unavailable")

// Client calls GET /internal/v1/users/{id}/owned-communities.
type Client struct {
	BaseURL     string
	InternalKey string
	HTTP        *http.Client
}

var _ ports.CommunityOwnership = (*Client)(nil)

// OwnedCommunities lists the ACTIVE communities the user owns.
func (c *Client) OwnedCommunities(ctx context.Context, userID uuid.UUID) ([]ports.OwnedCommunity, error) {
	if c == nil || c.BaseURL == "" || c.InternalKey == "" {
		return nil, ErrUnavailable
	}
	hc := c.HTTP
	if hc == nil {
		hc = &http.Client{Timeout: 5 * time.Second}
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.BaseURL+"/internal/v1/users/"+userID.String()+"/owned-communities", nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", "application/json")
	req.Header.Set("X-Glitch-Internal-Key", c.InternalKey)
	resp, err := hc.Do(req)
	if err != nil {
		return nil, fmt.Errorf("%w: %v", ErrUnavailable, err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 4096))
		return nil, fmt.Errorf("%w: status %d", ErrUnavailable, resp.StatusCode)
	}
	var out struct {
		Items []ports.OwnedCommunity `json:"items"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&out); err != nil {
		return nil, fmt.Errorf("%w: decode: %v", ErrUnavailable, err)
	}
	return out.Items, nil
}
