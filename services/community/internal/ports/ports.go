package ports

import (
	"context"
	"time"

	"github.com/devcldkai229/glitch/services/community/internal/domain/role"
	"github.com/google/uuid"
)

// UserResolver maps Cognito (issuer, subject) → Identity user_id + status.
// Must fail-closed when Identity is unavailable or status ≠ ACTIVE.
type UserResolver interface {
	Resolve(ctx context.Context, issuer, subject string) (userID uuid.UUID, status string, err error)
}

// ObjectStore issues short-lived upload URLs (LocalStack S3).
type ObjectStore interface {
	PresignPut(ctx context.Context, objectKey, contentType string, contentLength int64) (url string, err error)
}

// CreateCommunityInput is the write set for the create transaction (§5.1).
type CreateCommunityInput struct {
	ID              uuid.UUID
	OwnerUserID     uuid.UUID
	Slug            string
	SlugNormalized  string
	Name            string
	Description     *string
	Visibility      string
	JoinPolicy      string
	MemberLimit     *int
	EveryoneAllow   role.PermissionSet
	RoleID          uuid.UUID
	MembershipID    uuid.UUID
	CategoryID      uuid.UUID
	GeneralID       uuid.UUID
	AnnouncementsID uuid.UUID
	AuditID         uuid.UUID
	OutboxCommunity uuid.UUID
	OutboxGeneral   uuid.UUID
	OutboxAnnounce  uuid.UUID
	Now             time.Time
}

// CreateCommunityResult is returned after a successful create TX.
type CreateCommunityResult struct {
	ID              uuid.UUID
	Slug            string
	Name            string
	Visibility      string
	JoinPolicy      string
	MemberCount     int
	Version         int64
	CreatedAt       time.Time
	GeneralID       uuid.UUID
	AnnouncementsID uuid.UUID
}

// SidebarRow is one entry for GET /v1/me/communities (§5.3).
type SidebarRow struct {
	ID            uuid.UUID
	Slug          string
	Name          string
	IconObjectKey *string
	MemberCount   int
	JoinedAt      time.Time
	Nickname      *string
}

// CommunityHeader is the GET community response projection.
type CommunityHeader struct {
	ID              uuid.UUID
	OwnerUserID     uuid.UUID
	Slug            string
	Name            string
	Description     *string
	IconObjectKey   *string
	BannerObjectKey *string
	Visibility      string
	JoinPolicy      string
	MemberCount     int
	MemberLimit     *int
	State           string
	PolicyVersion   int64
	Version         int64
	CreatedAt       time.Time
	UpdatedAt       time.Time
}

// MembershipProbe is the caller's membership row (if any).
type MembershipProbe struct {
	ID     uuid.UUID
	Status string
	Found  bool
}

// DiscoverRow is one public discover entry.
type DiscoverRow struct {
	ID            uuid.UUID
	Slug          string
	Name          string
	IconObjectKey *string
	MemberCount   int
	CreatedAt     time.Time
}

// DiscoverCursor is keyset position (created_at, id).
type DiscoverCursor struct {
	CreatedAt time.Time
	ID        uuid.UUID
}

// EveryoneRole is the default @everyone role projection for guest preview.
type EveryoneRole struct {
	ID    uuid.UUID
	Allow role.PermissionSet
	Deny  role.PermissionSet
}

// CategoryRow is an ACTIVE channel category.
type CategoryRow struct {
	ID       uuid.UUID
	Name     string
	Position float64
}

// ChannelRow is a non-DELETED channel for tree preview.
type ChannelRow struct {
	ID                uuid.UUID
	CategoryID        *uuid.UUID
	Name              string
	Slug              string
	ChannelType       string
	Visibility        string
	Topic             *string
	Position          float64
	NSFW              bool
	PermissionVersion int64
}

// ChannelOverrideRow is a ROLE principal override (guest: @everyone only).
type ChannelOverrideRow struct {
	ChannelID uuid.UUID
	Allow     role.PermissionSet
	Deny      role.PermissionSet
}

// PreviewData is the raw batch result for guest preview (#8).
type PreviewData struct {
	Header     CommunityHeader
	Everyone   EveryoneRole
	Categories []CategoryRow
	Channels   []ChannelRow
	Overrides  []ChannelOverrideRow
}

// PatchCommunityInput updates mutable community fields with optimistic concurrency.
type PatchCommunityInput struct {
	ID              uuid.UUID
	ExpectedVersion int64
	Name            *string
	Description     *string
	Visibility      *string
	JoinPolicy      *string
	IconObjectKey   *string
	BannerObjectKey *string
	ActorUserID     uuid.UUID
	AuditID         uuid.UUID
	OutboxID        uuid.UUID
	Now             time.Time
}

// LifecycleAction is archive | restore | delete.
type LifecycleAction string

const (
	LifecycleArchive LifecycleAction = "archive"
	LifecycleRestore LifecycleAction = "restore"
	LifecycleDelete  LifecycleAction = "delete"
)

// LifecycleInput drives TransitionLifecycle.
type LifecycleInput struct {
	ID              uuid.UUID
	ExpectedVersion int64
	Action          LifecycleAction
	ActorUserID     uuid.UUID
	AuditID         uuid.UUID
	OutboxID        uuid.UUID
	Now             time.Time
}

// CommunityRepository is the persistence port for C1 community APIs.
type CommunityRepository interface {
	CountOwned(ctx context.Context, ownerUserID uuid.UUID) (int, error)
	SlugAvailable(ctx context.Context, slugNormalized string) (bool, error)
	CreateCommunity(ctx context.Context, in CreateCommunityInput) (CreateCommunityResult, error)
	ListSidebar(ctx context.Context, userID uuid.UUID) ([]SidebarRow, error)
	GetHeaderByID(ctx context.Context, id uuid.UUID) (CommunityHeader, error)
	GetHeaderBySlug(ctx context.Context, slugNormalized string) (CommunityHeader, error)
	// GetHeaderBatch loads header + membership + default/granted roles in one pgx.Batch.
	GetHeaderBatch(ctx context.Context, idOrSlug string, asUUID bool, userID uuid.UUID) (CommunityHeader, MembershipProbe, []role.RoleBits, error)
	Discover(ctx context.Context, limit int, cursor *DiscoverCursor) ([]DiscoverRow, error)
	// GetPreviewBatch loads header + @everyone + category/channel tree + everyone ROLE overrides (1 RTT).
	GetPreviewBatch(ctx context.Context, idOrSlug string, asUUID bool) (PreviewData, error)
	PatchCommunity(ctx context.Context, in PatchCommunityInput) (CommunityHeader, error)
	TransitionLifecycle(ctx context.Context, in LifecycleInput) (CommunityHeader, error)
}
