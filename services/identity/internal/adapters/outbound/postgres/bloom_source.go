package postgres

import (
	"context"
	"fmt"

	"github.com/google/uuid"
)

// EachHandle streams every normalized handle (keyset by id, pages of 1000)
// for the Bloom filter rebuild. Soft-deleted rows are included on purpose:
// a false positive falls through to the database, a false negative would 404.
func (r *ProfileRepo) EachHandle(ctx context.Context, yield func(string) error) error {
	after := uuid.Nil
	for {
		rows, err := r.db.Pool.Query(ctx, `SELECT id, handle_normalized FROM identity.user_profiles
			WHERE id > $1 AND handle_normalized IS NOT NULL AND handle_normalized <> '' ORDER BY id LIMIT 1000`, after)
		if err != nil {
			return fmt.Errorf("postgres: handle source: %w", err)
		}
		n := 0
		for rows.Next() {
			var id uuid.UUID
			var h string
			if err := rows.Scan(&id, &h); err != nil {
				rows.Close()
				return err
			}
			after = id
			n++
			if err := yield(h); err != nil {
				rows.Close()
				return err
			}
		}
		rows.Close()
		if err := rows.Err(); err != nil {
			return err
		}
		if n < 1000 {
			return nil
		}
	}
}

// CountProfiles sizes the Bloom filter.
func (r *ProfileRepo) CountProfiles(ctx context.Context) (int64, error) {
	var n int64
	err := r.db.Pool.QueryRow(ctx, `SELECT count(*) FROM identity.user_profiles`).Scan(&n)
	return n, err
}
