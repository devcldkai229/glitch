package uploadurl

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/devcldkai229/glitch/services/community/internal/adapters/outbound/identityclient"
	"github.com/devcldkai229/glitch/services/community/internal/adapters/outbound/postgres"
	"github.com/devcldkai229/glitch/services/community/internal/application/apperrors"
	"github.com/devcldkai229/glitch/services/community/internal/domain/role"
	"github.com/devcldkai229/glitch/services/community/internal/ports"
	"github.com/google/uuid"
)

const (
	maxAssetBytes = 5 << 20 // 5 MiB
	presignTTLSec = 300
)

var allowedMIME = map[string]struct{}{
	"image/png":  {},
	"image/jpeg": {},
	"image/webp": {},
	"image/gif":  {},
}

// Input for POST /v1/communities/{id}/assets/upload-url.
type Input struct {
	Issuer      string
	Subject     string
	CommunityID uuid.UUID
	AssetKind   string // icon | banner
	ContentType string
	Size        int64
}

// Result is the presigned upload intent.
type Result struct {
	ObjectKey   string
	UploadURL   string
	ExpiresIn   int
	MaxBytes    int64
	ContentType string
	Method      string
}

// Handler issues LocalStack presigned PUT URLs (no S3 in TX).
type Handler struct {
	Users ports.UserResolver
	Repo  ports.CommunityRepository
	Store ports.ObjectStore
}

// Handle authorizes MANAGE_COMMUNITY / owner then presigns.
func (h *Handler) Handle(ctx context.Context, in Input) (Result, error) {
	if h.Store == nil {
		return Result{}, apperrors.ErrUnavailable
	}
	userID, _, err := h.Users.Resolve(ctx, in.Issuer, in.Subject)
	if err != nil {
		return Result{}, mapResolveErr(err)
	}
	kind := strings.ToLower(strings.TrimSpace(in.AssetKind))
	if kind != "icon" && kind != "banner" {
		return Result{}, apperrors.ErrInvalidInput
	}
	ct := strings.ToLower(strings.TrimSpace(in.ContentType))
	if _, ok := allowedMIME[ct]; !ok {
		return Result{}, apperrors.ErrInvalidInput
	}
	if in.Size <= 0 || in.Size > maxAssetBytes {
		return Result{}, apperrors.ErrInvalidInput
	}

	header, mem, roles, err := h.Repo.GetHeaderBatch(ctx, in.CommunityID.String(), true, userID)
	if err != nil {
		if errors.Is(err, postgres.ErrNotFound) {
			return Result{}, apperrors.ErrNotFound
		}
		return Result{}, err
	}
	isOwner := header.OwnerUserID == userID
	perms := role.EvaluateBase(header.OwnerUserID, userID, roles)
	isMember := mem.Found && mem.Status == "ACTIVE"
	if !isOwner && (!isMember || !perms.Has(role.BitManageCommunity)) {
		return Result{}, apperrors.ErrForbidden
	}

	objectKey := fmt.Sprintf("community/%s/%s/%s", in.CommunityID.String(), kind, uuid.Must(uuid.NewV7()).String())
	url, err := h.Store.PresignPut(ctx, objectKey, ct, in.Size)
	if err != nil {
		return Result{}, apperrors.ErrUnavailable
	}
	return Result{
		ObjectKey:   objectKey,
		UploadURL:   url,
		ExpiresIn:   presignTTLSec,
		MaxBytes:    maxAssetBytes,
		ContentType: ct,
		Method:      "PUT",
	}, nil
}

func mapResolveErr(err error) error {
	switch {
	case err == identityclient.ErrNotFound, err == identityclient.ErrInactive:
		return apperrors.ErrInactive
	case err == identityclient.ErrUnavailable:
		return apperrors.ErrUnavailable
	default:
		return err
	}
}
