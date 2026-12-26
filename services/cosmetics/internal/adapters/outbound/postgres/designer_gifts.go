package postgres

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	domain "github.com/devcldkai229/glitch/services/cosmetics/internal/domain/cosmetics"
	"github.com/devcldkai229/glitch/services/cosmetics/internal/ports"
)

const designerGiftCols = `i.id, i.slug, i.status, i.rarity, i.name_en, i.name_vi, i.current_revision, r.render_spec,
	l.price_credits, l.tier, i.version, i.updated_at`

func scanDesignerGift(row pgx.Row) (ports.DesignerGiftEffect, error) {
	var g ports.DesignerGiftEffect
	err := row.Scan(&g.ItemID, &g.Slug, &g.Status, &g.Rarity, &g.NameEN, &g.NameVI, &g.Revision, &g.Render, &g.Price, &g.Tier,
		&g.Version, &g.UpdatedAt)
	return g, err
}

const designerGiftFrom = `
	FROM cosmetics.items i
	JOIN cosmetics.item_revisions r ON r.item_id = i.id AND r.revision = i.current_revision
	JOIN cosmetics.gift_effect_listings l ON l.item_id = i.id
	WHERE i.kind = 'GIFT_EFFECT' AND i.origin = 'DESIGNER'`

// DesignerGiftEffects lists every designer gift effect (any status), newest edit first.
func (s *Store) DesignerGiftEffects(ctx context.Context) ([]ports.DesignerGiftEffect, error) {
	rows, err := s.Pool.Query(ctx, `SELECT `+designerGiftCols+designerGiftFrom+` ORDER BY i.updated_at DESC, i.id LIMIT 200`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []ports.DesignerGiftEffect
	for rows.Next() {
		g, err := scanDesignerGift(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, g)
	}
	return out, rows.Err()
}

func designerGift(ctx context.Context, tx pgx.Tx, slug string) (ports.DesignerGiftEffect, error) {
	g, err := scanDesignerGift(tx.QueryRow(ctx, `SELECT `+designerGiftCols+designerGiftFrom+` AND i.slug = $1`, slug))
	if errors.Is(err, pgx.ErrNoRows) {
		return g, ports.ErrNotFound
	}
	return g, err
}

// SaveGiftEffect creates a draft gift effect with its listing, or edits one.
// A draft edits revision 1 in place; a published effect gets a new immutable
// revision when its render spec changes (sent gifts keep replaying theirs).
func (s *Store) SaveGiftEffect(ctx context.Context, actor uuid.UUID, in ports.GiftEffectInput) (ports.DesignerGiftEffect, error) {
	spec, err := json.Marshal(in.Render)
	if err != nil {
		return ports.DesignerGiftEffect{}, err
	}
	slug := in.Slug
	var out ports.DesignerGiftEffect
	err = pgx.BeginFunc(ctx, s.Pool, func(tx pgx.Tx) error {
		if domain.IsAnimationKey(in.Render.Asset) {
			if err := checkAnimation(ctx, tx, in.Render.Asset); err != nil {
				return err
			}
		} else if err := checkAsset(ctx, tx, in.Render); err != nil {
			return err
		}
		if b := in.Render.Banner; b != nil && b.Asset != "" {
			if err := checkAnimation(ctx, tx, b.Asset); err != nil {
				return err
			}
		}
		if slug == "" {
			slug = mintSlug()
			id := newID()
			if _, err := tx.Exec(ctx, `
				INSERT INTO cosmetics.items (id, slug, kind, rarity, name_en, name_vi, status, current_revision, origin, created_by)
				VALUES ($1, $2, 'GIFT_EFFECT', $3, $4, $5, 'DRAFT', 1, 'DESIGNER', $6)`,
				id, slug, in.Rarity, in.NameEN, in.NameVI, actor); err != nil {
				return err
			}
			if _, err := tx.Exec(ctx, `INSERT INTO cosmetics.item_revisions (item_id, revision, render_schema_version, render_spec) VALUES ($1, 1, $2, $3)`,
				id, domain.RenderSchemaVersion, spec); err != nil {
				return err
			}
			if _, err := tx.Exec(ctx, `INSERT INTO cosmetics.gift_effect_listings (item_id, price_credits, tier, updated_by) VALUES ($1, $2, $3, $4)`,
				id, in.Price, in.Tier, actor); err != nil {
				return err
			}
			if err := audit(ctx, tx, actor, "designer.gift_effect.create", id, map[string]any{"slug": slug, "price": in.Price, "tier": in.Tier}); err != nil {
				return err
			}
			out, err = designerGift(ctx, tx, slug)
			return err
		}
		var id uuid.UUID
		var status string
		var rev int
		var version int64
		var same bool
		err := tx.QueryRow(ctx, `
			SELECT i.id, i.status, i.current_revision, i.version, r.render_spec = $2::jsonb
			FROM cosmetics.items i JOIN cosmetics.item_revisions r ON r.item_id = i.id AND r.revision = i.current_revision
			WHERE i.slug = $1 AND i.origin = 'DESIGNER' AND i.kind = 'GIFT_EFFECT' FOR UPDATE OF i`, slug, spec).Scan(&id, &status, &rev, &version, &same)
		if errors.Is(err, pgx.ErrNoRows) {
			return ports.ErrNotFound
		}
		if err != nil {
			return err
		}
		if version != in.Expected {
			return ports.ErrConflict
		}
		if status == "REVOKED" {
			return fmt.Errorf("%w: gift effect is revoked", ports.ErrInvalid)
		}
		switch {
		case same:
		case status == "DRAFT":
			if _, err := tx.Exec(ctx, `UPDATE cosmetics.item_revisions SET render_spec = $2 WHERE item_id = $1 AND revision = $3`, id, spec, rev); err != nil {
				return err
			}
		default:
			rev++
			if _, err := tx.Exec(ctx, `INSERT INTO cosmetics.item_revisions (item_id, revision, render_schema_version, render_spec) VALUES ($1, $2, $3, $4)`,
				id, rev, domain.RenderSchemaVersion, spec); err != nil {
				return err
			}
		}
		if _, err := tx.Exec(ctx, `UPDATE cosmetics.items SET rarity = $2, name_en = $3, name_vi = $4, current_revision = $5,
			updated_at = now(), version = version + 1 WHERE id = $1`, id, in.Rarity, in.NameEN, in.NameVI, rev); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `UPDATE cosmetics.gift_effect_listings SET price_credits = $2, tier = $3, updated_by = $4,
			updated_at = now(), version = version + 1
			WHERE item_id = $1 AND (price_credits, tier) IS DISTINCT FROM ($2, $3)`, id, in.Price, in.Tier, actor); err != nil {
			return err
		}
		if err := audit(ctx, tx, actor, "designer.gift_effect.edit", id, map[string]any{"slug": slug, "revision": rev,
			"price": in.Price, "tier": in.Tier}); err != nil {
			return err
		}
		out, err = designerGift(ctx, tx, slug)
		return err
	})
	return out, err
}

