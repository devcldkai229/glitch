// Package communityclient calls Community #64 (many users on one channel) and
// #63 (role members) for notification fan-out and click-through. No cache:
// a stale "allowed" would leak a private preview to a kicked member. Any
// failure is ports.ErrUnavailable (fail closed; the consumer retries).
package communityclient

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"

	communityv1 "github.com/devcldkai229/glitch/services/notification/internal/gen/community/v1"
	"github.com/devcldkai229/glitch/services/notification/internal/ports"
	"github.com/google/uuid"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

// MaxUsersPerCall is Community #64's batch limit.
const MaxUsersPerCall = 500

// Client is the Community internal HTTP client.
type Client struct {
	BaseURL     string
	InternalKey string
	HTTP        *http.Client
	// GRPC, when set, runs #64 over gRPC (GL-ADR-027); #63 stays REST.
	GRPC communityv1.AuthzServiceClient
}

var _ ports.CommunityAuthz = (*Client)(nil)

var errGone = errors.New("communityclient: not found")

func (c *Client) do(ctx context.Context, method, path string, body any, out any) error {
	if c.BaseURL == "" || c.InternalKey == "" {
		return fmt.Errorf("%w: community client not configured", ports.ErrUnavailable)
	}
	var rd io.Reader
	if body != nil {
		raw, err := json.Marshal(body)
		if err != nil {
			return err
		}
		rd = bytes.NewReader(raw)
	}
	req, err := http.NewRequestWithContext(ctx, method, c.BaseURL+path, rd)
	if err != nil {
		return err
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	req.Header.Set("X-Glitch-Internal-Key", c.InternalKey)
	resp, err := c.HTTP.Do(req)
	if err != nil {
		return fmt.Errorf("%w: %v", ports.ErrUnavailable, err)
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusNotFound {
		// The channel/community/role is gone: nobody is allowed (a definite
		// answer, not an outage — retrying would only fill the DLQ).
		_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 4096))
		return errGone
	}
	if resp.StatusCode != http.StatusOK {
		_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 4096))
		return fmt.Errorf("%w: community status %d", ports.ErrUnavailable, resp.StatusCode)
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(out); err != nil {
		return fmt.Errorf("%w: decode: %v", ports.ErrUnavailable, err)
	}
	return nil
}

// CheckUsers implements ports.CommunityAuthz, chunked by MaxUsersPerCall.
func (c *Client) CheckUsers(ctx context.Context, channelID uuid.UUID, userIDs []uuid.UUID, need []string) (map[uuid.UUID]bool, error) {
	if c.GRPC != nil {
		return c.checkUsersGRPC(ctx, channelID, userIDs, need)
	}
	allowed := make(map[uuid.UUID]bool, len(userIDs))
	for start := 0; start < len(userIDs); start += MaxUsersPerCall {
		end := min(start+MaxUsersPerCall, len(userIDs))
		ids := make([]string, 0, end-start)
		for _, id := range userIDs[start:end] {
			ids = append(ids, id.String())
		}
		var out struct {
			Items []struct {
				UserID  string `json:"user_id"`
				Allowed bool   `json:"allowed"`
			} `json:"items"`
		}
		err := c.do(ctx, http.MethodPost, "/internal/v1/authz/check-users",
			map[string]any{"channel_id": channelID.String(), "user_ids": ids, "need": need}, &out)
		if errors.Is(err, errGone) {
			return map[uuid.UUID]bool{}, nil
		}
		if err != nil {
			return nil, err
		}
		for _, it := range out.Items {
			if id, err := uuid.Parse(it.UserID); err == nil && it.Allowed {
				allowed[id] = true
			}
		}
	}
	return allowed, nil
}

// RoleMembers implements ports.CommunityAuthz.
func (c *Client) RoleMembers(ctx context.Context, communityID, roleID uuid.UUID, limit int) ([]uuid.UUID, bool, error) {
	var out struct {
		UserIDs   []string `json:"user_ids"`
		Truncated bool     `json:"truncated"`
	}
	path := "/internal/v1/communities/" + url.PathEscape(communityID.String()) + "/roles/" +
		url.PathEscape(roleID.String()) + "/members?limit=" + strconv.Itoa(limit)
	err := c.do(ctx, http.MethodGet, path, nil, &out)
	if errors.Is(err, errGone) {
		return nil, false, nil
	}
	if err != nil {
		return nil, false, err
	}
	ids := make([]uuid.UUID, 0, len(out.UserIDs))
	for _, raw := range out.UserIDs {
		if id, err := uuid.Parse(raw); err == nil {
			ids = append(ids, id)
		}
	}
	return ids, out.Truncated, nil
}

// Memory is an in-process CommunityAuthz for tests.
type Memory struct {
	// Allowed[channelID][userID] = true.
	Allowed map[uuid.UUID]map[uuid.UUID]bool
	// Roles[roleID] = members; Truncated marks roles larger than any limit.
	Roles     map[uuid.UUID][]uuid.UUID
	Truncated map[uuid.UUID]bool
	Down      bool
	Calls     int
}

// CheckUsers implements ports.CommunityAuthz.
func (m *Memory) CheckUsers(_ context.Context, channelID uuid.UUID, userIDs []uuid.UUID, _ []string) (map[uuid.UUID]bool, error) {
	m.Calls++
	if m.Down {
		return nil, ports.ErrUnavailable
	}
	out := map[uuid.UUID]bool{}
	for _, id := range userIDs {
		if m.Allowed[channelID][id] {
			out[id] = true
		}
	}
	return out, nil
}

// RoleMembers implements ports.CommunityAuthz.
func (m *Memory) RoleMembers(_ context.Context, _, roleID uuid.UUID, _ int) ([]uuid.UUID, bool, error) {
	m.Calls++
	if m.Down {
		return nil, false, ports.ErrUnavailable
	}
	return m.Roles[roleID], m.Truncated[roleID], nil
}

// checkUsersGRPC is #64 over gRPC. NotFound (channel gone) is "nobody
// allowed"; any other error is ErrUnavailable (fail closed).
func (c *Client) checkUsersGRPC(ctx context.Context, channelID uuid.UUID, userIDs []uuid.UUID, need []string) (map[uuid.UUID]bool, error) {
	allowed := make(map[uuid.UUID]bool, len(userIDs))
	for start := 0; start < len(userIDs); start += MaxUsersPerCall {
		end := min(start+MaxUsersPerCall, len(userIDs))
		req := &communityv1.CheckUsersRequest{ChannelId: channelID.String(), Need: need}
		for _, id := range userIDs[start:end] {
			req.UserIds = append(req.UserIds, id.String())
		}
		r, err := c.GRPC.CheckUsers(ctx, req)
		if status.Code(err) == codes.NotFound {
			return map[uuid.UUID]bool{}, nil
		}
		if err != nil {
			return nil, fmt.Errorf("%w: grpc: %v", ports.ErrUnavailable, status.Code(err))
		}
		for _, it := range r.GetItems() {
			if id, perr := uuid.Parse(it.GetUserId()); perr == nil && it.GetAllowed() {
				allowed[id] = true
			}
		}
	}
	return allowed, nil
}
