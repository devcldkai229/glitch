// Package communityclient calls Community #65 (community-level authz) for
// community billing. No cache: billing is not a hot path and a stale "owner"
// decision must not authorize a paid change. Any failure is ErrUnavailable
// (fail closed).
package communityclient

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"

	communityv1 "github.com/devcldkai229/glitch/services/subscription/internal/gen/community/v1"
	"github.com/devcldkai229/glitch/services/subscription/internal/ports"
	"github.com/google/uuid"
)

// ErrUnavailable means Community could not answer.
var ErrUnavailable = errors.New("communityclient: unavailable")

// Client is the #65 HTTP client.
type Client struct {
	BaseURL     string
	InternalKey string
	HTTP        *http.Client
	// GRPC, when set, checks over gRPC (GL-ADR-027) instead of REST.
	GRPC communityv1.AuthzServiceClient
}

// CommunityCheck implements ports.CommunityAuthz.
func (c *Client) CommunityCheck(ctx context.Context, userID, communityID uuid.UUID, need []string) (ports.CommunityDecision, error) {
	if c.GRPC != nil {
		r, err := c.GRPC.CommunityCheck(ctx, &communityv1.CommunityCheckRequest{UserId: userID.String(), CommunityId: communityID.String(), Need: need})
		if err != nil {
			return ports.CommunityDecision{}, fmt.Errorf("%w: grpc: %v", ErrUnavailable, err)
		}
		return ports.CommunityDecision{Allowed: r.GetAllowed(), IsOwner: r.GetIsOwner()}, nil
	}
	if c.BaseURL == "" || c.InternalKey == "" {
		return ports.CommunityDecision{}, ErrUnavailable
	}
	body, _ := json.Marshal(map[string]any{"user_id": userID, "community_id": communityID, "need": need})
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.BaseURL+"/internal/v1/authz/community-check", bytes.NewReader(body))
	if err != nil {
		return ports.CommunityDecision{}, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Glitch-Internal-Key", c.InternalKey)
	resp, err := c.HTTP.Do(req)
	if err != nil {
		return ports.CommunityDecision{}, fmt.Errorf("%w: %v", ErrUnavailable, err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 4096))
		return ports.CommunityDecision{}, fmt.Errorf("%w: status %d", ErrUnavailable, resp.StatusCode)
	}
	var out struct {
		Allowed bool `json:"allowed"`
		IsOwner bool `json:"is_owner"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 1<<16)).Decode(&out); err != nil {
		return ports.CommunityDecision{}, fmt.Errorf("%w: decode: %v", ErrUnavailable, err)
	}
	return ports.CommunityDecision{Allowed: out.Allowed, IsOwner: out.IsOwner}, nil
}

// Memory is a test double keyed by "user|community".
type Memory struct {
	Decisions map[string]ports.CommunityDecision
	Err       error
}

// Key builds a Memory key.
func Key(userID, communityID uuid.UUID) string { return userID.String() + "|" + communityID.String() }

// CommunityCheck implements ports.CommunityAuthz.
func (m *Memory) CommunityCheck(_ context.Context, userID, communityID uuid.UUID, _ []string) (ports.CommunityDecision, error) {
	if m.Err != nil {
		return ports.CommunityDecision{}, m.Err
	}
	return m.Decisions[Key(userID, communityID)], nil
}
