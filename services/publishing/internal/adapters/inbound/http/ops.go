package httpapi

import (
	"context"
	"errors"
	"net/http"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/devcldkai229/glitch/libs/go/platform/opskit"
	"github.com/devcldkai229/glitch/services/publishing/internal/adapters/outbound/postgres"
	"github.com/devcldkai229/glitch/services/publishing/internal/domain/glint"
	"github.com/devcldkai229/glitch/services/publishing/internal/ports"
)

const opsGlintCols = `id, author_user_id, origin_type, community_id, channel_id, format, title, left(caption, 300) AS caption, audience,
	state, moderation_state, published_at, removed_at, reaction_count, comment_count, synthetic, created_at, version`

// RegisterOps mounts /ops/v1 (contracts/ops/trust-safety-ops.md).
func RegisterOps(mux *http.ServeMux, k *opskit.Kit, store *postgres.Store) {
	k.Read(mux, "GET /ops/v1/glints", "publishing.glint.read", func(ctx context.Context, r *opskit.Request) (any, error) {
		cur, err := r.Cursor()
		if err != nil {
			return nil, err
		}
		q := r.URL.Query()
		var ids [2]*uuid.UUID
		for i, name := range []string{"author", "community"} {
			if v := q.Get(name); v != "" {
				id, err := uuid.Parse(v)
				if err != nil {
					return nil, opskit.ErrInvalid
				}
				ids[i] = &id
			}
		}
		state := q.Get("state")
		if state == "" {
			state = "PUBLISHED"
		}
		limit := r.Limit(50, 100)
		items, err := opskit.Rows(ctx, k.Pool, `SELECT `+opsGlintCols+` FROM publishing.glints
			WHERE state = $1 AND ($2::uuid IS NULL OR author_user_id = $2) AND ($3::uuid IS NULL OR community_id = $3)
			  AND ($4::uuid IS NULL OR id < $4) ORDER BY id DESC LIMIT $5`, state, ids[0], ids[1], cur, limit)
		return opskit.Page(items, limit), err
	})
	k.Read(mux, "GET /ops/v1/glints/{id}", "publishing.glint.read", func(ctx context.Context, r *opskit.Request) (any, error) {
		id, err := r.ID("id")
		if err != nil {
			return nil, err
		}
		return opskit.Row(ctx, k.Pool, `SELECT `+opsGlintCols+` FROM publishing.glints WHERE id = $1`, id)
	})
	k.Write(mux, "POST /ops/v1/glints/{id}/takedown", opskit.Op{Perm: "publishing.glint.takedown", TargetType: "glint", TargetPath: "id",
		Run: func(ctx context.Context, r *opskit.Request) (opskit.Result, error) {
			id, err := r.ID("id")
			if err != nil {
				return opskit.Result{}, err
			}
			g, err := store.SetGone(ctx, id, glint.StateRemoved, r.P.Claims.StaffID, time.Now().UTC())
			if errors.Is(err, ports.ErrNotFound) || errors.Is(err, pgx.ErrNoRows) {
				return opskit.Result{}, opskit.ErrNotFound
			}
			if err != nil {
				return opskit.Result{}, err
			}
			return opskit.Result{Body: map[string]any{"id": g.ID, "state": g.State}}, nil
		}})
}
