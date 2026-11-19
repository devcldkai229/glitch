package identityclient

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"

	identityv1 "github.com/devcldkai229/glitch/services/notification/internal/gen/identity/v1"
	"github.com/devcldkai229/glitch/services/notification/internal/ports"
	"github.com/google/uuid"
)

// MaxBlockUsers is Identity blocks/check's batch limit.
const MaxBlockUsers = 500

// Blocks calls Identity POST /internal/users/blocks/check (FR-005). Any
// failure is ports.ErrUnavailable: skipping the filter would notify a user
// about someone they blocked (fail closed).
type Blocks struct {
	BaseURL     string
	InternalKey string
	HTTP        *http.Client
	// GRPC, when set, checks over gRPC (GL-ADR-027) instead of REST.
	GRPC identityv1.UsersServiceClient
}

var _ ports.Blocks = (*Blocks)(nil)

// Blocked implements ports.Blocks: users that blocked actor or that actor blocked.
func (b *Blocks) Blocked(ctx context.Context, actor uuid.UUID, userIDs []uuid.UUID) (map[uuid.UUID]bool, error) {
	if b.GRPC != nil {
		return b.blockedGRPC(ctx, actor, userIDs)
	}
	if b.BaseURL == "" || b.InternalKey == "" {
		return nil, fmt.Errorf("%w: identity blocks not configured", ports.ErrUnavailable)
	}
	out := make(map[uuid.UUID]bool)
	for start := 0; start < len(userIDs); start += MaxBlockUsers {
		end := min(start+MaxBlockUsers, len(userIDs))
		ids := make([]string, 0, end-start)
		for _, id := range userIDs[start:end] {
			ids = append(ids, id.String())
		}
		raw, _ := json.Marshal(map[string]any{"actor_id": actor.String(), "user_ids": ids})
		req, err := http.NewRequestWithContext(ctx, http.MethodPost, b.BaseURL+"/internal/users/blocks/check", bytes.NewReader(raw))
		if err != nil {
			return nil, err
		}
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("X-Glitch-Internal-Key", b.InternalKey)
		resp, err := b.HTTP.Do(req)
		if err != nil {
			return nil, fmt.Errorf("%w: %v", ports.ErrUnavailable, err)
		}
		var body struct {
			BlockedBy []string `json:"blocked_by"`
			Blocking  []string `json:"blocking"`
		}
		if resp.StatusCode != http.StatusOK {
			_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 4096))
			resp.Body.Close()
			return nil, fmt.Errorf("%w: identity status %d", ports.ErrUnavailable, resp.StatusCode)
		}
		err = json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&body)
		resp.Body.Close()
		if err != nil {
			return nil, fmt.Errorf("%w: decode: %v", ports.ErrUnavailable, err)
		}
		for _, list := range [][]string{body.BlockedBy, body.Blocking} {
			for _, s := range list {
				if id, err := uuid.Parse(s); err == nil {
					out[id] = true
				}
			}
		}
	}
	return out, nil
}

// MemoryBlocks is an in-process Blocks for tests: Pairs[a][b] = a blocked b.
type MemoryBlocks struct {
	Pairs map[uuid.UUID]map[uuid.UUID]bool
	Down  bool
}

// Blocked implements ports.Blocks.
func (m *MemoryBlocks) Blocked(_ context.Context, actor uuid.UUID, userIDs []uuid.UUID) (map[uuid.UUID]bool, error) {
	if m.Down {
		return nil, ports.ErrUnavailable
	}
	out := map[uuid.UUID]bool{}
	for _, id := range userIDs {
		if m.Pairs[id][actor] || m.Pairs[actor][id] {
			out[id] = true
		}
	}
	return out, nil
}

// blockedGRPC is blocks/check over gRPC; any error is ErrUnavailable.
func (b *Blocks) blockedGRPC(ctx context.Context, actor uuid.UUID, userIDs []uuid.UUID) (map[uuid.UUID]bool, error) {
	out := make(map[uuid.UUID]bool)
	for start := 0; start < len(userIDs); start += MaxBlockUsers {
		end := min(start+MaxBlockUsers, len(userIDs))
		req := &identityv1.BlocksCheckRequest{ActorId: actor.String()}
		for _, id := range userIDs[start:end] {
			req.UserIds = append(req.UserIds, id.String())
		}
		r, err := b.GRPC.BlocksCheck(ctx, req)
		if err != nil {
			return nil, fmt.Errorf("%w: grpc: %v", ports.ErrUnavailable, err)
		}
		for _, list := range [][]string{r.GetBlockedBy(), r.GetBlocking()} {
			for _, s := range list {
				if id, perr := uuid.Parse(s); perr == nil {
					out[id] = true
				}
			}
		}
	}
	return out, nil
}
