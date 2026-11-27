package postgres

import (
	"context"
	"errors"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/devcldkai229/glitch/services/messaging/internal/domain/sticker"
	"github.com/devcldkai229/glitch/services/messaging/internal/ports"
)

// StickerRepo reads the sticker catalog and the caller's favorites/recents.
type StickerRepo struct {
	pool *pgxpool.Pool
}

// NewStickerRepo constructs a StickerRepo.
func NewStickerRepo(pool *pgxpool.Pool) *StickerRepo { return &StickerRepo{pool: pool} }

const stickerItemCols = `st.id, st.pack_id, st.name_en, st.name_vi, st.emoji, st.animated, st.width, st.height`

func scanStickerItems(rows pgx.Rows) ([]ports.StickerItem, error) {
	defer rows.Close()
	out := []ports.StickerItem{}
	for rows.Next() {
		var s ports.StickerItem
		if err := rows.Scan(&s.ID, &s.PackID, &s.Name, &s.NameVi, &s.Emoji, &s.Animated, &s.Width, &s.Height); err != nil {
			return nil, err
		}
		out = append(out, s)
	}
	return out, rows.Err()
}

// ListPacks returns ACTIVE packs (emoji first, then stickers) — a few dozen rows.
func (r *StickerRepo) ListPacks(ctx context.Context) ([]ports.StickerPack, error) {
	rows, err := r.pool.Query(ctx, `
		SELECT id, slug, name_en, name_vi, kind, category, source, license, attribution, source_url,
		       animated, sticker_count, tray_sticker_id
		FROM messaging.sticker_packs
		WHERE state = 'ACTIVE' AND sticker_count > 0
		ORDER BY kind DESC, position, id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []ports.StickerPack{}
	for rows.Next() {
		var p ports.StickerPack
		if err := rows.Scan(&p.ID, &p.Slug, &p.Name, &p.NameVi, &p.Kind, &p.Category, &p.Source, &p.License,
			&p.Attribution, &p.SourceURL, &p.Animated, &p.StickerCount, &p.TrayStickerID); err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

// ListPackStickers pages a pack by position (keyset on uq_stickers_pack_position).
func (r *StickerRepo) ListPackStickers(ctx context.Context, packID uuid.UUID, afterPosition, limit int) ([]ports.StickerItem, error) {
	rows, err := r.pool.Query(ctx, `
		SELECT `+stickerItemCols+`
		FROM messaging.stickers st
		JOIN messaging.sticker_packs p ON p.id = st.pack_id AND p.state = 'ACTIVE'
		WHERE st.pack_id = $1 AND st.position > $2 AND st.state = 'ACTIVE'
		ORDER BY st.position
		LIMIT $3`, packID, afterPosition, limit)
	if err != nil {
		return nil, err
	}
	return scanStickerItems(rows)
}

// Search matches folded terms: exact keyword hits use idx_stickers_keywords
// (GIN, &&); a prefix of the last word also matches names/keywords so typing
// "meo" finds "meo con". The catalog is a few thousand rows.
func (r *StickerRepo) Search(ctx context.Context, terms []string, limit int) ([]ports.StickerItem, error) {
	if len(terms) == 0 {
		return []ports.StickerItem{}, nil
	}
	prefix := terms[len(terms)-1] + "%"
	phrase := strings.Join(terms, " ")
	rows, err := r.pool.Query(ctx, `
		SELECT `+stickerItemCols+`
		FROM messaging.stickers st
		JOIN messaging.sticker_packs p ON p.id = st.pack_id AND p.state = 'ACTIVE'
		WHERE st.state = 'ACTIVE'
		  AND (st.keywords && $1
		       OR EXISTS (SELECT 1 FROM unnest(st.keywords) k WHERE k LIKE $2 OR k = $3))
		ORDER BY (st.keywords @> $1) DESC, p.kind, p.position, st.position
		LIMIT $4`, terms, prefix, phrase, limit)
	if err != nil {
		return nil, err
	}
	return scanStickerItems(rows)
}

// GetFile returns the S3 object for a sticker variant (ACTIVE only).
func (r *StickerRepo) GetFile(ctx context.Context, id uuid.UUID, thumb bool) (ports.StickerFile, error) {
	var f ports.StickerFile
	var full, small string
	err := r.pool.QueryRow(ctx, `
		SELECT st.object_key, st.thumb_object_key, st.content_type, encode(st.sha256, 'hex')
		FROM messaging.stickers st
		JOIN messaging.sticker_packs p ON p.id = st.pack_id AND p.state = 'ACTIVE'
		WHERE st.id = $1 AND st.state = 'ACTIVE'`, id).Scan(&full, &small, &f.ContentType, &f.SHA256)
	if errors.Is(err, pgx.ErrNoRows) {
		return ports.StickerFile{}, ports.ErrNotFound
	}
	if err != nil {
		return ports.StickerFile{}, err
	}
	f.ObjectKey = full
	if thumb {
		f.ObjectKey, f.ContentType = small, "image/webp"
		f.SHA256 = strings.TrimSuffix(strings.TrimPrefix(small, "stickers/thumbs/"), ".webp")
	}
	return f, nil
}

// Favorites lists the user's favorite stickers, newest first.
func (r *StickerRepo) Favorites(ctx context.Context, userID uuid.UUID) ([]ports.StickerItem, error) {
	rows, err := r.pool.Query(ctx, `
		SELECT `+stickerItemCols+`
		FROM messaging.sticker_favorites f
		JOIN messaging.stickers st ON st.id = f.sticker_id AND st.state = 'ACTIVE'
		JOIN messaging.sticker_packs p ON p.id = st.pack_id AND p.state = 'ACTIVE'
		WHERE f.user_id = $1
		ORDER BY f.created_at DESC
		LIMIT $2`, userID, sticker.MaxFavorites)
	if err != nil {
		return nil, err
	}
	return scanStickerItems(rows)
}

// AddFavorite is idempotent; refuses past MaxFavorites and unknown stickers.
func (r *StickerRepo) AddFavorite(ctx context.Context, userID, stickerID uuid.UUID) error {
	tag, err := r.pool.Exec(ctx, `
		INSERT INTO messaging.sticker_favorites (user_id, sticker_id)
		SELECT $1, st.id FROM messaging.stickers st
		WHERE st.id = $2 AND st.state = 'ACTIVE'
		  AND (SELECT count(*) FROM messaging.sticker_favorites WHERE user_id = $1) < $3
		ON CONFLICT (user_id, sticker_id) DO NOTHING`, userID, stickerID, sticker.MaxFavorites)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		var exists bool
		if err := r.pool.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM messaging.sticker_favorites WHERE user_id = $1 AND sticker_id = $2)`,
			userID, stickerID).Scan(&exists); err != nil {
			return err
		}
		if !exists {
			return ports.ErrStickerInvalid
		}
	}
	return nil
}

// RemoveFavorite is idempotent.
func (r *StickerRepo) RemoveFavorite(ctx context.Context, userID, stickerID uuid.UUID) error {
	_, err := r.pool.Exec(ctx, `DELETE FROM messaging.sticker_favorites WHERE user_id = $1 AND sticker_id = $2`, userID, stickerID)
	return err
}

// Recents lists recently sent stickers, newest first.
func (r *StickerRepo) Recents(ctx context.Context, userID uuid.UUID) ([]ports.StickerItem, error) {
	rows, err := r.pool.Query(ctx, `
		SELECT `+stickerItemCols+`
		FROM messaging.sticker_recents rc
		JOIN messaging.stickers st ON st.id = rc.sticker_id AND st.state = 'ACTIVE'
		JOIN messaging.sticker_packs p ON p.id = st.pack_id AND p.state = 'ACTIVE'
		WHERE rc.user_id = $1
		ORDER BY rc.used_at DESC
		LIMIT $2`, userID, sticker.MaxRecents)
	if err != nil {
		return nil, err
	}
	return scanStickerItems(rows)
}
