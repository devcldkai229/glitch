package postgres

import (
	"context"
	"errors"

	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/devcldkai229/glitch/services/publishing/internal/ports"
)

const collectionCols = `c.id, c.owner_user_id, c.kind, c.title, c.description, c.visibility, c.state, c.created_at, c.updated_at, c.version`

func scanCollection(row pgx.Row) (ports.Collection, error) {
	var c ports.Collection
	err := row.Scan(&c.ID, &c.OwnerID, &c.Kind, &c.Title, &c.Description, &c.Visibility, &c.State, &c.CreatedAt, &c.UpdatedAt, &c.Version)
	if errors.Is(err, pgx.ErrNoRows) {
		return c, ports.ErrNotFound
	}
	return c, err
}

func (s *Store) collections(ctx context.Context, sql string, args ...any) ([]ports.Collection, error) {
	rows, err := s.Pool.Query(ctx, sql, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []ports.Collection{}
	for rows.Next() {
		c, err := scanCollection(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

// CreateCollection inserts an ACTIVE collection.
func (s *Store) CreateCollection(ctx context.Context, c ports.Collection) error {
	_, err := s.Pool.Exec(ctx, `INSERT INTO publishing.glint_collections (id, owner_user_id, kind, title, description, visibility,
		state, created_at, updated_at) VALUES ($1,$2,$3,$4,$5,$6,'ACTIVE',$7,$7)`,
		c.ID, c.OwnerID, c.Kind, c.Title, c.Description, c.Visibility, c.CreatedAt)
	return err
}

// GetCollection: PK.
func (s *Store) GetCollection(ctx context.Context, id uuid.UUID) (ports.Collection, error) {
	return scanCollection(s.Pool.QueryRow(ctx, `SELECT `+collectionCols+` FROM publishing.glint_collections c
		WHERE c.id = $1 AND c.state = 'ACTIVE'`, id))
}

// ListCollections: idx_glint_collections_owner.
func (s *Store) ListCollections(ctx context.Context, owner uuid.UUID) ([]ports.Collection, error) {
	return s.collections(ctx, `SELECT `+collectionCols+` FROM publishing.glint_collections c
		WHERE c.owner_user_id = $1 AND c.state = 'ACTIVE' ORDER BY c.created_at DESC, c.id DESC LIMIT $2`,
		owner, ports.MaxCollectionsListed)
}

// Joined: idx_glint_collection_contributors_user.
func (s *Store) Joined(ctx context.Context, user uuid.UUID, states []string) ([]ports.Collection, error) {
	return s.collections(ctx, `SELECT `+collectionCols+` FROM publishing.glint_collection_contributors k
		JOIN publishing.glint_collections c ON c.id = k.collection_id
		WHERE k.user_id = $1 AND k.state = ANY($2) AND c.state = 'ACTIVE'
		ORDER BY k.updated_at DESC, c.id DESC LIMIT $3`, user, states, ports.MaxCollectionsListed)
}

// PatchCollection: optimistic version.
func (s *Store) PatchCollection(ctx context.Context, id uuid.UUID, version int64, title, description, visibility *string, now time.Time) (ports.Collection, error) {
	c, err := scanCollection(s.Pool.QueryRow(ctx, `UPDATE publishing.glint_collections c SET
		title = COALESCE($3, title), description = COALESCE($4, description), visibility = COALESCE($5, visibility),
		updated_at = $6, version = version + 1
		WHERE c.id = $1 AND c.version = $2 AND c.state = 'ACTIVE' RETURNING `+collectionCols, id, version, title, description, visibility, now))
	if errors.Is(err, ports.ErrNotFound) {
		return c, ports.ErrConflict
	}
	return c, err
}

// DeleteCollection marks it DELETED (items and contributors stay for audit).
func (s *Store) DeleteCollection(ctx context.Context, id uuid.UUID, now time.Time) error {
	_, err := s.Pool.Exec(ctx, `UPDATE publishing.glint_collections SET state = 'DELETED', updated_at = $2, version = version + 1
		WHERE id = $1 AND state = 'ACTIVE'`, id, now)
	return err
}

// Contributors: PK prefix.
func (s *Store) Contributors(ctx context.Context, id uuid.UUID) ([]ports.Contributor, error) {
	rows, err := s.Pool.Query(ctx, `SELECT user_id, state, invited_by, created_at FROM publishing.glint_collection_contributors
		WHERE collection_id = $1 ORDER BY created_at, user_id`, id)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []ports.Contributor{}
	for rows.Next() {
		var c ports.Contributor
		if err := rows.Scan(&c.UserID, &c.State, &c.InvitedBy, &c.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

// lockCollection serializes counted writes on one collection.
func lockCollection(ctx context.Context, tx pgx.Tx, id uuid.UUID) error {
	var x uuid.UUID
	err := tx.QueryRow(ctx, `SELECT id FROM publishing.glint_collections WHERE id = $1 AND state = 'ACTIVE' FOR UPDATE`, id).Scan(&x)
	if errors.Is(err, pgx.ErrNoRows) {
		return ports.ErrNotFound
	}
	return err
}

// Invite adds user as INVITED (or re-invites after LEFT / DECLINED).
func (s *Store) Invite(ctx context.Context, id, user, by uuid.UUID, now time.Time) error {
	return s.tx(ctx, func(tx pgx.Tx) error {
		if err := lockCollection(ctx, tx, id); err != nil {
			return err
		}
		var n int
		if err := tx.QueryRow(ctx, `SELECT count(*) FROM publishing.glint_collection_contributors
			WHERE collection_id = $1 AND state IN ('INVITED', 'ACTIVE') AND user_id <> $2`, id, user).Scan(&n); err != nil {
			return err
		}
		if n >= ports.MaxCollectionPeople {
			return ports.ErrLimit
		}
		_, err := tx.Exec(ctx, `INSERT INTO publishing.glint_collection_contributors (collection_id, user_id, state, invited_by, created_at, updated_at)
			VALUES ($1, $2, 'INVITED', $3, $4, $4)
			ON CONFLICT (collection_id, user_id) DO UPDATE SET state = 'INVITED', invited_by = $3, updated_at = $4
			WHERE publishing.glint_collection_contributors.state IN ('LEFT', 'DECLINED')`, id, user, by, now)
		return err
	})
}

// SetContributor is a guarded state move.
func (s *Store) SetContributor(ctx context.Context, id, user uuid.UUID, from []string, to string, now time.Time) (bool, error) {
	tag, err := s.Pool.Exec(ctx, `UPDATE publishing.glint_collection_contributors SET state = $4, updated_at = $5
		WHERE collection_id = $1 AND user_id = $2 AND state = ANY($3)`, id, user, from, to, now)
	if err != nil {
		return false, err
	}
	return tag.RowsAffected() == 1, nil
}

// Items: idx_glint_collection_items_order.
func (s *Store) Items(ctx context.Context, id uuid.UUID) ([]ports.CollectionItem, error) {
	rows, err := s.Pool.Query(ctx, `SELECT glint_id, position, state, added_by, milestone, created_at
		FROM publishing.glint_collection_items WHERE collection_id = $1 ORDER BY position, glint_id LIMIT $2`, id, ports.MaxCollectionItems)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []ports.CollectionItem{}
	for rows.Next() {
		var it ports.CollectionItem
		if err := rows.Scan(&it.GlintID, &it.Position, &it.State, &it.AddedBy, &it.Milestone, &it.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, it)
	}
	return out, rows.Err()
}

// AddItem appends at the end under the collection lock.
func (s *Store) AddItem(ctx context.Context, id uuid.UUID, it ports.CollectionItem, now time.Time) error {
	return s.tx(ctx, func(tx pgx.Tx) error {
		if err := lockCollection(ctx, tx, id); err != nil {
			return err
		}
		var n, next int
		if err := tx.QueryRow(ctx, `SELECT count(*), COALESCE(max(position) + 1, 0) FROM publishing.glint_collection_items
			WHERE collection_id = $1`, id).Scan(&n, &next); err != nil {
			return err
		}
		if n >= ports.MaxCollectionItems {
			return ports.ErrLimit
		}
		_, err := tx.Exec(ctx, `INSERT INTO publishing.glint_collection_items (collection_id, glint_id, position, state, added_by,
			milestone, created_at, updated_at) VALUES ($1,$2,$3,$4,$5,$6,$7,$7)`, id, it.GlintID, next, it.State, it.AddedBy, it.Milestone, now)
		var pg *pgconn.PgError
		if errors.As(err, &pg) && pg.Code == "23505" {
			return ports.ErrConflict
		}
		return err
	})
}

// UpdateItem changes state, milestone or position.
func (s *Store) UpdateItem(ctx context.Context, id, glintID uuid.UUID, state *string, milestone *string, clearMilestone bool, position *int, now time.Time) error {
	tag, err := s.Pool.Exec(ctx, `UPDATE publishing.glint_collection_items SET
		state = COALESCE($3, state),
		milestone = CASE WHEN $4::boolean THEN NULL WHEN $5::text IS NOT NULL THEN $5::text ELSE milestone END,
		position = COALESCE($6, position), updated_at = $7
		WHERE collection_id = $1 AND glint_id = $2`, id, glintID, state, clearMilestone, milestone, position, now)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ports.ErrNotFound
	}
	return nil
}

// RemoveItem deletes one item (the Glint itself is untouched).
func (s *Store) RemoveItem(ctx context.Context, id, glintID uuid.UUID) error {
	tag, err := s.Pool.Exec(ctx, `DELETE FROM publishing.glint_collection_items WHERE collection_id = $1 AND glint_id = $2`, id, glintID)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ports.ErrNotFound
	}
	return nil
}

// RemoveItemsBy deletes the items a contributor added.
func (s *Store) RemoveItemsBy(ctx context.Context, id, user uuid.UUID) error {
	_, err := s.Pool.Exec(ctx, `DELETE FROM publishing.glint_collection_items WHERE collection_id = $1 AND added_by = $2`, id, user)
	return err
}
