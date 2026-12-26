package postgres

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	domain "github.com/devcldkai229/glitch/services/cosmetics/internal/domain/cosmetics"

	"github.com/devcldkai229/glitch/services/cosmetics/internal/ports"
)

const animationCols = `id, owner_id, name, format, content_sha256, object_key, bytes, width, height, fps, frames, has_audio,
	license, coalesce(attribution, ''), state, created_at, audio, variants`

func scanAnimation(row pgx.Row) (ports.Animation, error) {
	var a ports.Animation
	var audio, variants []byte
	err := row.Scan(&a.ID, &a.OwnerID, &a.Name, &a.Format, &a.SHA256, &a.ObjectKey, &a.Bytes, &a.Width, &a.Height, &a.FPS,
		&a.Frames, &a.HasAudio, &a.License, &a.Attribution, &a.State, &a.CreatedAt, &audio, &variants)
	if errors.Is(err, pgx.ErrNoRows) {
		return a, ports.ErrNotFound
	}
	if err == nil && len(audio) > 0 {
		err = json.Unmarshal(audio, &a.Audio)
	}
	if err == nil && len(variants) > 0 {
		err = json.Unmarshal(variants, &a.Variants)
	}
	return a, err
}

// CreateAnimation inserts the animation or returns the one with the same bytes.
func (s *Store) CreateAnimation(ctx context.Context, a ports.Animation) (ports.Animation, bool, error) {
	out, err := scanAnimation(s.Pool.QueryRow(ctx, `
		INSERT INTO cosmetics.animation_assets (id, owner_id, name, format, content_sha256, object_key, bytes, width, height,
		    fps, frames, has_audio, license, attribution, audio, variants)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, nullif($14, ''), $15, $16)
		ON CONFLICT (content_sha256) DO NOTHING
		RETURNING `+animationCols,
		newID(), a.OwnerID, a.Name, a.Format, a.SHA256, a.ObjectKey, a.Bytes, a.Width, a.Height, a.FPS, a.Frames, a.HasAudio,
		a.License, a.Attribution, audioJSON(a.Audio), variantsJSON(a.Variants)))
	if err == nil {
		return out, true, nil
	}
	if !errors.Is(err, ports.ErrNotFound) {
		return out, false, err
	}
	out, err = scanAnimation(s.Pool.QueryRow(ctx, `SELECT `+animationCols+` FROM cosmetics.animation_assets WHERE content_sha256 = $1`, a.SHA256))
	return out, false, err
}

func variantsJSON(v map[string]any) []byte {
	if len(v) == 0 {
		return []byte("{}")
	}
	raw, _ := json.Marshal(v)
	return raw
}

func audioJSON(a []ports.AnimationAudio) []byte {
	if len(a) == 0 {
		return []byte("[]")
	}
	raw, _ := json.Marshal(a)
	return raw
}

// SetAnimationAudio records the sounds of an animation stored without them.
func (s *Store) SetAnimationAudio(ctx context.Context, id uuid.UUID, audio []ports.AnimationAudio) (ports.Animation, error) {
	return scanAnimation(s.Pool.QueryRow(ctx, `UPDATE cosmetics.animation_assets SET audio = $2, has_audio = $3, updated_at = now(),
		version = version + 1 WHERE id = $1 RETURNING `+animationCols, id, audioJSON(audio), len(audio) > 0))
}

// Animations lists READY animations, newest first.
func (s *Store) Animations(ctx context.Context, limit int) ([]ports.Animation, error) {
	rows, err := s.Pool.Query(ctx, `SELECT `+animationCols+` FROM cosmetics.animation_assets
		WHERE state = 'READY' ORDER BY created_at DESC, id DESC LIMIT $1`, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []ports.Animation
	for rows.Next() {
		a, err := scanAnimation(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, a)
	}
	return out, rows.Err()
}

// Animation reads one animation.
func (s *Store) Animation(ctx context.Context, id uuid.UUID) (ports.Animation, error) {
	return scanAnimation(s.Pool.QueryRow(ctx, `SELECT `+animationCols+` FROM cosmetics.animation_assets WHERE id = $1`, id))
}

// AnimationBySHA reads the animation registered for these upload bytes (uq_animation_assets_content).
func (s *Store) AnimationBySHA(ctx context.Context, sum []byte) (ports.Animation, error) {
	return scanAnimation(s.Pool.QueryRow(ctx, `SELECT `+animationCols+` FROM cosmetics.animation_assets WHERE content_sha256 = $1`, sum))
}

// SetVideoVariants records re-encoded files of a VIDEO animation (same object keys).
func (s *Store) SetVideoVariants(ctx context.Context, id uuid.UUID, bytes int64, variants map[string]any) (ports.Animation, error) {
	return scanAnimation(s.Pool.QueryRow(ctx, `UPDATE cosmetics.animation_assets SET bytes = $2, variants = $3, updated_at = now(),
		version = version + 1 WHERE id = $1 AND format = 'VIDEO' RETURNING `+animationCols, id, bytes, variantsJSON(variants)))
}

// AnimationPublished reports whether a published or retired item revision
// draws the animation (then anyone may load it, like a sprite sheet).
func (s *Store) AnimationPublished(ctx context.Context, id uuid.UUID) (bool, error) {
	var ok bool
	err := s.Pool.QueryRow(ctx, `
		SELECT EXISTS (SELECT 1 FROM cosmetics.item_revisions r JOIN cosmetics.items i ON i.id = r.item_id
		               WHERE r.render_spec ->> 'asset' IN ($1, $2) AND i.status IN ('PUBLISHED', 'RETIRED'))`,
		"svga/"+id.String(), "video/"+id.String()).Scan(&ok)
	return ok, err
}

// checkAnimation refuses an svga/<id> or video/<id> render key that is not a
// READY animation of that format.
func checkAnimation(ctx context.Context, tx pgx.Tx, key string) error {
	format := domain.AnimationFormat(key)
	_, raw, _ := strings.Cut(key, "/")
	id, err := uuid.Parse(raw)
	if err != nil || format == "" {
		return fmt.Errorf("%w: unknown animation", ports.ErrInvalid)
	}
	var ok bool
	if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM cosmetics.animation_assets WHERE id = $1 AND state = 'READY' AND format = $2)`,
		id, format).Scan(&ok); err != nil {
		return err
	}
	if !ok {
		return fmt.Errorf("%w: animation is not in the library", ports.ErrInvalid)
	}
	return nil
}
