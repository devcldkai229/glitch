package asset

import (
	"time"

	"github.com/google/uuid"

	"github.com/devcldkai229/glitch/services/messaging/internal/domain/message"
)

// UploadState is the multipart upload lifecycle.
type UploadState string

const (
	UploadInitiated UploadState = "INITIATED"
	UploadUploaded  UploadState = "UPLOADED"
	UploadFinalized UploadState = "FINALIZED"
	UploadAborted   UploadState = "ABORTED"
	// UploadPurgePending: the owning message was tombstoned; the object awaits deletion.
	UploadPurgePending UploadState = "PURGE_PENDING"
	// UploadPurged: the storage object was deleted (row kept for audit).
	UploadPurged UploadState = "PURGED"
)

// Valid reports whether s is an allowed UploadState.
func (s UploadState) Valid() bool {
	switch s {
	case UploadInitiated, UploadUploaded, UploadFinalized, UploadAborted, UploadPurgePending, UploadPurged:
		return true
	default:
		return false
	}
}

// UploadedAsset is a user-uploaded blob prior to or after message attachment.
type UploadedAsset struct {
	ID               uuid.UUID
	OwnerUserID      uuid.UUID
	CommunityID      uuid.UUID
	ObjectKey        string
	StorageBucket    string
	SHA256           []byte
	OriginalFilename *string
	ContentType      *string
	SizeBytes        *int64
	WidthPx          *int32
	HeightPx         *int32
	ScanState        message.ScanState
	UploadState      UploadState
	ScanAttempts     int32
	ScanLeaseUntil   *time.Time
	StorageClass     *string
	RetentionUntil   *time.Time
	DeletedAt        *time.Time
	CreatedAt        time.Time
	UpdatedAt        time.Time
	Version          int64
}
