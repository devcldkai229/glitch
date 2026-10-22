package avatar

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"path"
	"strings"
	"time"

	"github.com/devcldkai229/glitch/services/identity/internal/adapters/outbound/postgres"
	"github.com/devcldkai229/glitch/services/identity/internal/adapters/outbound/s3store"
	"github.com/devcldkai229/glitch/services/identity/internal/domain/userprofile"
	"github.com/devcldkai229/glitch/services/identity/internal/ports"
	"github.com/google/uuid"
)

const MaxAvatarBytes = 5 << 20 // 5 MiB

var (
	ErrInvalidInput  = errors.New("avatar: invalid input")
	ErrNotFound      = errors.New("avatar: profile not found")
	ErrForbidden     = errors.New("avatar: forbidden")
	ErrObjectMissing = errors.New("avatar: object missing")
	ErrUnavailable   = errors.New("avatar: store unavailable")
)

var allowedMIME = map[string]string{
	"image/jpeg": ".jpg",
	"image/png":  ".png",
	"image/webp": ".webp",
}

// IntentHandler issues a LocalStack presigned PUT for avatar upload.
type IntentHandler struct {
	Profiles ports.ProfileRepository
	Store    ports.ObjectStore
}

type IntentInput struct {
	Issuer      string
	Subject     string
	ContentType string
	Size        int64
}

type IntentResult struct {
	ObjectKey   string
	UploadURL   string
	ExpiresIn   int
	MaxBytes    int64
	ContentType string
}

func (h *IntentHandler) Handle(ctx context.Context, in IntentInput) (IntentResult, error) {
	p, err := requireActiveProfile(ctx, h.Profiles, in.Issuer, in.Subject)
	if err != nil {
		return IntentResult{}, err
	}
	ct := strings.ToLower(strings.TrimSpace(in.ContentType))
	ext, ok := allowedMIME[ct]
	if !ok {
		return IntentResult{}, ErrInvalidInput
	}
	if in.Size <= 0 || in.Size > MaxAvatarBytes {
		return IntentResult{}, ErrInvalidInput
	}
	id, err := uuid.NewV7()
	if err != nil {
		return IntentResult{}, err
	}
	key := path.Join("avatars", p.ID.String(), id.String()+ext)
	url, err := h.Store.PresignPut(ctx, key, ct, in.Size)
	if err != nil {
		return IntentResult{}, fmt.Errorf("%w: %v", ErrUnavailable, err)
	}
	return IntentResult{
		ObjectKey:   key,
		UploadURL:   url,
		ExpiresIn:   300,
		MaxBytes:    MaxAvatarBytes,
		ContentType: ct,
	}, nil
}

// CompleteHandler verifies the uploaded object and persists avatar_object_key.
type CompleteHandler struct {
	Profiles ports.ProfileRepository
	Store    ports.ObjectStore
	Now      func() time.Time
}

type CompleteInput struct {
	Issuer    string
	Subject   string
	ObjectKey string
}

func (h *CompleteHandler) now() time.Time {
	if h.Now != nil {
		return h.Now().UTC()
	}
	return time.Now().UTC()
}

func (h *CompleteHandler) Handle(ctx context.Context, in CompleteInput) (userprofile.Profile, error) {
	p, err := requireActiveProfile(ctx, h.Profiles, in.Issuer, in.Subject)
	if err != nil {
		return userprofile.Profile{}, err
	}
	key := strings.TrimSpace(in.ObjectKey)
	prefix := "avatars/" + p.ID.String() + "/"
	if key == "" || !strings.HasPrefix(key, prefix) || strings.Contains(key, "..") {
		return userprofile.Profile{}, ErrInvalidInput
	}

	ct, size, err := h.Store.HeadObject(ctx, key)
	if err != nil {
		if errors.Is(err, s3store.ErrNotFound) {
			return userprofile.Profile{}, ErrObjectMissing
		}
		return userprofile.Profile{}, fmt.Errorf("%w: %v", ErrUnavailable, err)
	}
	if size <= 0 || size > MaxAvatarBytes {
		return userprofile.Profile{}, ErrInvalidInput
	}
	ct = strings.ToLower(strings.TrimSpace(ct))
	if _, ok := allowedMIME[ct]; !ok {
		// Some LocalStack builds omit Content-Type; fall back to magic bytes only.
		if ct != "" && ct != "application/octet-stream" && ct != "binary/octet-stream" {
			return userprofile.Profile{}, ErrInvalidInput
		}
	}

	head, err := h.Store.GetObjectHeadBytes(ctx, key, 16)
	if err != nil {
		return userprofile.Profile{}, fmt.Errorf("%w: %v", ErrUnavailable, err)
	}
	if !looksLikeImage(head) {
		return userprofile.Profile{}, ErrInvalidInput
	}

	now := h.now()
	p.AvatarKind = userprofile.AvatarKindObject
	p.AvatarObjectKey = &key
	p.AvatarStyle = nil
	p.AvatarSeed = nil
	p.UpdatedAt = now
	p.Version++
	if err := h.Profiles.Update(ctx, p); err != nil {
		return userprofile.Profile{}, err
	}
	return p, nil
}

// AccessHandler returns a short-lived GET URL for the current OBJECT avatar.
type AccessHandler struct {
	Profiles ports.ProfileRepository
	Store    ports.ObjectStore
}

type AccessResult struct {
	URL       string
	ExpiresIn int
}

func (h *AccessHandler) Handle(ctx context.Context, issuer, subject string) (AccessResult, error) {
	p, err := requireActiveProfile(ctx, h.Profiles, issuer, subject)
	if err != nil {
		return AccessResult{}, err
	}
	if p.AvatarKind != userprofile.AvatarKindObject || p.AvatarObjectKey == nil || *p.AvatarObjectKey == "" {
		return AccessResult{}, ErrNotFound
	}
	url, err := h.Store.PresignGet(ctx, *p.AvatarObjectKey)
	if err != nil {
		return AccessResult{}, fmt.Errorf("%w: %v", ErrUnavailable, err)
	}
	return AccessResult{URL: url, ExpiresIn: 300}, nil
}

func requireActiveProfile(ctx context.Context, repo ports.ProfileRepository, issuer, subject string) (userprofile.Profile, error) {
	if issuer == "" || subject == "" {
		return userprofile.Profile{}, ErrInvalidInput
	}
	p, err := repo.FindByOIDC(ctx, issuer, subject)
	if err != nil {
		if errors.Is(err, postgres.ErrNotFound) {
			return userprofile.Profile{}, ErrNotFound
		}
		return userprofile.Profile{}, err
	}
	if p.Status != userprofile.UserStatusActive {
		return userprofile.Profile{}, ErrForbidden
	}
	return p, nil
}

func looksLikeImage(b []byte) bool {
	if len(b) < 3 {
		return false
	}
	// JPEG
	if bytes.HasPrefix(b, []byte{0xff, 0xd8, 0xff}) {
		return true
	}
	// PNG
	if bytes.HasPrefix(b, []byte{0x89, 0x50, 0x4e, 0x47}) {
		return true
	}
	// WebP: RIFF....WEBP
	if len(b) >= 12 && bytes.HasPrefix(b, []byte("RIFF")) && bytes.Equal(b[8:12], []byte("WEBP")) {
		return true
	}
	return false
}
