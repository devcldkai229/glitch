// Package lensasset serves the two internal routes Lens (AI-9, GL-ADR-066)
// uses to read channel files:
//
//   - POST /internal/v1/channels/{cid}/attachments: one keyset page of the
//     attachments of visible, active messages in a channel, in seq order;
//   - POST /internal/v1/channels/{cid}/assets/{aid}/download-url: a
//     short-lived presigned GET for one CLEAN attachment of that channel.
//
// Both sit behind MESSAGING_LENS_KEY. There is no user here: Lens decides who
// may enable Lens on a channel (Community MANAGE_CHANNELS) and re-checks
// channel access when it serves an answer. Messaging only guarantees that a
// file is handed out for the channel it was posted in, while its message is
// active and visible, and only after the scan marked it CLEAN.
package lensasset

import (
	"context"
	"errors"
	"time"

	"github.com/devcldkai229/glitch/services/messaging/internal/application/apperrors"
	"github.com/devcldkai229/glitch/services/messaging/internal/domain/asset"
	"github.com/devcldkai229/glitch/services/messaging/internal/domain/message"
	"github.com/devcldkai229/glitch/services/messaging/internal/ports"
	"github.com/google/uuid"
)

const (
	// DefaultLimit and MaxLimit bound one page, counted in messages scanned.
	DefaultLimit = 100
	MaxLimit     = 200
)

// Attachment is one file of an active, visible message.
type Attachment = ports.ChannelAttachment

// Reader is the persistence the two routes need.
type Reader interface {
	// ChannelAttachments scans up to limit active, visible messages with
	// attachments after afterSeq (ascending) and returns their files plus the
	// last scanned seq; more is false when fewer than limit messages matched.
	ChannelAttachments(ctx context.Context, channelID uuid.UUID, afterSeq int64, limit int) (items []Attachment, lastSeq int64, more bool, err error)
	GetAccess(ctx context.Context, assetID uuid.UUID) (ports.AssetAccess, error)
}

// Presigner signs the GET.
type Presigner interface {
	PresignGet(ctx context.Context, objectKey, contentType, filename string, inline bool) (string, error)
}

// ListInput is one page request.
type ListInput struct {
	ChannelID uuid.UUID
	AfterSeq  int64
	Limit     int
}

// Page is the files plus the cursor for the next call (nil = no more).
type Page struct {
	Items        []Attachment
	NextAfterSeq *int64
}

// URLInput names the channel and the asset.
type URLInput struct {
	ChannelID uuid.UUID
	AssetID   uuid.UUID
}

// URLResult is the signed URL and what Lens needs to bound the download.
type URLResult struct {
	URL         string
	ExpiresAt   time.Time
	ContentType string
	Filename    string
	SizeBytes   int64
}

// Handler answers both routes. Store nil means storage is not configured (503).
type Handler struct {
	Repo  Reader
	Store Presigner
	Now   func() time.Time
}

// List reads one page of a channel's attachments.
func (h *Handler) List(ctx context.Context, in ListInput) (Page, error) {
	if in.ChannelID == uuid.Nil || in.AfterSeq < 0 || in.Limit < 0 || in.Limit > MaxLimit {
		return Page{}, apperrors.ErrInvalidInput
	}
	limit := in.Limit
	if limit == 0 {
		limit = DefaultLimit
	}
	items, last, more, err := h.Repo.ChannelAttachments(ctx, in.ChannelID, in.AfterSeq, limit)
	if err != nil {
		return Page{}, err
	}
	out := Page{Items: items}
	if more {
		out.NextAfterSeq = &last
	}
	return out, nil
}

// URL signs a GET for a CLEAN attachment of the channel. Every refusal other
// than "scan still pending" answers not found, so a wrong channel id cannot
// probe for assets elsewhere.
func (h *Handler) URL(ctx context.Context, in URLInput) (URLResult, error) {
	if in.ChannelID == uuid.Nil || in.AssetID == uuid.Nil {
		return URLResult{}, apperrors.ErrInvalidInput
	}
	if h.Store == nil {
		return URLResult{}, apperrors.ErrUnavailable
	}
	a, err := h.Repo.GetAccess(ctx, in.AssetID)
	if errors.Is(err, ports.ErrNotFound) {
		return URLResult{}, apperrors.ErrNotFound
	}
	if err != nil {
		return URLResult{}, err
	}
	if !a.Attached || a.ChannelID != in.ChannelID || a.MessageDeleted ||
		(a.MessageModerationState != "" && a.MessageModerationState != string(message.ModerationVisible)) {
		return URLResult{}, apperrors.ErrNotFound
	}
	switch asset.UploadState(a.UploadState) {
	case asset.UploadInitiated, asset.UploadAborted, asset.UploadPurgePending, asset.UploadPurged:
		return URLResult{}, apperrors.ErrNotFound
	}
	switch message.ScanState(a.ScanState) {
	case message.ScanStateClean:
	case message.ScanStatePending:
		return URLResult{}, apperrors.ErrScanPending
	default:
		return URLResult{}, apperrors.ErrNotFound
	}
	// inline=false: Lens downloads bytes, nothing renders them in a browser.
	url, err := h.Store.PresignGet(ctx, a.ObjectKey, a.ContentType, a.OriginalFilename, false)
	if err != nil {
		return URLResult{}, apperrors.ErrUnavailable
	}
	now := time.Now().UTC()
	if h.Now != nil {
		now = h.Now().UTC()
	}
	return URLResult{
		URL: url, ExpiresAt: now.Add(asset.PresignTTLSeconds * time.Second),
		ContentType: a.ContentType, Filename: a.OriginalFilename, SizeBytes: a.SizeBytes,
	}, nil
}
