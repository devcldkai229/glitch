// Package sticker serves the sticker picker: packs, pages, search, favorites,
// recents and the files themselves. The catalog is platform content (not
// community-scoped), so reading it needs only a signed-in ACTIVE user.
package sticker

import (
	"context"
	"errors"
	"io"
	"strings"
	"unicode/utf8"

	"github.com/google/uuid"

	"github.com/devcldkai229/glitch/services/messaging/internal/application/access"
	"github.com/devcldkai229/glitch/services/messaging/internal/application/apperrors"
	domain "github.com/devcldkai229/glitch/services/messaging/internal/domain/sticker"
	"github.com/devcldkai229/glitch/services/messaging/internal/ports"
)

// Handler bundles the picker reads and favorite writes.
type Handler struct {
	Users   ports.UserResolver
	Catalog ports.StickerCatalog
	// Objects is nil when object storage is not configured (file route answers 503).
	Objects ports.StickerObjects
	// PublicBaseURL, when set (e.g. the CloudFront domain of the public bucket),
	// makes the file route redirect to PublicBaseURL + "/" + object key instead
	// of streaming the bytes through this service.
	PublicBaseURL string
}

// Principal identifies the caller (from the verified access token).
type Principal struct{ Issuer, Subject string }

func (h *Handler) user(ctx context.Context, p Principal) (uuid.UUID, error) {
	id, _, err := h.Users.Resolve(ctx, p.Issuer, p.Subject)
	if err != nil {
		return uuid.Nil, access.MapResolveErr(err)
	}
	return id, nil
}

// Packs lists the ACTIVE packs.
func (h *Handler) Packs(ctx context.Context, p Principal) ([]ports.StickerPack, error) {
	if _, err := h.user(ctx, p); err != nil {
		return nil, err
	}
	return h.Catalog.ListPacks(ctx)
}

// PackPage returns up to PageSize stickers after position `after`; next is the
// cursor for the following page (-1 when done).
func (h *Handler) PackPage(ctx context.Context, p Principal, packID uuid.UUID, after int) ([]ports.StickerItem, int, error) {
	if packID == uuid.Nil || after < -1 {
		return nil, -1, apperrors.ErrInvalidInput
	}
	if _, err := h.user(ctx, p); err != nil {
		return nil, -1, err
	}
	items, err := h.Catalog.ListPackStickers(ctx, packID, after, domain.PageSize+1)
	if err != nil {
		return nil, -1, err
	}
	next := -1
	if len(items) > domain.PageSize {
		items = items[:domain.PageSize]
		next = after + domain.PageSize
	}
	return items, next, nil
}

// Search finds stickers by Vietnamese/English words (diacritics optional).
func (h *Handler) Search(ctx context.Context, p Principal, q string) ([]ports.StickerItem, error) {
	if utf8.RuneCountInString(q) > domain.MaxQueryRunes {
		return nil, apperrors.ErrInvalidInput
	}
	if _, err := h.user(ctx, p); err != nil {
		return nil, err
	}
	return h.Catalog.Search(ctx, domain.Terms(q), domain.MaxSearchResults)
}

// Favorites lists the caller's favorites.
func (h *Handler) Favorites(ctx context.Context, p Principal) ([]ports.StickerItem, error) {
	uid, err := h.user(ctx, p)
	if err != nil {
		return nil, err
	}
	return h.Catalog.Favorites(ctx, uid)
}

// SetFavorite adds (on=true) or removes a favorite; both are idempotent.
func (h *Handler) SetFavorite(ctx context.Context, p Principal, stickerID uuid.UUID, on bool) error {
	if stickerID == uuid.Nil {
		return apperrors.ErrInvalidInput
	}
	uid, err := h.user(ctx, p)
	if err != nil {
		return err
	}
	if !on {
		return h.Catalog.RemoveFavorite(ctx, uid, stickerID)
	}
	if err := h.Catalog.AddFavorite(ctx, uid, stickerID); errors.Is(err, ports.ErrStickerInvalid) {
		return apperrors.ErrStickerInvalid
	} else if err != nil {
		return err
	}
	return nil
}

// Recents lists the caller's recently sent stickers.
func (h *Handler) Recents(ctx context.Context, p Principal) ([]ports.StickerItem, error) {
	uid, err := h.user(ctx, p)
	if err != nil {
		return nil, err
	}
	return h.Catalog.Recents(ctx, uid)
}

// File opens a sticker variant for streaming; the caller sets immutable cache
// headers keyed by the content hash.
func (h *Handler) File(ctx context.Context, p Principal, id uuid.UUID, thumb bool) (io.ReadCloser, int64, ports.StickerFile, error) {
	if h.Objects == nil {
		return nil, 0, ports.StickerFile{}, apperrors.ErrUnavailable
	}
	f, err := h.locate(ctx, p, id, thumb)
	if err != nil {
		return nil, 0, ports.StickerFile{}, err
	}
	body, size, err := h.Objects.GetObject(ctx, f.ObjectKey)
	if err != nil {
		return nil, 0, ports.StickerFile{}, apperrors.ErrNotFound
	}
	return body, size, f, nil
}

// PublicURL returns the CDN URL of an ACTIVE sticker variant when
// PublicBaseURL is configured ("" otherwise). Same checks as File; no object read.
func (h *Handler) PublicURL(ctx context.Context, p Principal, id uuid.UUID, thumb bool) (string, error) {
	if h.PublicBaseURL == "" {
		return "", nil
	}
	f, err := h.locate(ctx, p, id, thumb)
	if err != nil {
		return "", err
	}
	return strings.TrimRight(h.PublicBaseURL, "/") + "/" + f.ObjectKey, nil
}

// locate resolves the caller and the ACTIVE sticker variant.
func (h *Handler) locate(ctx context.Context, p Principal, id uuid.UUID, thumb bool) (ports.StickerFile, error) {
	if id == uuid.Nil {
		return ports.StickerFile{}, apperrors.ErrInvalidInput
	}
	if _, err := h.user(ctx, p); err != nil {
		return ports.StickerFile{}, err
	}
	f, err := h.Catalog.GetFile(ctx, id, thumb)
	if errors.Is(err, ports.ErrNotFound) {
		return ports.StickerFile{}, apperrors.ErrNotFound
	}
	if err != nil {
		return ports.StickerFile{}, err
	}
	return f, nil
}