// SetGiftEffectStatus publishes (DRAFT|RETIRED → PUBLISHED) or retires
// (PUBLISHED → RETIRED) a designer gift effect.
func (s *Store) SetGiftEffectStatus(ctx context.Context, actor uuid.UUID, slug, status string, expected int64) (ports.DesignerGiftEffect, error) {
	var out ports.DesignerGiftEffect
	err := pgx.BeginFunc(ctx, s.Pool, func(tx pgx.Tx) error {
		var id uuid.UUID
		var cur string
		var version int64
		err := tx.QueryRow(ctx, `SELECT id, status, version FROM cosmetics.items
			WHERE slug = $1 AND origin = 'DESIGNER' AND kind = 'GIFT_EFFECT' FOR UPDATE`, slug).Scan(&id, &cur, &version)
		if errors.Is(err, pgx.ErrNoRows) {
			return ports.ErrNotFound
		}
		if err != nil {
			return err
		}
		if version != expected {
			return ports.ErrConflict
		}
		ok := (status == "PUBLISHED" && (cur == "DRAFT" || cur == "RETIRED")) || (status == "RETIRED" && cur == "PUBLISHED")
		if !ok {
			return fmt.Errorf("%w: cannot move a %s gift effect to %s", ports.ErrInvalid, cur, status)
		}
		if _, err := tx.Exec(ctx, `UPDATE cosmetics.items SET status = $2, updated_at = now(), version = version + 1 WHERE id = $1`, id, status); err != nil {
			return err
		}
		if err := audit(ctx, tx, actor, "designer.gift_effect."+map[string]string{"PUBLISHED": "publish", "RETIRED": "retire"}[status], id,
			map[string]any{"slug": slug}); err != nil {
			return err
		}
		out, err = designerGift(ctx, tx, slug)
		return err
	})
	return out, err
}
