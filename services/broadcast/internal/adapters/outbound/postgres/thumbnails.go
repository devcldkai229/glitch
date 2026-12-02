package postgres

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/devcldkai229/glitch/services/broadcast/internal/ports"
)

// ClaimThumbnail: PK upsert, guarded so only a stale claim is taken over.
func (s *Store) ClaimThumbnail(ctx context.Context, id uuid.UUID, generation int, every time.Duration, now time.Time) (bool, error) {
	tag, err := s.Pool.Exec(ctx, `INSERT INTO broadcast.broadcast_thumbnails (broadcast_id, generation, claimed_at) VALUES ($1, $2, $3)
		ON CONFLICT (broadcast_id) DO UPDATE SET claimed_at = EXCLUDED.claimed_at
		WHERE broadcast.broadcast_thumbnails.claimed_at < $4`, id, generation, now, now.Add(-every))
	if err != nil {
		return false, err
	}
	return tag.RowsAffected() == 1, nil
}

// SaveThumbnail overwrites the broadcast's thumbnail.
func (s *Store) SaveThumbnail(ctx context.Context, id uuid.UUID, generation int, jpeg []byte, now time.Time) error {
	_, err := s.Pool.Exec(ctx, `UPDATE broadcast.broadcast_thumbnails SET image = $2, generation = $3, taken_at = $4
		WHERE broadcast_id = $1`, id, jpeg, generation, now)
	return err
}

// ThumbnailAt: PK lookup, no image bytes.
func (s *Store) ThumbnailAt(ctx context.Context, id uuid.UUID) (*time.Time, error) {
	var at *time.Time
	err := s.Pool.QueryRow(ctx, `SELECT taken_at FROM broadcast.broadcast_thumbnails WHERE broadcast_id = $1`, id).Scan(&at)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	return at, err
}

// Thumbnail: PK lookup.
func (s *Store) Thumbnail(ctx context.Context, id uuid.UUID) ([]byte, time.Time, error) {
	var img []byte
	var at *time.Time
	err := s.Pool.QueryRow(ctx, `SELECT image, taken_at FROM broadcast.broadcast_thumbnails WHERE broadcast_id = $1`, id).Scan(&img, &at)
	if errors.Is(err, pgx.ErrNoRows) || (err == nil && (img == nil || at == nil)) {
		return nil, time.Time{}, ports.ErrNotFound
	}
	if err != nil {
		return nil, time.Time{}, err
	}
	return img, *at, nil
}
