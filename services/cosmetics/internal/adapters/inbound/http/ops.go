package httpapi

import (
	"context"
	"net/http"

	"github.com/jackc/pgx/v5"

	"github.com/devcldkai229/glitch/libs/go/platform/opskit"
)

// RegisterOps mounts /ops/v1 (contracts/ops/commerce-ops.md). changed drops
// the catalogue cache after a retirement.
func RegisterOps(mux *http.ServeMux, k *opskit.Kit, changed func()) {
	k.Read(mux, "GET /ops/v1/items", "cosmetics.catalog.read", func(ctx context.Context, r *opskit.Request) (any, error) {
		q := r.URL.Query()
		cur, err := r.Cursor()
		if err != nil {
			return nil, err
		}
		limit := r.Limit(50, 100)
		items, err := opskit.Rows(ctx, k.Pool, `SELECT i.id, i.slug, i.kind, i.rarity, i.name_en, i.name_vi, i.status, i.origin,
				i.current_revision, i.ops_retired_at, i.version, i.updated_at, c.slug AS collection,
				(SELECT count(*) FROM cosmetics.grants g WHERE g.item_id = i.id AND g.status = 'ACTIVE') AS owners
			FROM cosmetics.items i LEFT JOIN cosmetics.collections c ON c.id = i.collection_id
			WHERE ($1 = '' OR i.status = $1) AND ($2 = '' OR i.kind = $2)
			  AND ($3 = '' OR i.slug ILIKE '%' || $3 || '%' OR i.name_en ILIKE '%' || $3 || '%')
			  AND ($4::uuid IS NULL OR i.id < $4) ORDER BY i.id DESC LIMIT $5`, q.Get("status"), q.Get("kind"), q.Get("q"), cur, limit)
		return opskit.Page(items, limit), err
	})
	k.Write(mux, "POST /ops/v1/items/{id}/retire", opskit.Op{Perm: "cosmetics.item.retire", TargetType: "cosmetic_item", TargetPath: "id",
		Tx: func(ctx context.Context, tx pgx.Tx, r *opskit.Request) (opskit.Result, error) {
			id, err := r.ID("id")
			if err != nil {
				return opskit.Result{}, err
			}
			it, err := opskit.Rows(ctx, tx, `UPDATE cosmetics.items SET status = 'RETIRED', ops_retired_at = now(), updated_at = now(),
				version = version + 1 WHERE id = $1 AND status = 'PUBLISHED' RETURNING id, slug, status, version`, id)
			if err != nil {
				return opskit.Result{}, err
			}
			if len(it) == 0 {
				return opskit.Result{}, opskit.ErrConflict
			}
			return opskit.Result{Body: it[0], Details: map[string]any{"slug": it[0]["slug"]}}, nil
		}, After: func(*opskit.Request) {
			if changed != nil {
				changed()
			}
		}})
	k.Read(mux, "GET /ops/v1/designers", "cosmetics.catalog.read", func(ctx context.Context, _ *opskit.Request) (any, error) {
		items, err := opskit.Rows(ctx, k.Pool, `SELECT user_id, granted_by, created_at, revoked_at FROM cosmetics.designers
			ORDER BY created_at DESC LIMIT 200`)
		return map[string]any{"items": items}, err
	})
	designer := func(active bool) func(ctx context.Context, tx pgx.Tx, r *opskit.Request) (opskit.Result, error) {
		return func(ctx context.Context, tx pgx.Tx, r *opskit.Request) (opskit.Result, error) {
			id, err := r.ID("user_id")
			if err != nil {
				return opskit.Result{}, err
			}
			if active {
				_, err = tx.Exec(ctx, `INSERT INTO cosmetics.designers (user_id, granted_by) VALUES ($1, $2)
					ON CONFLICT (user_id) DO UPDATE SET granted_by = EXCLUDED.granted_by, revoked_at = NULL, created_at = now()
					WHERE cosmetics.designers.revoked_at IS NOT NULL`, id, "operator:"+r.P.Claims.StaffID.String())
			} else {
				tag, e := tx.Exec(ctx, `UPDATE cosmetics.designers SET revoked_at = now() WHERE user_id = $1 AND revoked_at IS NULL`, id)
				if e == nil && tag.RowsAffected() == 0 {
					return opskit.Result{}, opskit.ErrNotFound
				}
				err = e
			}
			return opskit.Result{Body: map[string]any{"user_id": id, "designer": active}, Details: map[string]any{"designer": active}}, err
		}
	}
	k.Write(mux, "POST /ops/v1/designers/{user_id}/grant", opskit.Op{Perm: "cosmetics.designer.grant", TargetType: "user", TargetPath: "user_id", Tx: designer(true)})
	k.Write(mux, "POST /ops/v1/designers/{user_id}/revoke", opskit.Op{Perm: "cosmetics.designer.grant", TargetType: "user", TargetPath: "user_id", Tx: designer(false)})
}
