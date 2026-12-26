package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/devcldkai229/glitch/libs/go/platform/opskit"
)

const opsCommunityCols = `id, owner_user_id, slug, name, visibility, join_policy, member_count, state, primary_language,
	ops_hold_at, ops_delisted_at, coalesce((settings ->> 'ops_ai_disabled')::boolean, false) AS ops_ai_disabled,
	coalesce((settings -> 'ai' ->> 'enabled')::boolean, false) AS ai_enabled, created_at, updated_at, version`

// RegisterOps mounts /ops/v1 (contracts/ops/trust-safety-ops.md).
func RegisterOps(mux *http.ServeMux, k *opskit.Kit) {
	k.Read(mux, "GET /ops/v1/communities", "community.community.read", func(ctx context.Context, r *opskit.Request) (any, error) {
		q := r.URL.Query()
		cur, err := r.Cursor()
		if err != nil {
			return nil, err
		}
		limit := r.Limit(50, 100)
		// filter=held|delisted|ai_disabled narrows to communities ops acted on.
		items, err := opskit.Rows(ctx, k.Pool, `SELECT `+opsCommunityCols+` FROM community.communities
			WHERE deleted_at IS NULL AND ($1 = '' OR slug_normalized LIKE lower($1) || '%' OR name ILIKE '%' || $1 || '%' OR id::text = $1)
			  AND ($2 = '' OR state = $2)
			  AND ($3 = '' OR ($3 = 'held' AND ops_hold_at IS NOT NULL) OR ($3 = 'delisted' AND ops_delisted_at IS NOT NULL)
			       OR ($3 = 'ai_disabled' AND settings ->> 'ops_ai_disabled' = 'true'))
			  AND ($4::uuid IS NULL OR id < $4) ORDER BY id DESC LIMIT $5`, q.Get("q"), q.Get("state"), q.Get("filter"), cur, limit)
		return opskit.Page(items, limit), err
	})
	k.Read(mux, "GET /ops/v1/communities/{id}", "community.community.read", func(ctx context.Context, r *opskit.Request) (any, error) {
		id, err := r.ID("id")
		if err != nil {
			return nil, err
		}
		c, err := opskit.Row(ctx, k.Pool, `SELECT `+opsCommunityCols+`, description FROM community.communities WHERE id = $1`, id)
		if err != nil {
			return nil, err
		}
		ch, err := opskit.Rows(ctx, k.Pool, `SELECT id, name, channel_type, visibility, state, message_count FROM community.channels
			WHERE community_id = $1 AND state <> 'DELETED' ORDER BY position LIMIT 200`, id)
		return map[string]any{"community": c, "channels": ch}, err
	})
	k.Read(mux, "GET /ops/v1/communities/{id}/members", "community.member.read", func(ctx context.Context, r *opskit.Request) (any, error) {
		id, err := r.ID("id")
		if err != nil {
			return nil, err
		}
		cur, err := r.Cursor()
		if err != nil {
			return nil, err
		}
		limit := r.Limit(50, 100)
		items, err := opskit.Rows(ctx, k.Pool, `SELECT id, user_id, status, nickname, joined_at, muted_until FROM community.community_memberships
			WHERE community_id = $1 AND ($2::uuid IS NULL OR id < $2) ORDER BY id DESC LIMIT $3`, id, cur, limit)
		return opskit.Page(items, limit), err
	})

	// act changes one community when guard holds, with its event.
	act := func(route, perm, event, set, guard string) {
		k.Write(mux, "POST /ops/v1/communities/{id}/"+route, opskit.Op{Perm: perm, TargetType: "community", TargetPath: "id",
			Tx: func(ctx context.Context, tx pgx.Tx, r *opskit.Request) (opskit.Result, error) {
				id, err := r.ID("id")
				if err != nil {
					return opskit.Result{}, err
				}
				var from string
				err = tx.QueryRow(ctx, `SELECT state FROM community.communities WHERE id = $1 AND deleted_at IS NULL FOR UPDATE`, id).Scan(&from)
				if err != nil {
					return opskit.Result{}, err // no rows → 404
				}
				var to string
				var version, policy int64
				err = tx.QueryRow(ctx, `UPDATE community.communities SET `+set+`, updated_at = now(), version = version + 1,
					policy_version = policy_version + 1 WHERE id = $1 AND `+guard+` RETURNING state, version, policy_version`, id).Scan(&to, &version, &policy)
				if errors.Is(err, pgx.ErrNoRows) {
					return opskit.Result{}, opskit.ErrConflict
				}
				if err != nil {
					return opskit.Result{}, err
				}
				payload, _ := json.Marshal(map[string]any{"community_id": id, "from_state": from, "to_state": to, "version": version, "policy_version": policy})
				if _, err := tx.Exec(ctx, `INSERT INTO community.outbox_events (event_id, aggregate_type, aggregate_id, aggregate_version,
					event_type, schema_version, occurred_at, created_at, payload, next_attempt_at)
					VALUES ($1, 'community', $2, $3, $4, 1, now(), now(), $5::jsonb, now())`,
					uuid.Must(uuid.NewV7()), id, version, event, string(payload)); err != nil {
					return opskit.Result{}, err
				}
				c, err := opskit.Row(ctx, tx, `SELECT `+opsCommunityCols+` FROM community.communities WHERE id = $1`, id)
				return opskit.Result{Body: c, Details: map[string]any{"from_state": from, "to_state": to, "change": route}}, err
			}})
	}
	act("takedown", "community.community.takedown", "community.archived",
		`ops_hold_at = now(), ops_hold_prev_state = state, state = 'ARCHIVED', archived_at = coalesce(archived_at, now())`,
		`ops_hold_at IS NULL AND state IN ('ACTIVE', 'ARCHIVED')`)
	act("restore", "community.community.restore", "community.restored",
		`ops_hold_at = NULL, state = ops_hold_prev_state, ops_hold_prev_state = NULL,
		 archived_at = CASE WHEN ops_hold_prev_state = 'ACTIVE' THEN NULL ELSE archived_at END`,
		`ops_hold_at IS NOT NULL AND state = 'ARCHIVED'`)
	act("ai-disable", "community.community.ai_disable", "community.updated",
		`settings = coalesce(settings, '{}'::jsonb) || '{"ops_ai_disabled": true}'::jsonb`,
		`settings ->> 'ops_ai_disabled' IS DISTINCT FROM 'true'`)
	act("ai-enable", "community.community.ai_disable", "community.updated",
		`settings = settings - 'ops_ai_disabled'`, `settings ->> 'ops_ai_disabled' = 'true'`)
	act("delist", "community.discovery.delist", "community.updated",
		`ops_delisted_at = now(), visibility = 'UNLISTED'`, `ops_delisted_at IS NULL AND visibility = 'PUBLIC'`)
	act("relist", "community.discovery.delist", "community.updated",
		`ops_delisted_at = NULL, visibility = 'PUBLIC'`, `ops_delisted_at IS NOT NULL`)
}
