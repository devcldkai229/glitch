package identityclient

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"time"

	"github.com/google/uuid"
)

// DMClient calls Identity POST /internal/users/dm-eligibility (GL-ADR-031).
// No cache here: the caller (dmaccess) caches decisions for a few seconds.
type DMClient struct {
	BaseURL     string
	InternalKey string
	Client      *http.Client
}

// DMEligibility returns Identity's reason (OK | BLOCKING | DM_CLOSED |
// UNAVAILABLE). Any transport or status failure is ErrUnavailable so the
// caller fails closed.
func (c *DMClient) DMEligibility(ctx context.Context, sender, recipient uuid.UUID) (string, bool, error) {
	if c == nil || c.BaseURL == "" || c.InternalKey == "" {
		return "", false, ErrUnavailable
	}
	client := c.Client
	if client == nil {
		client = &http.Client{Timeout: 3 * time.Second}
	}
	u, err := url.Parse(c.BaseURL)
	if err != nil {
		return "", false, fmt.Errorf("%w: bad base url", ErrUnavailable)
	}
	u.Path = "/internal/users/dm-eligibility"
	body, _ := json.Marshal(map[string]string{"sender_id": sender.String(), "recipient_id": recipient.String()})
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, u.String(), bytes.NewReader(body))
	if err != nil {
		return "", false, fmt.Errorf("%w: %v", ErrUnavailable, err)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Glitch-Internal-Key", c.InternalKey)
	resp, err := client.Do(req)
	if err != nil {
		return "", false, fmt.Errorf("%w: %v", ErrUnavailable, err)
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(resp.Body, 64<<10))
	if err != nil || resp.StatusCode != http.StatusOK {
		return "", false, fmt.Errorf("%w: status %d", ErrUnavailable, resp.StatusCode)
	}
	var out struct {
		Reason  string `json:"reason"`
		Friends bool   `json:"friends"`
	}
	if err := json.Unmarshal(raw, &out); err != nil || out.Reason == "" {
		return "", false, fmt.Errorf("%w: decode", ErrUnavailable)
	}
	return out.Reason, out.Friends, nil
}
