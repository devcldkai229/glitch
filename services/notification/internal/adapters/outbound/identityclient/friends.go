package identityclient

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"

	"github.com/google/uuid"

	"github.com/devcldkai229/glitch/services/notification/internal/ports"
)

// Friends calls Identity GET /internal/users/{id}/friends (accepted only).
// Any failure is ports.ErrUnavailable (the event is retried, not dropped).
type Friends struct {
	BaseURL     string
	InternalKey string
	HTTP        *http.Client
}

var _ ports.Friends = (*Friends)(nil)

// FriendIDs implements ports.Friends.
func (f *Friends) FriendIDs(ctx context.Context, userID uuid.UUID, cursor string) ([]uuid.UUID, string, error) {
	if f.BaseURL == "" || f.InternalKey == "" {
		return nil, "", fmt.Errorf("%w: identity friends not configured", ports.ErrUnavailable)
	}
	q := url.Values{"limit": {"100"}}
	if cursor != "" {
		q.Set("cursor", cursor)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, f.BaseURL+"/internal/users/"+userID.String()+"/friends?"+q.Encode(), nil)
	if err != nil {
		return nil, "", err
	}
	req.Header.Set("X-Glitch-Internal-Key", f.InternalKey)
	resp, err := f.HTTP.Do(req)
	if err != nil {
		return nil, "", fmt.Errorf("%w: %v", ports.ErrUnavailable, err)
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if resp.StatusCode != http.StatusOK {
		return nil, "", fmt.Errorf("%w: identity friends status %d", ports.ErrUnavailable, resp.StatusCode)
	}
	var body struct {
		UserIDs    []uuid.UUID `json:"user_ids"`
		NextCursor string      `json:"next_cursor"`
	}
	if err := json.Unmarshal(raw, &body); err != nil {
		return nil, "", fmt.Errorf("%w: decode", ports.ErrUnavailable)
	}
	return body.UserIDs, body.NextCursor, nil
}
