// Package upload implements attachment uploads (plan §3.6, FR-047…FR-049):
// #23 intent + presigned PUT, #24 complete (verify in storage), #25 presigned GET.
package upload

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/devcldkai229/glitch/services/messaging/internal/application/access"
	"github.com/devcldkai229/glitch/services/messaging/internal/application/apperrors"
	"github.com/devcldkai229/glitch/services/messaging/internal/domain/asset"
	"github.com/devcldkai229/glitch/services/messaging/internal/domain/message"
	"github.com/devcldkai229/glitch/services/messaging/internal/ports"
	"github.com/google/uuid"
)

// CreateInput is #23 POST /v1/channels/{cid}/uploads.
type CreateInput struct {
	Issuer      string
	Subject     string
	ChannelID   uuid.UUID
	Filename    string
	ContentType string
	Size        int64
}

// CreateResult is the asset id and a PUT URL bound to Content-Type and Content-Length.
type CreateResult struct {
	AssetID     uuid.UUID
	UploadURL   string
	ContentType string
	Size        int64
	ExpiresAt   time.Time
}

// Create handles #23.
type Create struct {
	Users    ports.UserResolver
	Authz    ports.AuthzChecker
	Repo     ports.AssetRepository
	Store    ports.ObjectStore
	Bucket   string
	MaxBytes int64
	Now      func() time.Time
}

// Handle validates before any I/O, signs locally (no network), then inserts with
// the hourly quota in one statement. The object key is server-generated.
func (h *Create) Handle(ctx context.Context, in CreateInput) (CreateResult, error) {
	if h.Store == nil {
		return CreateResult{}, apperrors.ErrUnavailable
	}
	maxBytes := h.MaxBytes
	if maxBytes <= 0 {
		maxBytes = asset.DefaultMaxBytes
	}
	if in.ChannelID == uuid.Nil || in.Size <= 0 || in.Size > maxBytes {
		return CreateResult{}, apperrors.ErrInvalidInput
	}
	ct, err := asset.CheckContentType(in.ContentType)
	if err != nil {
		return CreateResult{}, apperrors.ErrInvalidInput
	}
	name, err := asset.SanitizeFilename(in.Filename)
	if err != nil {
		return CreateResult{}, apperrors.ErrInvalidInput
	}
	userID, err := access.Actor(ctx, h.Users, in.Issuer, in.Subject)
	if err != nil {
		return CreateResult{}, err
	}
	az, err := access.Channel(ctx, h.Authz, userID, in.ChannelID, "ATTACH_FILES")
	if err != nil {
		return CreateResult{}, err
	}
	id := uuid.Must(uuid.NewV7())
	key := fmt.Sprintf("messaging/%s/%s", az.CommunityID, id)
	url, err := h.Store.PresignPut(ctx, key, ct, in.Size)
	if err != nil {
		return CreateResult{}, apperrors.ErrUnavailable
	}
	ok, err := h.Repo.CreateAsset(ctx, ports.NewAsset{
		ID: id, OwnerUserID: userID, CommunityID: az.CommunityID, ObjectKey: key, Bucket: h.Bucket,
		OriginalFilename: name, ContentType: ct, SizeBytes: in.Size, QuotaPerHour: asset.UploadQuotaPerHr,
	})
	if err != nil {
		return CreateResult{}, err
	}
	if !ok {
		return CreateResult{}, apperrors.ErrRateLimited
	}
	return CreateResult{
		AssetID: id, UploadURL: url, ContentType: ct, Size: in.Size,
		ExpiresAt: now(h.Now).Add(asset.PresignTTLSeconds * time.Second),
	}, nil
}

// CompleteInput is #24 POST /v1/uploads/{assetId}/complete.
type CompleteInput struct {
	Issuer  string
	Subject string
	AssetID uuid.UUID
}

// Complete handles #24: only the owner, idempotent, verified against storage.
type Complete struct {
	Users ports.UserResolver
	Repo  ports.AssetRepository
	Store ports.ObjectStore
}

