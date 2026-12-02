package postgres

import (
	"context"
	"fmt"

	"github.com/google/uuid"
)

// EachCommunityID streams every community id in primary-key order (keyset
// pages of 1000) for the Bloom filter rebuild. Deleted communities are
// included on purpose: their ids stay "possibly present" (false positives
// fall through to the database, never a false 404).
func (r *CommunityRepo) EachCommunityID(ctx context.Context, yield func(string) error) error {
	after := uuid.Nil
	for {
		rows, err := r.pool.Query(ctx, `SELECT id FROM community.communities WHERE id > $1 ORDER BY id LIMIT 1000`, after)
		if err != nil {
			return fmt.Errorf("postgres: bloom source: %w", err)
		}
		n := 0
		for rows.Next() {
			var id uuid.UUID
			if err := rows.Scan(&id); err != nil {
				rows.Close()
				return err
			}
			after = id
			n++
			if err := yield(id.String()); err != nil {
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

// CountCommunities sizes the Bloom filter.
func (r *CommunityRepo) CountCommunities(ctx context.Context) (int64, error) {
	var n int64
	err := r.pool.QueryRow(ctx, `SELECT count(*) FROM community.communities`).Scan(&n)
	return n, err
}
