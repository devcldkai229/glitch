package postgres

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	domain "github.com/devcldkai229/glitch/services/cosmetics/internal/domain/cosmetics"
	"github.com/devcldkai229/glitch/services/cosmetics/internal/ports"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// Designer Studio persistence (GL-ADR-035).

func mintSlug() string {
	var b [5]byte
	_, _ = rand.Read(b[:])
	return domain.DesignerSlugPre + hex.EncodeToString(b[:])
}

func audit(ctx context.Context, tx pgx.Tx, actor uuid.UUID, action string, aggregate uuid.UUID, diff map[string]any) error {
	d, _ := json.Marshal(diff)
	_, err := tx.Exec(ctx, `INSERT INTO cosmetics.audit (id, user_id, action, aggregate_id, diff) VALUES ($1, $2, $3, $4, $5)`,
		newID(), actor, action, aggregate, d)
	return err
}

// IsDesigner reports an active designer grant.
func (s *Store) IsDesigner(ctx context.Context, userID uuid.UUID) (bool, error) {
	var ok bool
	err := s.Pool.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM cosmetics.designers WHERE user_id = $1 AND revoked_at IS NULL)`, userID).Scan(&ok)
	return ok, err
}

const assetCols = `id, owner_id, name, family, png_sha256, content_hash, object_key, bytes, width, height, frame_w, frame_h,
	frame_count, loop, sheet, coalesce(source_path, ''), license, coalesce(attribution, ''), state, created_at`

func scanAsset(r pgx.Row) (ports.Asset, error) {
	var a ports.Asset
	err := r.Scan(&a.ID, &a.OwnerID, &a.Name, &a.Family, &a.PNGSHA256, &a.ContentHash, &a.ObjectKey, &a.Bytes, &a.Width, &a.Height,
		&a.FrameW, &a.FrameH, &a.FrameCount, &a.Loop, &a.Sheet, &a.SourcePath, &a.License, &a.Attribution, &a.State, &a.CreatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return a, ports.ErrNotFound
	}
	return a, err
}

// CreateAsset inserts an asset; the same content hash returns the existing row.
func (s *Store) CreateAsset(ctx context.Context, a ports.Asset) (ports.Asset, bool, error) {
	row := s.Pool.QueryRow(ctx, `
		INSERT INTO cosmetics.assets (id, owner_id, name, family, png_sha256, content_hash, object_key, bytes, width, height,
		    frame_w, frame_h, frame_count, loop, sheet, source_path, license, attribution)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15, nullif($16, ''), $17, nullif($18, ''))
		ON CONFLICT (content_hash) DO NOTHING
		RETURNING `+assetCols,
		newID(), a.OwnerID, a.Name, a.Family, a.PNGSHA256, a.ContentHash, a.ObjectKey, a.Bytes, a.Width, a.Height,
		a.FrameW, a.FrameH, a.FrameCount, a.Loop, a.Sheet, a.SourcePath, a.License, a.Attribution)
	out, err := scanAsset(row)
	if err == nil {
		return out, true, nil
	}
	if !errors.Is(err, ports.ErrNotFound) {
		return out, false, err
	}
	out, err = scanAsset(s.Pool.QueryRow(ctx, `SELECT `+assetCols+` FROM cosmetics.assets WHERE content_hash = $1`, a.ContentHash))
	return out, false, err
}

// Assets pages READY assets newest first. Search matches name, family and
// source path; the library is small (hundreds) so a filtered keyset scan is enough.
func (s *Store) Assets(ctx context.Context, q ports.AssetQuery) ([]ports.Asset, error) {
	args := []any{q.Limit}
	where := []string{"state = 'READY'"}
	if q.Family != "" {
		args = append(args, q.Family)
		where = append(where, fmt.Sprintf("family = $%d", len(args)))
	}
	if q.Search != "" {
		args = append(args, "%"+strings.NewReplacer(`\`, `\\`, "%", `\%`, "_", `\_`).Replace(q.Search)+"%")
		where = append(where, fmt.Sprintf("(name ILIKE $%[1]d OR family ILIKE $%[1]d OR source_path ILIKE $%[1]d)", len(args)))
	}
	if q.AfterTime != nil {
		args = append(args, *q.AfterTime, q.AfterID)
		where = append(where, fmt.Sprintf("(created_at, id) < ($%d, $%d)", len(args)-1, len(args)))
	}
	rows, err := s.Pool.Query(ctx, `SELECT `+assetCols+` FROM cosmetics.assets WHERE `+strings.Join(where, " AND ")+
		` ORDER BY created_at DESC, id DESC LIMIT $1`, args...)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(r pgx.CollectableRow) (ports.Asset, error) { return scanAsset(r) })
}

// Asset reads one asset.
func (s *Store) Asset(ctx context.Context, id uuid.UUID) (ports.Asset, error) {
	return scanAsset(s.Pool.QueryRow(ctx, `SELECT `+assetCols+` FROM cosmetics.assets WHERE id = $1`, id))
}

// AssetPublished: is the asset drawn by a published or retired item revision?
func (s *Store) AssetPublished(ctx context.Context, id uuid.UUID) (bool, error) {
	var ok bool
	err := s.Pool.QueryRow(ctx, `
		SELECT EXISTS (SELECT 1 FROM cosmetics.item_revisions r JOIN cosmetics.items i ON i.id = r.item_id
		               WHERE (r.render_spec ->> 'asset' = $1
		                      OR r.render_spec -> 'scene' @> jsonb_build_array(jsonb_build_object('asset', $1::text)))
		                 AND i.status IN ('PUBLISHED', 'RETIRED'))`, "asset/"+id.String()).Scan(&ok)
	return ok, err
}

// Workspace reads every designer-authored collection, item and pack.
func (s *Store) Workspace(ctx context.Context) (ports.Workspace, error) {
	var w ports.Workspace
	rows, err := s.Pool.Query(ctx, `
		SELECT slug, theme_key, name_en, name_vi, coalesce(description_en, ''), coalesce(description_vi, ''), colors, sort_order, status, version
		FROM cosmetics.collections WHERE origin = 'DESIGNER' ORDER BY updated_at DESC, id`)
	if err != nil {
		return w, err
	}
	for rows.Next() {
		var c ports.DesignerCollection
		var colors []byte
		if err := rows.Scan(&c.Slug, &c.Theme, &c.NameEN, &c.NameVI, &c.DescriptionEN, &c.DescriptionVI, &colors, &c.SortOrder, &c.Status, &c.Version); err != nil {
			rows.Close()
			return w, err
		}
		_ = json.Unmarshal(colors, &c.Colors)
		c.Origin = "DESIGNER"
		w.Collections = append(w.Collections, c)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return w, err
	}
	rows, err = s.Pool.Query(ctx, `
		SELECT i.id, i.slug, i.kind, coalesce(c.slug, ''), i.rarity, i.name_en, i.name_vi, i.status, i.current_revision, r.render_spec,
		       coalesce((SELECT array_agg(slot_key ORDER BY slot_key) FROM cosmetics.item_slots s WHERE s.item_id = i.id), '{}'),
		       i.sort_order, i.version, i.updated_at
		FROM cosmetics.items i
		JOIN cosmetics.item_revisions r ON r.item_id = i.id AND r.revision = i.current_revision
		LEFT JOIN cosmetics.collections c ON c.id = i.collection_id
		WHERE i.origin = 'DESIGNER'
		ORDER BY i.updated_at DESC, i.id`)
	if err != nil {
		return w, err
	}
	for rows.Next() {
		var it ports.DesignerItem
		if err := rows.Scan(&it.ID, &it.Slug, &it.Kind, &it.Collection, &it.Rarity, &it.NameEN, &it.NameVI, &it.Status, &it.Revision,
			&it.Render, &it.Slots, &it.SortOrder, &it.Version, &it.UpdatedAt); err != nil {
			rows.Close()
			return w, err
		}
		it.Origin = "DESIGNER"
		w.Items = append(w.Items, it)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return w, err
	}
	sets, err := s.sets(ctx, s.Pool, `d.origin = 'DESIGNER'`, nil)
	w.Sets = sets
	return w, err
}

type querier interface {
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
}

// sets reads packs with their slots (where is a fixed SQL predicate, never user input).
func (s *Store) sets(ctx context.Context, q querier, where string, args []any) ([]ports.DesignerSet, error) {
	rows, err := q.Query(ctx, `
		SELECT d.slug, coalesce(c.slug, ''), d.name_en, d.name_vi, coalesce(d.description_en, ''), coalesce(d.description_vi, ''),
		       d.status, d.version, d.origin, d.price_minor, coalesce(d.currency, ''), ds.slot_key, i.slug
		FROM cosmetics.decorated_sets d
		LEFT JOIN cosmetics.collections c ON c.id = d.collection_id
		LEFT JOIN cosmetics.decorated_set_slots ds ON ds.set_id = d.id
		LEFT JOIN cosmetics.items i ON i.id = ds.item_id
		WHERE `+where+`
		ORDER BY d.sort_order, d.id, ds.slot_key`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []ports.DesignerSet
	idx := map[string]int{}
	for rows.Next() {
		var x ports.DesignerSet
		var price *int64
		var currency string
		var slot, item *string
		if err := rows.Scan(&x.Slug, &x.Collection, &x.NameEN, &x.NameVI, &x.DescriptionEN, &x.DescriptionVI, &x.Status, &x.Version,
			&x.Origin, &price, &currency, &slot, &item); err != nil {
			return nil, err
		}
		i, ok := idx[x.Slug]
		if !ok {
			i = len(out)
			idx[x.Slug] = i
			x.Slots = map[string]string{}
			if price != nil {
				x.Price = &domain.Price{AmountMinor: *price, Currency: currency}
			}
			out = append(out, x)
		}
		if slot != nil && item != nil {
			out[i].Slots[*slot] = *item
		}
	}
	return out, rows.Err()
}

func collectionID(ctx context.Context, tx pgx.Tx, slug string) (uuid.UUID, error) {
	var id uuid.UUID
	err := tx.QueryRow(ctx, `SELECT id FROM cosmetics.collections WHERE slug = $1 AND origin = 'DESIGNER'`, slug).Scan(&id)
	if errors.Is(err, pgx.ErrNoRows) {
		return id, fmt.Errorf("%w: unknown collection %q", ports.ErrInvalid, slug)
	}
	return id, err
}

// checkAsset refuses a render spec that draws an uploaded asset (main sprite
// or scene sprite) that is not READY.
func checkAsset(ctx context.Context, tx pgx.Tx, spec domain.RenderSpec) error {
	ids := spec.UploadedAssetIDs()
	if len(ids) == 0 {
		return nil
	}
	var missing int
	if err := tx.QueryRow(ctx, `
		SELECT count(*) FROM unnest($1::uuid[]) a(id)
		WHERE NOT EXISTS (SELECT 1 FROM cosmetics.assets x WHERE x.id = a.id AND x.state = 'READY')`, ids).Scan(&missing); err != nil {
		return err
	}
	if missing > 0 {
		return fmt.Errorf("%w: asset is not in the library", ports.ErrInvalid)
	}
	return nil
}

// SaveItem creates a draft item, or edits one. A draft's revision 1 is edited
// in place (nobody can own a draft); a published item gets a new immutable
// revision when its render spec changes, so equipped slots keep theirs.
func (s *Store) SaveItem(ctx context.Context, actor uuid.UUID, in ports.ItemInput) (ports.DesignerItem, error) {
	spec, err := json.Marshal(in.Render)
	if err != nil {
		return ports.DesignerItem{}, err
	}
	kind := domain.SlotKind[in.Slot]
	slug := in.Slug
	err = pgx.BeginFunc(ctx, s.Pool, func(tx pgx.Tx) error {
		if err := checkAsset(ctx, tx, in.Render); err != nil {
			return err
		}
		var colID *uuid.UUID
		if in.Collection != "" {
			id, err := collectionID(ctx, tx, in.Collection)
			if err != nil {
				return err
			}
			colID = &id
		}
		if slug == "" {
			slug = mintSlug()
			id := newID()
			if _, err := tx.Exec(ctx, `
				INSERT INTO cosmetics.items (id, slug, kind, collection_id, rarity, name_en, name_vi, status, current_revision, origin, created_by)
				VALUES ($1, $2, $3, $4, $5, $6, $7, 'DRAFT', 1, 'DESIGNER', $8)`,
				id, slug, kind, colID, in.Rarity, in.NameEN, in.NameVI, actor); err != nil {
				return err
			}
			if _, err := tx.Exec(ctx, `INSERT INTO cosmetics.item_revisions (item_id, revision, render_schema_version, render_spec) VALUES ($1, 1, $2, $3)`,
				id, domain.RenderSchemaVersion, spec); err != nil {
				return err
			}
			if _, err := tx.Exec(ctx, `INSERT INTO cosmetics.item_slots (item_id, slot_key) VALUES ($1, $2)`, id, in.Slot); err != nil {
				return err
			}
			return audit(ctx, tx, actor, "designer.item.create", id, map[string]any{"slug": slug, "slot": in.Slot})
		}
		var id uuid.UUID
		var status string
		var rev int
		var version int64
		var same, sameSlot bool
		err := tx.QueryRow(ctx, `
			SELECT i.id, i.status, i.current_revision, i.version, r.render_spec = $2::jsonb,
			       EXISTS (SELECT 1 FROM cosmetics.item_slots s WHERE s.item_id = i.id AND s.slot_key = $3)
			FROM cosmetics.items i JOIN cosmetics.item_revisions r ON r.item_id = i.id AND r.revision = i.current_revision
			WHERE i.slug = $1 AND i.origin = 'DESIGNER' FOR UPDATE OF i`, slug, spec, in.Slot).Scan(&id, &status, &rev, &version, &same, &sameSlot)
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
			return fmt.Errorf("%w: item is revoked", ports.ErrInvalid)
		}
		// Owners pinned the published item to its slot: only drafts may move.
		if status != "DRAFT" && !sameSlot {
			return fmt.Errorf("%w: a published item keeps its slot", ports.ErrInvalid)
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
		if status == "DRAFT" {
			if _, err := tx.Exec(ctx, `DELETE FROM cosmetics.item_slots WHERE item_id = $1`, id); err != nil {
				return err
			}
			if _, err := tx.Exec(ctx, `INSERT INTO cosmetics.item_slots (item_id, slot_key) VALUES ($1, $2)`, id, in.Slot); err != nil {
				return err
			}
		}
		if _, err := tx.Exec(ctx, `
			UPDATE cosmetics.items SET kind = $2, collection_id = $3, rarity = $4, name_en = $5, name_vi = $6, current_revision = $7,
			       updated_at = now(), version = version + 1
			WHERE id = $1`, id, kind, colID, in.Rarity, in.NameEN, in.NameVI, rev); err != nil {
			return err
		}
		return audit(ctx, tx, actor, "designer.item.update", id, map[string]any{"slug": slug, "revision": rev})
	})
	if err != nil {
		return ports.DesignerItem{}, err
	}
	return s.designerItem(ctx, slug)
}

func (s *Store) designerItem(ctx context.Context, slug string) (ports.DesignerItem, error) {
	w, err := s.Workspace(ctx)
	if err != nil {
		return ports.DesignerItem{}, err
	}
	for _, it := range w.Items {
		if it.Slug == slug {
			return it, nil
		}
	}
	return ports.DesignerItem{}, ports.ErrNotFound
}

// SaveCollection creates a draft collection or edits one (optimistic version).
func (s *Store) SaveCollection(ctx context.Context, actor uuid.UUID, in ports.CollectionInput) (ports.DesignerCollection, error) {
	colors, _ := json.Marshal(in.Colors)
	slug := in.Slug
	err := pgx.BeginFunc(ctx, s.Pool, func(tx pgx.Tx) error {
		if slug == "" {
			slug = mintSlug()
			id := newID()
			if _, err := tx.Exec(ctx, `
				INSERT INTO cosmetics.collections (id, slug, theme_key, name_en, name_vi, description_en, description_vi, colors, sort_order,
				    status, origin, created_by)
				VALUES ($1, $2, $3, $4, $5, nullif($6, ''), nullif($7, ''), $8,
				    100 + (SELECT count(*) FROM cosmetics.collections WHERE origin = 'DESIGNER'), 'DRAFT', 'DESIGNER', $9)`,
				id, slug, in.Theme, in.NameEN, in.NameVI, in.DescriptionEN, in.DescriptionVI, colors, actor); err != nil {
				return err
			}
			return audit(ctx, tx, actor, "designer.collection.create", id, map[string]any{"slug": slug})
		}
		var id uuid.UUID
		err := tx.QueryRow(ctx, `
			UPDATE cosmetics.collections SET theme_key = $3, name_en = $4, name_vi = $5, description_en = nullif($6, ''),
			       description_vi = nullif($7, ''), colors = $8, updated_at = now(), version = version + 1
			WHERE slug = $1 AND origin = 'DESIGNER' AND version = $2
			RETURNING id`, slug, in.Expected, in.Theme, in.NameEN, in.NameVI, in.DescriptionEN, in.DescriptionVI, colors).Scan(&id)
		if errors.Is(err, pgx.ErrNoRows) {
			return s.missingOrConflict(ctx, tx, `SELECT EXISTS (SELECT 1 FROM cosmetics.collections WHERE slug = $1 AND origin = 'DESIGNER')`, slug)
		}
		if err != nil {
			return err
		}
		return audit(ctx, tx, actor, "designer.collection.update", id, map[string]any{"slug": slug})
	})
	if err != nil {
		return ports.DesignerCollection{}, err
	}
	w, err := s.Workspace(ctx)
	if err != nil {
		return ports.DesignerCollection{}, err
	}
	for _, c := range w.Collections {
		if c.Slug == slug {
			return c, nil
		}
	}
	return ports.DesignerCollection{}, ports.ErrNotFound
}

func (s *Store) missingOrConflict(ctx context.Context, tx pgx.Tx, existsSQL, slug string) error {
	var exists bool
	if err := tx.QueryRow(ctx, existsSQL, slug).Scan(&exists); err != nil {
		return err
	}
	if exists {
		return ports.ErrConflict
	}
	return ports.ErrNotFound
}

// SaveSet creates or edits a pack inside a designer collection. The items it
// names are checked against their kinds and states in the same transaction.
func (s *Store) SaveSet(ctx context.Context, actor uuid.UUID, in ports.SetInput) (ports.DesignerSet, error) {
	slug := in.Slug
	var price *int64
	var currency *string
	if in.Price != nil {
		price, currency = &in.Price.AmountMinor, &in.Price.Currency
	}
	err := pgx.BeginFunc(ctx, s.Pool, func(tx pgx.Tx) error {
		colID, err := collectionID(ctx, tx, in.Collection)
		if err != nil {
			return err
		}
		slugs := make([]string, 0, len(in.Slots))
		for _, v := range in.Slots {
			slugs = append(slugs, v)
		}
		rows, err := tx.Query(ctx, `
			SELECT i.id, i.slug, i.kind, i.status, coalesce((SELECT array_agg(slot_key) FROM cosmetics.item_slots s WHERE s.item_id = i.id), '{}'),
			       i.origin = 'DESIGNER'
			FROM cosmetics.items i WHERE i.slug = ANY($1)`, slugs)
		if err != nil {
			return err
		}
		items := map[string]domain.Item{}
		ids := map[string]uuid.UUID{}
		for rows.Next() {
			var id uuid.UUID
			var it domain.Item
			if err := rows.Scan(&id, &it.Slug, &it.Kind, &it.Status, &it.Slots, &it.Designer); err != nil {
				rows.Close()
				return err
			}
			items[it.Slug], ids[it.Slug] = it, id
		}
		rows.Close()
		if err := rows.Err(); err != nil {
			return err
		}
		if err := domain.ValidatePack(in.Slots, items); err != nil {
			return err
		}
		var setID uuid.UUID
		if slug == "" {
			slug = mintSlug()
			setID = newID()
			if _, err := tx.Exec(ctx, `
				INSERT INTO cosmetics.decorated_sets (id, slug, collection_id, name_en, name_vi, description_en, description_vi, status, sort_order,
				    origin, created_by, price_minor, currency)
				VALUES ($1, $2, $3, $4, $5, nullif($6, ''), nullif($7, ''), 'DRAFT',
				    100 + (SELECT count(*) FROM cosmetics.decorated_sets WHERE origin = 'DESIGNER'), 'DESIGNER', $8, $9, $10)`,
				setID, slug, colID, in.NameEN, in.NameVI, in.DescriptionEN, in.DescriptionVI, actor, price, currency); err != nil {
				return err
			}
		} else {
			err := tx.QueryRow(ctx, `
				UPDATE cosmetics.decorated_sets SET collection_id = $3, name_en = $4, name_vi = $5, description_en = nullif($6, ''),
				       description_vi = nullif($7, ''), price_minor = $8, currency = $9, updated_at = now(), version = version + 1
				WHERE slug = $1 AND origin = 'DESIGNER' AND version = $2 AND status <> 'RETIRED'
				RETURNING id`, slug, in.Expected, colID, in.NameEN, in.NameVI, in.DescriptionEN, in.DescriptionVI, price, currency).Scan(&setID)
			if errors.Is(err, pgx.ErrNoRows) {
				return s.missingOrConflict(ctx, tx, `SELECT EXISTS (SELECT 1 FROM cosmetics.decorated_sets WHERE slug = $1 AND origin = 'DESIGNER')`, slug)
			}
			if err != nil {
				return err
			}
			if _, err := tx.Exec(ctx, `DELETE FROM cosmetics.decorated_set_slots WHERE set_id = $1`, setID); err != nil {
				return err
			}
		}
		for slot, item := range in.Slots {
			if _, err := tx.Exec(ctx, `INSERT INTO cosmetics.decorated_set_slots (set_id, slot_key, item_id) VALUES ($1, $2, $3)`,
				setID, slot, ids[item]); err != nil {
				return err
			}
		}
		return audit(ctx, tx, actor, "designer.set.save", setID, map[string]any{"slug": slug, "slots": in.Slots, "price_minor": price})
	})
	if err != nil {
		return ports.DesignerSet{}, err
	}
	sets, err := s.sets(ctx, s.Pool, `d.slug = $1`, []any{slug})
	if err != nil {
		return ports.DesignerSet{}, err
	}
	if len(sets) == 0 {
		return ports.DesignerSet{}, ports.ErrNotFound
	}
	return sets[0], nil
}

// Publish makes a designer collection, its packs and every item they use (or
// that belongs to the collection) visible, all or nothing. A pack needs two
// slots; every uploaded asset it draws must still be READY.
func (s *Store) Publish(ctx context.Context, actor uuid.UUID, collection string, expected int64) (ports.PublishResult, error) {
	var res ports.PublishResult
	err := pgx.BeginFunc(ctx, s.Pool, func(tx pgx.Tx) error {
		var colID uuid.UUID
		var version int64
		var status string
		err := tx.QueryRow(ctx, `SELECT id, version, status FROM cosmetics.collections WHERE slug = $1 AND origin = 'DESIGNER' FOR UPDATE`,
			collection).Scan(&colID, &version, &status)
		if errors.Is(err, pgx.ErrNoRows) {
			return ports.ErrNotFound
		}
		if err != nil {
			return err
		}
		if version != expected {
			return ports.ErrConflict
		}
		var packs, small int
		if err := tx.QueryRow(ctx, `
			SELECT count(*), count(*) FILTER (WHERE (SELECT count(*) FROM cosmetics.decorated_set_slots s WHERE s.set_id = d.id) < 2)
			FROM cosmetics.decorated_sets d WHERE d.collection_id = $1 AND d.status <> 'RETIRED'`, colID).Scan(&packs, &small); err != nil {
			return err
		}
		if packs == 0 {
			return fmt.Errorf("%w: add at least one pack before publishing", ports.ErrInvalid)
		}
		if small > 0 {
			return fmt.Errorf("%w: every pack needs at least two effects", ports.ErrInvalid)
		}
		// Items to publish: the collection's own items and every item its packs use.
		rows, err := tx.Query(ctx, `
			SELECT i.id, r.render_spec
			FROM cosmetics.items i JOIN cosmetics.item_revisions r ON r.item_id = i.id AND r.revision = i.current_revision
			WHERE (i.status = 'DRAFT' AND (i.collection_id = $1 OR i.id IN (
			    SELECT ds.item_id FROM cosmetics.decorated_set_slots ds JOIN cosmetics.decorated_sets d ON d.id = ds.set_id
			    WHERE d.collection_id = $1 AND d.status <> 'RETIRED')))
			   -- Items an unpublished pack had taken off sale come back with it.
			   OR (i.status = 'RETIRED' AND i.origin = 'DESIGNER' AND i.id IN (
			    SELECT ds.item_id FROM cosmetics.decorated_set_slots ds JOIN cosmetics.decorated_sets d ON d.id = ds.set_id
			    WHERE d.collection_id = $1 AND d.status <> 'RETIRED'))
			FOR UPDATE OF i`, colID)
		if err != nil {
			return err
		}
		var ids []uuid.UUID
		var assets []string
		for rows.Next() {
			var id uuid.UUID
			var raw []byte
			if err := rows.Scan(&id, &raw); err != nil {
				rows.Close()
				return err
			}
			ids = append(ids, id) // IN (...) yields each item once
			var spec domain.RenderSpec
			_ = json.Unmarshal(raw, &spec)
			assets = append(assets, spec.UploadedAssetIDs()...) // main and scene sprites
		}
		rows.Close()
		if err := rows.Err(); err != nil {
			return err
		}
		if len(assets) > 0 {
			var notReady int
			if err := tx.QueryRow(ctx, `
				SELECT count(*) FROM unnest($1::uuid[]) a(id)
				WHERE NOT EXISTS (SELECT 1 FROM cosmetics.assets x WHERE x.id = a.id AND x.state = 'READY')`, assets).Scan(&notReady); err != nil {
				return err
			}
			if notReady > 0 {
				return fmt.Errorf("%w: an effect uses an asset that is no longer in the library", ports.ErrInvalid)
			}
		}
		if len(ids) > 0 {
			if _, err := tx.Exec(ctx, `UPDATE cosmetics.items SET status = 'PUBLISHED', updated_at = now(), version = version + 1 WHERE id = ANY($1)`, ids); err != nil {
				return err
			}
		}
		tag, err := tx.Exec(ctx, `UPDATE cosmetics.decorated_sets SET status = 'PUBLISHED', updated_at = now(), version = version + 1
			WHERE collection_id = $1 AND status = 'DRAFT'`, colID)
		if err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `UPDATE cosmetics.collections SET status = 'PUBLISHED', updated_at = now(), version = version + 1 WHERE id = $1`, colID); err != nil {
			return err
		}
		res = ports.PublishResult{Items: len(ids), Sets: int(tag.RowsAffected())}
		return audit(ctx, tx, actor, "designer.collection.publish", colID, map[string]any{"slug": collection, "items": res.Items, "sets": res.Sets})
	})
	return res, err
}

// UnpublishSet takes a published (or retired) pack off the Shop and back to a
// draft the designer can edit and publish again. Items no other published
// pack uses leave the Shop too (RETIRED: owners keep and wear them). A
// collection left without published packs goes back to a draft.
func (s *Store) UnpublishSet(ctx context.Context, actor uuid.UUID, set string, expected int64) (ports.DesignerSet, error) {
	err := pgx.BeginFunc(ctx, s.Pool, func(tx pgx.Tx) error {
		var setID, colID uuid.UUID
		err := tx.QueryRow(ctx, `
			UPDATE cosmetics.decorated_sets SET status = 'DRAFT', updated_at = now(), version = version + 1
			WHERE slug = $1 AND origin = 'DESIGNER' AND version = $2 AND status IN ('PUBLISHED', 'RETIRED')
			RETURNING id, collection_id`, set, expected).Scan(&setID, &colID)
		if errors.Is(err, pgx.ErrNoRows) {
			var status string
			e := tx.QueryRow(ctx, `SELECT status FROM cosmetics.decorated_sets WHERE slug = $1 AND origin = 'DESIGNER'`, set).Scan(&status)
			switch {
			case errors.Is(e, pgx.ErrNoRows):
				return ports.ErrNotFound
			case e != nil:
				return e
			case status == "DRAFT":
				return fmt.Errorf("%w: the pack is already a draft", ports.ErrInvalid)
			}
			return ports.ErrConflict
		}
		if err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `
			UPDATE cosmetics.items i SET status = 'RETIRED', updated_at = now(), version = i.version + 1
			WHERE i.status = 'PUBLISHED' AND i.origin = 'DESIGNER'
			  AND i.id IN (SELECT item_id FROM cosmetics.decorated_set_slots WHERE set_id = $1)
			  AND NOT EXISTS (SELECT 1 FROM cosmetics.decorated_set_slots o JOIN cosmetics.decorated_sets d ON d.id = o.set_id
			                  WHERE o.item_id = i.id AND d.id <> $1 AND d.status = 'PUBLISHED')`, setID); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `
			UPDATE cosmetics.collections c SET status = 'DRAFT', updated_at = now(), version = c.version + 1
			WHERE c.id = $1 AND c.status <> 'DRAFT'
			  AND NOT EXISTS (SELECT 1 FROM cosmetics.decorated_sets d WHERE d.collection_id = c.id AND d.status = 'PUBLISHED')`, colID); err != nil {
			return err
		}
		return audit(ctx, tx, actor, "designer.set.unpublish", setID, map[string]any{"slug": set})
	})
	if err != nil {
		return ports.DesignerSet{}, err
	}
	sets, err := s.sets(ctx, s.Pool, `d.slug = $1`, []any{set})
	if err != nil {
		return ports.DesignerSet{}, err
	}
	if len(sets) == 0 {
		return ports.DesignerSet{}, ports.ErrNotFound
	}
	return sets[0], nil
}

// Retire stops offering a collection and its packs. Items stay RETIRED-visible
// to their owners (grants and loadouts are untouched).
func (s *Store) Retire(ctx context.Context, actor uuid.UUID, collection string, expected int64) error {
	return pgx.BeginFunc(ctx, s.Pool, func(tx pgx.Tx) error {
		var colID uuid.UUID
		err := tx.QueryRow(ctx, `
			UPDATE cosmetics.collections SET status = 'RETIRED', updated_at = now(), version = version + 1
			WHERE slug = $1 AND origin = 'DESIGNER' AND version = $2 RETURNING id`, collection, expected).Scan(&colID)
		if errors.Is(err, pgx.ErrNoRows) {
			return s.missingOrConflict(ctx, tx, `SELECT EXISTS (SELECT 1 FROM cosmetics.collections WHERE slug = $1 AND origin = 'DESIGNER')`, collection)
		}
		if err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `UPDATE cosmetics.decorated_sets SET status = 'RETIRED', updated_at = now(), version = version + 1
			WHERE collection_id = $1 AND status <> 'RETIRED'`, colID); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `UPDATE cosmetics.items SET status = 'RETIRED', updated_at = now(), version = version + 1
			WHERE collection_id = $1 AND status = 'PUBLISHED'`, colID); err != nil {
			return err
		}
		return audit(ctx, tx, actor, "designer.collection.retire", colID, map[string]any{"slug": collection})
	})
}