// Handle checks the stored object matches what the intent declared (the presign
// already bound both; this catches an aborted or replaced upload).
func (h *Complete) Handle(ctx context.Context, in CompleteInput) error {
	if h.Store == nil {
		return apperrors.ErrUnavailable
	}
	if in.AssetID == uuid.Nil {
		return apperrors.ErrInvalidInput
	}
	userID, err := access.Actor(ctx, h.Users, in.Issuer, in.Subject)
	if err != nil {
		return err
	}
	a, err := h.Repo.GetForComplete(ctx, in.AssetID, userID)
	if errors.Is(err, ports.ErrNotFound) {
		return apperrors.ErrNotFound
	}
	if err != nil {
		return err
	}
	switch asset.UploadState(a.UploadState) {
	case asset.UploadUploaded, asset.UploadFinalized:
		return nil
	case asset.UploadAborted:
		return apperrors.ErrNotFound
	}
	ct, size, err := h.Store.HeadObject(ctx, a.ObjectKey)
	switch {
	case errors.Is(err, ports.ErrObjectMissing):
		return apperrors.ErrUploadIncomplete
	case err != nil:
		return apperrors.ErrUnavailable
	}
	if size != a.SizeBytes || asset.NormalizeContentType(ct) != a.ContentType {
		return apperrors.ErrAttachmentInvalid
	}
	// false = a concurrent complete won the transition; the outcome is the same.
	if _, err := h.Repo.MarkUploaded(ctx, in.AssetID, userID); err != nil {
		return err
	}
	return nil
}

// URLInput is #25 GET /v1/attachments/{assetId}/url.
type URLInput struct {
	Issuer  string
	Subject string
	AssetID uuid.UUID
}

// URLResult is a short-lived signed GET.
type URLResult struct {
	URL       string
	ExpiresAt time.Time
}

// URL handles #25.
type URL struct {
	Users ports.UserResolver
	Authz ports.AuthzChecker
	Repo  ports.AssetRepository
	Store ports.ObjectStore
	Now   func() time.Time
}

// Handle: unattached assets are owner-only; attached ones need READ_HISTORY on the
// message's channel. Only CLEAN content is served, except the uploader may preview
// while PENDING. Everything not allowed looks like "not found".
func (h *URL) Handle(ctx context.Context, in URLInput) (URLResult, error) {
	if h.Store == nil {
		return URLResult{}, apperrors.ErrUnavailable
	}
	if in.AssetID == uuid.Nil {
		return URLResult{}, apperrors.ErrInvalidInput
	}
	userID, err := access.Actor(ctx, h.Users, in.Issuer, in.Subject)
	if err != nil {
		return URLResult{}, err
	}
	a, err := h.Repo.GetAccess(ctx, in.AssetID)
	if errors.Is(err, ports.ErrNotFound) {
		return URLResult{}, apperrors.ErrNotFound
	}
	if err != nil {
		return URLResult{}, err
	}
	owner := a.OwnerUserID == userID
	state := asset.UploadState(a.UploadState)
	if state == asset.UploadInitiated || state == asset.UploadAborted ||
		state == asset.UploadPurgePending || state == asset.UploadPurged {
		return URLResult{}, apperrors.ErrNotFound
	}
	if !a.Attached {
		if !owner {
			return URLResult{}, apperrors.ErrNotFound
		}
	} else {
		if a.MessageDeleted {
			return URLResult{}, apperrors.ErrNotFound
		}
		if _, err := access.Channel(ctx, h.Authz, userID, a.ChannelID, "VIEW_CHANNEL", "READ_HISTORY"); err != nil {
			return URLResult{}, err
		}
		restricted := a.MessageModerationState != "" && a.MessageModerationState != string(message.ModerationVisible)
		isAuthor := a.MessageAuthorID != nil && *a.MessageAuthorID == userID
		if restricted && !isAuthor {
			// Same rule as access.RedactModerated: moderators only, deny looks like not found.
			if _, err := access.Channel(ctx, h.Authz, userID, a.ChannelID, "VIEW_CHANNEL", "MANAGE_MESSAGES"); err != nil {
				return URLResult{}, apperrors.ErrNotFound
			}
		}
	}
	switch message.ScanState(a.ScanState) {
	case message.ScanStateClean:
	case message.ScanStatePending:
		if !owner {
			return URLResult{}, apperrors.ErrScanPending
		}
	default:
		return URLResult{}, apperrors.ErrNotFound
	}
	url, err := h.Store.PresignGet(ctx, a.ObjectKey, a.ContentType, a.OriginalFilename, asset.Inline(a.ContentType))
	if err != nil {
		return URLResult{}, apperrors.ErrUnavailable
	}
	return URLResult{URL: url, ExpiresAt: now(h.Now).Add(asset.PresignTTLSeconds * time.Second)}, nil
}

func now(f func() time.Time) time.Time {
	if f != nil {
		return f().UTC()
	}
	return time.Now().UTC()
}
