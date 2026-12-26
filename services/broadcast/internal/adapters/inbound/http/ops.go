package httpapi

import (
	"context"
	"errors"
	"net/http"

	"github.com/devcldkai229/glitch/libs/go/platform/opskit"
	app "github.com/devcldkai229/glitch/services/broadcast/internal/application/live"
)

const opsLiveCols = `id, host_user_id, origin_type, community_id, channel_id, title, topic_key, audience, state, gifts_enabled,
	chat_mode, peak_viewers, synthetic, started_at, live_at, ended_at, end_reason, created_at, version`

// RegisterOps mounts /ops/v1 (contracts/ops/trust-safety-ops.md).
func RegisterOps(mux *http.ServeMux, k *opskit.Kit, svc *app.Service) {
	k.Read(mux, "GET /ops/v1/broadcasts", "broadcast.live.read", func(ctx context.Context, r *opskit.Request) (any, error) {
		cur, err := r.Cursor()
		if err != nil {
			return nil, err
		}
		limit := r.Limit(50, 100)
		// state=ACTIVE (default): everything on air or about to be.
		state := r.URL.Query().Get("state")
		if state == "" {
			state = "ACTIVE"
		}
		items, err := opskit.Rows(ctx, k.Pool, `SELECT `+opsLiveCols+` FROM broadcast.broadcasts
			WHERE (($1 = 'ACTIVE' AND state IN ('STARTING', 'LIVE', 'RECONNECTING', 'ENDING')) OR state = $1)
			  AND ($2::uuid IS NULL OR id < $2) ORDER BY id DESC LIMIT $3`, state, cur, limit)
		return opskit.Page(items, limit), err
	})
	k.Read(mux, "GET /ops/v1/broadcasts/{id}", "broadcast.live.read", func(ctx context.Context, r *opskit.Request) (any, error) {
		id, err := r.ID("id")
		if err != nil {
			return nil, err
		}
		b, err := opskit.Row(ctx, k.Pool, `SELECT `+opsLiveCols+` FROM broadcast.broadcasts WHERE id = $1`, id)
		if err != nil {
			return nil, err
		}
		acts, err := opskit.Rows(ctx, k.Pool, `SELECT action, actor_user_id, target_user_id, reason, created_at
			FROM broadcast.broadcast_moderation_actions WHERE broadcast_id = $1 ORDER BY created_at DESC LIMIT 100`, id)
		return map[string]any{"broadcast": b, "moderation": acts}, err
	})
	k.Write(mux, "POST /ops/v1/broadcasts/{id}/terminate", opskit.Op{Perm: "broadcast.live.terminate", TargetType: "broadcast", TargetPath: "id",
		Run: func(ctx context.Context, r *opskit.Request) (opskit.Result, error) {
			id, err := r.ID("id")
			if err != nil {
				return opskit.Result{}, err
			}
			b, err := svc.Terminate(ctx, id)
			if errors.Is(err, app.ErrNotFound) {
				return opskit.Result{}, opskit.ErrNotFound
			}
			if err != nil {
				return opskit.Result{}, err
			}
			return opskit.Result{Body: map[string]any{"id": b.ID, "state": b.State},
				Details: map[string]any{"host_user_id": b.HostID, "state": b.State}}, nil
		}})
}
