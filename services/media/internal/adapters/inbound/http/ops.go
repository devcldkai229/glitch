package httpapi

import (
	"context"
	"errors"
	"net/http"

	"github.com/google/uuid"

	"github.com/devcldkai229/glitch/libs/go/platform/opskit"
	"github.com/devcldkai229/glitch/services/media/internal/application/voice"
)

// RegisterOps mounts /ops/v1 (contracts/ops/trust-safety-ops.md).
func RegisterOps(mux *http.ServeMux, k *opskit.Kit, svc *voice.Service) {
	k.Read(mux, "GET /ops/v1/voice-sessions", "broadcast.live.read", func(ctx context.Context, r *opskit.Request) (any, error) {
		items, err := opskit.Rows(ctx, k.Pool, `SELECT s.id, s.context_type, s.context_id, s.community_id, s.state, s.opened_at,
				count(p.id) FILTER (WHERE p.state IN ('CONNECTING', 'CONNECTED')) AS participants
			FROM media.media_sessions s LEFT JOIN media.media_participants p ON p.session_id = s.id
			WHERE s.state = 'OPEN' GROUP BY s.id ORDER BY s.opened_at DESC LIMIT $1`, r.Limit(50, 100))
		return map[string]any{"items": items}, err
	})
	k.Read(mux, "GET /ops/v1/voice-sessions/{id}", "broadcast.live.read", func(ctx context.Context, r *opskit.Request) (any, error) {
		id, err := r.ID("id")
		if err != nil {
			return nil, err
		}
		s, err := opskit.Row(ctx, k.Pool, `SELECT id, context_type, context_id, community_id, state, opened_at, closed_at, close_reason
			FROM media.media_sessions WHERE id = $1`, id)
		if err != nil {
			return nil, err
		}
		ps, err := opskit.Rows(ctx, k.Pool, `SELECT user_id, state, can_speak, self_mute, server_mute, joined_at
			FROM media.media_participants WHERE session_id = $1 AND state IN ('CONNECTING', 'CONNECTED') ORDER BY created_at LIMIT 200`, id)
		return map[string]any{"session": s, "participants": ps}, err
	})
	k.Write(mux, "POST /ops/v1/voice-channels/{id}/disconnect", opskit.Op{Perm: "media.voice.disconnect", TargetType: "voice_channel", TargetPath: "id",
		Run: func(ctx context.Context, r *opskit.Request) (opskit.Result, error) {
			id, err := r.ID("id")
			if err != nil {
				return opskit.Result{}, err
			}
			// Without user_ids everyone in the channel leaves.
			var b struct {
				UserIDs []uuid.UUID `json:"user_ids"`
			}
			if err := r.Decode(&b); err != nil {
				return opskit.Result{}, err
			}
			if len(b.UserIDs) > 100 {
				return opskit.Result{}, opskit.ErrInvalid
			}
			ended, err := svc.OpsDisconnect(ctx, id, b.UserIDs)
			if errors.Is(err, voice.ErrNotConnected) {
				return opskit.Result{}, opskit.ErrNotFound
			}
			if err != nil {
				return opskit.Result{}, err
			}
			return opskit.Result{Body: map[string]any{"disconnected": ended},
				Details: map[string]any{"disconnected": len(ended), "user_ids": ended[:min(len(ended), 100)]}}, nil
		}})
}
