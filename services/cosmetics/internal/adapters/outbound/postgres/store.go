// Package postgres is the cosmetics schema adapter (pgx; one pool).
package postgres

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"sort"

	"github.com/devcldkai229/glitch/services/cosmetics/internal/catalog"
	domain "github.com/devcldkai229/glitch/services/cosmetics/internal/domain/cosmetics"
	"github.com/devcldkai229/glitch/services/cosmetics/internal/ports"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Store implements ports.Store.
type Store struct {
	Pool *pgxpool.Pool
}

const syncLock int64 = 0x434f534d // "COSM"

func newID() uuid.UUID { return uuid.Must(uuid.NewV7()) }

// SyncCatalog upserts the launch catalog by slug. A changed render spec
// becomes a new immutable revision; equipped slots keep the one they pinned.
func (s *Store) SyncCatalog(ctx context.Context, c catalog.Catalog) (int, error) {
	changed := 0
	err := pgx.BeginFunc(ctx, s.Pool, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock($1)`, syncLock); err != nil {
			return err
		}
		colIDs := map[string]uuid.UUID{}
		itemIDs := map[string]uuid.UUID{}
		for _, col := range c.Collections {
			colors, _ := json.Marshal(col.Colors)
			var id uuid.UUID
			if err := tx.QueryRow(ctx, `
				INSERT INTO cosmetics.collections (id, slug, theme_key, name_en, name_vi, description_en, description_vi, colors, sort_order)
				VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)
				ON CONFLICT (slug) DO UPDATE SET theme_key = EXCLUDED.theme_key, name_en = EXCLUDED.name_en, name_vi = EXCLUDED.name_vi,
				    description_en = EXCLUDED.description_en, description_vi = EXCLUDED.description_vi, colors = EXCLUDED.colors,
				    sort_order = EXCLUDED.sort_order, updated_at = now()
				RETURNING id`, newID(), col.Slug, col.Theme, col.Name.EN, col.Name.VI, col.Description.EN, col.Description.VI,
				colors, col.Sort).Scan(&id); err != nil {
				return fmt.Errorf("collection %s: %w", col.Slug, err)
			}
			colIDs[col.Slug] = id
			for i, it := range col.Items {
				spec, err := json.Marshal(it.Render)
				if err != nil {
					return err
				}
				var id uuid.UUID
				var rev int
				var same bool
				err = tx.QueryRow(ctx, `
					SELECT i.id, i.current_revision, r.render_spec = $2::jsonb
					FROM cosmetics.items i JOIN cosmetics.item_revisions r ON r.item_id = i.id AND r.revision = i.current_revision
					WHERE i.slug = $1`, it.Slug, spec).Scan(&id, &rev, &same)
				switch {
				case errors.Is(err, pgx.ErrNoRows):
					id, rev = newID(), 1
					if _, err := tx.Exec(ctx, `
						INSERT INTO cosmetics.items (id, slug, kind, collection_id, rarity, name_en, name_vi, current_revision, sort_order)
						VALUES ($1, $2, $3, $4, $5, $6, $7, 1, $8)`, id, it.Slug, it.Kind, colIDs[col.Slug], it.Rarity, it.Name.EN, it.Name.VI, i); err != nil {
						return fmt.Errorf("item %s: %w", it.Slug, err)
					}
					if _, err := tx.Exec(ctx, `INSERT INTO cosmetics.item_revisions (item_id, revision, render_schema_version, render_spec) VALUES ($1, 1, $2, $3)`,
						id, domain.RenderSchemaVersion, spec); err != nil {
						return err
					}
					changed++
				case err != nil:
					return err
				default:
					if !same {
						rev++
						if _, err := tx.Exec(ctx, `INSERT INTO cosmetics.item_revisions (item_id, revision, render_schema_version, render_spec) VALUES ($1, $2, $3, $4)`,
							id, rev, domain.RenderSchemaVersion, spec); err != nil {
							return err
						}
						changed++
					}
					if _, err := tx.Exec(ctx, `
						UPDATE cosmetics.items SET kind = $2, collection_id = $3, rarity = $4, name_en = $5, name_vi = $6,
						       current_revision = $7, sort_order = $8, updated_at = now(), version = version + 1
						WHERE id = $1 AND (kind, collection_id, rarity, name_en, name_vi, current_revision, sort_order)
						      IS DISTINCT FROM ($2, $3, $4, $5, $6, $7, $8)`,
						id, it.Kind, colIDs[col.Slug], it.Rarity, it.Name.EN, it.Name.VI, rev, i); err != nil {
						return err
					}
				}
				if _, err := tx.Exec(ctx, `INSERT INTO cosmetics.item_slots (item_id, slot_key) VALUES ($1, $2) ON CONFLICT DO NOTHING`, id, it.Slot); err != nil {
					return err
				}
				itemIDs[it.Slug] = id
			}
		}
		// Live gift effects (GL-ADR-042): no collection, no slot. A changed
		// render spec is a new revision; Commerce re-pins on its next sync and
		// earlier receipts keep replaying the revision they were sent with.
		for i, g := range c.GiftEffects {
			spec, err := json.Marshal(g.Render)
			if err != nil {
				return err
			}
			var id uuid.UUID
			var rev int
			var same bool
			var kind string
			err = tx.QueryRow(ctx, `
				SELECT i.id, i.current_revision, r.render_spec = $2::jsonb, i.kind
				FROM cosmetics.items i JOIN cosmetics.item_revisions r ON r.item_id = i.id AND r.revision = i.current_revision
				WHERE i.slug = $1`, g.Slug, spec).Scan(&id, &rev, &same, &kind)
			switch {
			case errors.Is(err, pgx.ErrNoRows):
				id = newID()
				if _, err := tx.Exec(ctx, `
					INSERT INTO cosmetics.items (id, slug, kind, rarity, name_en, name_vi, current_revision, sort_order)
					VALUES ($1, $2, $3, $4, $5, $6, 1, $7)`, id, g.Slug, domain.KindGiftEffect, g.Rarity, g.Name.EN, g.Name.VI, i); err != nil {
					return fmt.Errorf("gift effect %s: %w", g.Slug, err)
				}
				if _, err := tx.Exec(ctx, `INSERT INTO cosmetics.item_revisions (item_id, revision, render_schema_version, render_spec) VALUES ($1, 1, $2, $3)`,
					id, domain.RenderSchemaVersion, spec); err != nil {
					return err
				}
				changed++
			case err != nil:
				return err
			case kind != domain.KindGiftEffect:
				return fmt.Errorf("gift effect %s: slug already used by a %s item", g.Slug, kind)
			default:
				if !same {
					rev++
					if _, err := tx.Exec(ctx, `INSERT INTO cosmetics.item_revisions (item_id, revision, render_schema_version, render_spec) VALUES ($1, $2, $3, $4)`,
						id, rev, domain.RenderSchemaVersion, spec); err != nil {
						return err
					}
					changed++
				}
				if _, err := tx.Exec(ctx, `
					UPDATE cosmetics.items SET rarity = $2, name_en = $3, name_vi = $4, current_revision = $5, sort_order = $6,
					       updated_at = now(), version = version + 1
					WHERE id = $1 AND (rarity, name_en, name_vi, current_revision, sort_order) IS DISTINCT FROM ($2, $3, $4, $5, $6)`,
					id, g.Rarity, g.Name.EN, g.Name.VI, rev, i); err != nil {
					return err
				}
			}
		}
		for i, set := range c.Sets {
			var id uuid.UUID
			if err := tx.QueryRow(ctx, `
				INSERT INTO cosmetics.decorated_sets (id, slug, collection_id, name_en, name_vi, sort_order)
				VALUES ($1, $2, $3, $4, $5, $6)
				ON CONFLICT (slug) DO UPDATE SET collection_id = EXCLUDED.collection_id, name_en = EXCLUDED.name_en,
				    name_vi = EXCLUDED.name_vi, sort_order = EXCLUDED.sort_order, updated_at = now()
				RETURNING id`, newID(), set.Slug, colIDs[set.Collection], set.Name.EN, set.Name.VI, i).Scan(&id); err != nil {
				return fmt.Errorf("set %s: %w", set.Slug, err)
			}
			if _, err := tx.Exec(ctx, `DELETE FROM cosmetics.decorated_set_slots WHERE set_id = $1`, id); err != nil {
				return err
			}
			for slot, slug := range set.Slots {
				if _, err := tx.Exec(ctx, `INSERT INTO cosmetics.decorated_set_slots (set_id, slot_key, item_id) VALUES ($1, $2, $3)`,
					id, slot, itemIDs[slug]); err != nil {
					return err
				}
			}
		}
		return retireMissing(ctx, tx, c)
	})
	return changed, err
}

// retireMissing leaves the catalog in step with catalog.json: catalog rows
// no longer listed are RETIRED (owners keep and can still wear their items;
// the shop stops selling them) and listed ones are PUBLISHED again.
// Designer rows and Live gift effects are not touched.
func retireMissing(ctx context.Context, tx pgx.Tx, c catalog.Catalog) error {
	var cols, items, sets []string
	for _, col := range c.Collections {
		cols = append(cols, col.Slug)
		for _, it := range col.Items {
			items = append(items, it.Slug)
		}
	}
	for _, s := range c.Sets {
		sets = append(sets, s.Slug)
	}
	for _, q := range []struct {
		sql   string
		slugs []string
	}{
		{`UPDATE cosmetics.collections SET status = CASE WHEN slug = ANY($1) THEN 'PUBLISHED' ELSE 'RETIRED' END, updated_at = now()
		  WHERE origin = 'CATALOG' AND status IN ('PUBLISHED', 'RETIRED')
		    AND status IS DISTINCT FROM CASE WHEN slug = ANY($1) THEN 'PUBLISHED' ELSE 'RETIRED' END`, cols},
		{`UPDATE cosmetics.items SET status = CASE WHEN slug = ANY($1) THEN 'PUBLISHED' ELSE 'RETIRED' END, updated_at = now(), version = version + 1
		  WHERE origin = 'CATALOG' AND kind <> 'GIFT_EFFECT' AND ops_retired_at IS NULL AND status IN ('PUBLISHED', 'RETIRED')
		    AND status IS DISTINCT FROM CASE WHEN slug = ANY($1) THEN 'PUBLISHED' ELSE 'RETIRED' END`, items},
		{`UPDATE cosmetics.decorated_sets SET status = CASE WHEN slug = ANY($1) THEN 'PUBLISHED' ELSE 'RETIRED' END, updated_at = now(), version = version + 1
		  WHERE origin = 'CATALOG' AND status IN ('PUBLISHED', 'RETIRED')
		    AND status IS DISTINCT FROM CASE WHEN slug = ANY($1) THEN 'PUBLISHED' ELSE 'RETIRED' END`, sets},
	} {
		if _, err := tx.Exec(ctx, q.sql, q.slugs); err != nil {
			return fmt.Errorf("retire: %w", err)
		}
	}
	return nil
}

// Catalog reads every published or retired item with its current revision.
func (s *Store) Catalog(ctx context.Context) (ports.CatalogView, error) {
	var v ports.CatalogView
	rows, err := s.Pool.Query(ctx, `
		SELECT slug, theme_key, name_en, name_vi, coalesce(description_en, ''), coalesce(description_vi, ''), colors, sort_order, origin
		FROM cosmetics.collections WHERE status = 'PUBLISHED' ORDER BY sort_order, id`)
	if err != nil {
		return v, err
	}
	for rows.Next() {
		var c ports.CatalogCollection
		var colors []byte
		if err := rows.Scan(&c.Slug, &c.Theme, &c.NameEN, &c.NameVI, &c.DescriptionEN, &c.DescriptionVI, &colors, &c.SortOrder, &c.Origin); err != nil {
			rows.Close()
			return v, err
		}
		_ = json.Unmarshal(colors, &c.Colors)
		v.Collections = append(v.Collections, c)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return v, err
	}
	rows, err = s.Pool.Query(ctx, `
		SELECT i.id, i.slug, i.kind, coalesce(c.slug, ''), i.rarity, i.name_en, i.name_vi, i.status, i.current_revision, r.render_spec,
		       coalesce((SELECT array_agg(slot_key ORDER BY slot_key) FROM cosmetics.item_slots s WHERE s.item_id = i.id), '{}'),
		       i.sort_order, i.origin
		FROM cosmetics.items i
		JOIN cosmetics.item_revisions r ON r.item_id = i.id AND r.revision = i.current_revision
		LEFT JOIN cosmetics.collections c ON c.id = i.collection_id
		WHERE i.status IN ('PUBLISHED', 'RETIRED') AND i.kind <> 'GIFT_EFFECT'
		ORDER BY c.sort_order NULLS LAST, i.sort_order, i.id`)
	if err != nil {
		return v, err
	}
	for rows.Next() {
		var it ports.CatalogItem
		if err := rows.Scan(&it.ID, &it.Slug, &it.Kind, &it.Collection, &it.Rarity, &it.NameEN, &it.NameVI, &it.Status,
			&it.Revision, &it.Render, &it.Slots, &it.SortOrder, &it.Origin); err != nil {
			rows.Close()
			return v, err
		}
		v.Items = append(v.Items, it)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return v, err
	}
	sets, err := s.sets(ctx, s.Pool, `d.status = 'PUBLISHED'`, nil)
	if err != nil {
		return v, err
	}
	for _, x := range sets {
		v.Sets = append(v.Sets, x.CatalogSet)
	}
	return v, nil
}

// Inventory lists the items a user owns, newest first.
func (s *Store) Inventory(ctx context.Context, userID uuid.UUID) ([]ports.Owned, error) {
	rows, err := s.Pool.Query(ctx, `
		SELECT i.slug, v.acquired_at FROM cosmetics.inventory v JOIN cosmetics.items i ON i.id = v.item_id
		WHERE v.user_id = $1 ORDER BY v.acquired_at DESC, i.slug`, userID)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(r pgx.CollectableRow) (ports.Owned, error) {
		var o ports.Owned
		err := r.Scan(&o.Item, &o.AcquiredAt)
		return o, err
	})
}

// GrantLaunchGifts grants published items idempotently (grant + inventory in one transaction).
func (s *Store) GrantLaunchGifts(ctx context.Context, userID uuid.UUID, slugs []string) ([]string, error) {
	var granted []string
	err := pgx.BeginFunc(ctx, s.Pool, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `SELECT id, slug FROM cosmetics.items WHERE slug = ANY($1) AND status = 'PUBLISHED' AND kind <> 'GIFT_EFFECT' ORDER BY slug`, slugs)
		if err != nil {
			return err
		}
		type row struct {
			id   uuid.UUID
			slug string
		}
		items, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (row, error) {
			var x row
			err := r.Scan(&x.id, &x.slug)
			return x, err
		})
		if err != nil {
			return err
		}
		if len(items) != len(slugs) {
			return ports.ErrNotFound
		}
		for _, it := range items {
			tag, err := tx.Exec(ctx, `
				INSERT INTO cosmetics.grants (id, user_id, item_id, source_type, grant_key)
				VALUES ($1, $2, $3, 'LAUNCH_GIFT', $4) ON CONFLICT (grant_key) DO NOTHING`,
				newID(), userID, it.id, "launch:"+userID.String()+":"+it.id.String())
			if err != nil {
				return err
			}
			if tag.RowsAffected() == 0 {
				continue
			}
			if _, err := tx.Exec(ctx, `INSERT INTO cosmetics.inventory (user_id, item_id) VALUES ($1, $2) ON CONFLICT DO NOTHING`, userID, it.id); err != nil {
				return err
			}
			granted = append(granted, it.slug)
		}
		if len(granted) > 0 {
			diff, _ := json.Marshal(map[string]any{"granted": granted})
			if _, err := tx.Exec(ctx, `INSERT INTO cosmetics.audit (id, user_id, action, aggregate_id, diff) VALUES ($1, $2, 'grant.launch_gift', $2, $3)`,
				newID(), userID, diff); err != nil {
				return err
			}
		}
		return nil
	})
	return granted, err
}

const loadoutSelect = `
	SELECT l.user_id, l.version, e.slot_key, i.slug, i.kind, e.item_revision, r.render_spec
	FROM cosmetics.loadouts l
	LEFT JOIN cosmetics.equipped_slots e ON e.loadout_id = l.id
	LEFT JOIN cosmetics.items i ON i.id = e.item_id AND i.status <> 'REVOKED'
	LEFT JOIN cosmetics.item_revisions r ON r.item_id = e.item_id AND r.revision = e.item_revision
	WHERE l.scope_type = 'GLOBAL' AND l.user_id = ANY($1)
	ORDER BY l.user_id, e.slot_key`

func scanLoadouts(rows pgx.Rows) ([]ports.Loadout, error) {
	defer rows.Close()
	var out []ports.Loadout
	for rows.Next() {
		var uid uuid.UUID
		var version int64
		var slot, slug, kind *string
		var rev *int
		var render []byte
		if err := rows.Scan(&uid, &version, &slot, &slug, &kind, &rev, &render); err != nil {
			return nil, err
		}
		if len(out) == 0 || out[len(out)-1].UserID != uid {
			out = append(out, ports.Loadout{UserID: uid, Version: version})
		}
		if slot != nil && slug != nil && rev != nil {
			l := &out[len(out)-1]
			l.Slots = append(l.Slots, ports.Equipped{Slot: *slot, Item: *slug, Kind: *kind, Revision: *rev, Render: render})
		}
	}
	return out, rows.Err()
}

// Loadout returns the user's GLOBAL loadout (empty, version 0, when never saved).
func (s *Store) Loadout(ctx context.Context, userID uuid.UUID) (ports.Loadout, error) {
	ls, err := s.Loadouts(ctx, []uuid.UUID{userID})
	if err != nil || len(ls) == 0 {
		return ports.Loadout{UserID: userID}, err
	}
	return ls[0], nil
}

// Loadouts reads many GLOBAL loadouts in one query (public projection).
func (s *Store) Loadouts(ctx context.Context, userIDs []uuid.UUID) ([]ports.Loadout, error) {
	rows, err := s.Pool.Query(ctx, loadoutSelect, userIDs)
	if err != nil {
		return nil, err
	}
	return scanLoadouts(rows)
}

// ApplyLoadout locks the loadout, checks the expected version, validates the
// changes against live catalog and ownership with plan, then writes them.
func (s *Store) ApplyLoadout(ctx context.Context, userID uuid.UUID, expected int64, changes []domain.Change, action string,
	plan func(items map[string]domain.Item, owned map[string]bool) ([]domain.Change, error)) (ports.Loadout, error) {
	err := pgx.BeginFunc(ctx, s.Pool, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `
			INSERT INTO cosmetics.loadouts (id, user_id, scope_type, version) VALUES ($1, $2, 'GLOBAL', 0)
			ON CONFLICT (user_id) WHERE scope_type = 'GLOBAL' DO NOTHING`, newID(), userID); err != nil {
			return err
		}
		var loadoutID uuid.UUID
		var version int64
		if err := tx.QueryRow(ctx, `SELECT id, version FROM cosmetics.loadouts WHERE user_id = $1 AND scope_type = 'GLOBAL' FOR UPDATE`,
			userID).Scan(&loadoutID, &version); err != nil {
			return err
		}
		if version != expected {
			return ports.ErrConflict
		}
		slugs := make([]string, 0, len(changes))
		for _, c := range changes {
			if c.Item != "" {
				slugs = append(slugs, c.Item)
			}
		}
		items := map[string]domain.Item{}
		ids := map[string]uuid.UUID{}
		revs := map[string]int{}
		owned := map[string]bool{}
		if len(slugs) > 0 {
			rows, err := tx.Query(ctx, `
				SELECT i.id, i.slug, i.kind, i.status, i.current_revision,
				       coalesce((SELECT array_agg(slot_key) FROM cosmetics.item_slots s WHERE s.item_id = i.id), '{}'),
				       EXISTS (SELECT 1 FROM cosmetics.grants g WHERE g.user_id = $2 AND g.item_id = i.id AND g.status = 'ACTIVE'
				               AND g.valid_from <= now() AND (g.expires_at IS NULL OR g.expires_at > now()))
				FROM cosmetics.items i WHERE i.slug = ANY($1)`, slugs, userID)
			if err != nil {
				return err
			}
			for rows.Next() {
				var id uuid.UUID
				var it domain.Item
				var rev int
				var has bool
				if err := rows.Scan(&id, &it.Slug, &it.Kind, &it.Status, &rev, &it.Slots, &has); err != nil {
					rows.Close()
					return err
				}
				items[it.Slug], ids[it.Slug], revs[it.Slug], owned[it.Slug] = it, id, rev, has
			}
			rows.Close()
			if err := rows.Err(); err != nil {
				return err
			}
		}
		planned, err := plan(items, owned)
		if err != nil {
			return err
		}
		for _, c := range planned {
			if c.Item == "" {
				if _, err := tx.Exec(ctx, `DELETE FROM cosmetics.equipped_slots WHERE loadout_id = $1 AND slot_key = $2`, loadoutID, c.Slot); err != nil {
					return err
				}
				continue
			}
			if _, err := tx.Exec(ctx, `
				INSERT INTO cosmetics.equipped_slots (loadout_id, slot_key, item_id, item_revision) VALUES ($1, $2, $3, $4)
				ON CONFLICT (loadout_id, slot_key) DO UPDATE SET item_id = EXCLUDED.item_id, item_revision = EXCLUDED.item_revision,
				    config = '{}'::jsonb, equipped_at = now()`, loadoutID, c.Slot, ids[c.Item], revs[c.Item]); err != nil {
				return err
			}
		}
		if _, err := tx.Exec(ctx, `UPDATE cosmetics.loadouts SET version = version + 1, updated_at = now() WHERE id = $1`, loadoutID); err != nil {
			return err
		}
		sort.Slice(planned, func(i, j int) bool { return planned[i].Slot < planned[j].Slot })
		diff, _ := json.Marshal(map[string]any{"changes": planned})
		_, err = tx.Exec(ctx, `INSERT INTO cosmetics.audit (id, user_id, action, aggregate_id, diff) VALUES ($1, $2, $3, $4, $5)`,
			newID(), userID, action, loadoutID, diff)
		return err
	})
	if err != nil {
		return ports.Loadout{}, err
	}
	return s.Loadout(ctx, userID)
}

// GiftEffects lists the published gift effects at their current revision
// (Commerce's catalog sync).
func (s *Store) GiftEffects(ctx context.Context) ([]ports.GiftEffect, error) {
	rows, err := s.Pool.Query(ctx, `
		SELECT i.id, i.slug, i.current_revision, i.rarity, i.name_en, i.name_vi, r.render_spec, i.origin, l.price_credits, l.tier
		FROM cosmetics.items i JOIN cosmetics.item_revisions r ON r.item_id = i.id AND r.revision = i.current_revision
		LEFT JOIN cosmetics.gift_effect_listings l ON l.item_id = i.id
		WHERE i.kind = 'GIFT_EFFECT' AND i.status = 'PUBLISHED'
		ORDER BY i.origin, i.sort_order, i.created_at, i.id`)
	if err != nil {
		return nil, err
	}
	return scanGiftEffects(rows)
}

// GiftEffectRevisions reads pinned (item, revision) pairs. REVOKED items and
// unknown pairs are left out (the client draws nothing for them).
func (s *Store) GiftEffectRevisions(ctx context.Context, refs []ports.GiftEffectRef) ([]ports.GiftEffect, error) {
	if len(refs) == 0 {
		return nil, nil
	}
	ids := make([]uuid.UUID, len(refs))
	revs := make([]int32, len(refs))
	for i, r := range refs {
		ids[i], revs[i] = r.ItemID, int32(r.Revision)
	}
	rows, err := s.Pool.Query(ctx, `
		SELECT i.id, i.slug, r.revision, i.rarity, i.name_en, i.name_vi, r.render_spec, i.origin, l.price_credits, l.tier
		FROM unnest($1::uuid[], $2::int[]) AS q(item_id, revision)
		JOIN cosmetics.item_revisions r ON r.item_id = q.item_id AND r.revision = q.revision
		JOIN cosmetics.items i ON i.id = r.item_id
		LEFT JOIN cosmetics.gift_effect_listings l ON l.item_id = i.id
		WHERE i.kind = 'GIFT_EFFECT' AND i.status <> 'REVOKED'`, ids, revs)
	if err != nil {
		return nil, err
	}
	return scanGiftEffects(rows)
}

func scanGiftEffects(rows pgx.Rows) ([]ports.GiftEffect, error) {
	defer rows.Close()
	var out []ports.GiftEffect
	for rows.Next() {
		var g ports.GiftEffect
		if err := rows.Scan(&g.ItemID, &g.Slug, &g.Revision, &g.Rarity, &g.NameEN, &g.NameVI, &g.Render, &g.Origin, &g.Price, &g.Tier); err != nil {
			return nil, err
		}
		out = append(out, g)
	}
	return out, rows.Err()
}
