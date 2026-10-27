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

// JoinInput drives JoinCommunity (§5.4).
type JoinInput struct {
	CommunityID    uuid.UUID
	UserID         uuid.UUID
	MembershipID   uuid.UUID
	TargetStatus   string // ACTIVE | PENDING
	AuditID        uuid.UUID
	OutboxID       uuid.UUID
	IdempotencyKey *uuid.UUID
	Now            time.Time
}

// JoinResult is returned after join (or idempotent re-read).
type JoinResult struct {
	MembershipID uuid.UUID
	Status       string
	MemberCount  int
	Created      bool // false when already ACTIVE/PENDING (idempotent)
}

// LeaveInput drives LeaveCommunity (§5.6).
type LeaveInput struct {
	CommunityID uuid.UUID
	UserID      uuid.UUID
	AuditID     uuid.UUID
	OutboxID    uuid.UUID
	Now         time.Time
}

// MemberCursor is keyset position for member list (joined_at, id).
type MemberCursor struct {
	JoinedAt time.Time
	ID       uuid.UUID
}

// MemberListRow is one ACTIVE membership for list/card.
type MemberListRow struct {
	ID         uuid.UUID
	UserID     uuid.UUID
	Nickname   *string
	JoinedAt   time.Time
	MutedUntil *time.Time
	RoleIDs    []uuid.UUID
}

// MemberCard is GET member card projection.
type MemberCard struct {
	MembershipID uuid.UUID
	UserID       uuid.UUID
	Nickname     *string
	JoinedAt     time.Time
	MutedUntil   *time.Time
	Status       string
	Version      int64
	RoleIDs      []uuid.UUID
}

// PatchMembershipInput updates nickname and/or muted_until with OCC.
type PatchMembershipInput struct {
	CommunityID     uuid.UUID
	UserID          uuid.UUID
	ExpectedVersion int64
	Nickname        *string // pointer-to-pointer: nil=omit, non-nil empty=clear, non-nil value=set
	ClearNickname   bool
	SetNickname     bool
	MutedUntil      *time.Time
	ClearMute       bool
	SetMute         bool
	ActorUserID     uuid.UUID
	AuditID         uuid.UUID
	OutboxID        uuid.UUID
	EmitTimedOut    bool
	Now             time.Time
}

// JoinRequestCursor is keyset for PENDING list (created_at, id).
type JoinRequestCursor struct {
	CreatedAt time.Time
	ID        uuid.UUID
}

// JoinRequestRow is one PENDING membership.
type JoinRequestRow struct {
	ID        uuid.UUID
	UserID    uuid.UUID
	CreatedAt time.Time
}

// ResolveJoinAction is approve | reject.
type ResolveJoinAction string

const (
	ResolveJoinApprove ResolveJoinAction = "approve"
	ResolveJoinReject  ResolveJoinAction = "reject"
)

// ResolveJoinInput drives approve/reject of a PENDING join request.
type ResolveJoinInput struct {
	CommunityID uuid.UUID
	UserID      uuid.UUID
	Action      ResolveJoinAction
	ActorUserID uuid.UUID
	AuditID     uuid.UUID
	OutboxID    uuid.UUID
	Now         time.Time
}

// ResolveJoinResult is returned after approve/reject (or idempotent ACTIVE).
type ResolveJoinResult struct {
	MembershipID uuid.UUID
	Status       string
	MemberCount  int
	Idempotent   bool
}

// KickMemberInput drives §5.6 kick path.
type KickMemberInput struct {
	CommunityID uuid.UUID
	UserID      uuid.UUID
	ActorUserID uuid.UUID
	AuditID     uuid.UUID
	OutboxID    uuid.UUID
	Now         time.Time
}

// BanMemberInput drives §5.7 ban.
type BanMemberInput struct {
	CommunityID  uuid.UUID
	UserID       uuid.UUID
	ActorUserID  uuid.UUID
	Reason       *string
	EndsAt       *time.Time // nil = permanent
	BanRecordID  uuid.UUID
	MembershipID uuid.UUID // used when inserting new membership
	AuditID      uuid.UUID
	OutboxID     uuid.UUID
	Now          time.Time
}

// BanRecordRow is one ban record projection.
type BanRecordRow struct {
	ID          uuid.UUID
	UserID      uuid.UUID
	ActorUserID uuid.UUID
	Reason      *string
	StartsAt    time.Time
	EndsAt      *time.Time
	RevokedAt   *time.Time
	Status      string
	Version     int64
}

// BanHistoryCursor is keyset for ban history (starts_at DESC, id DESC).
type BanHistoryCursor struct {
	StartsAt time.Time
	ID       uuid.UUID
}

// UnbanMemberInput drives unban.
type UnbanMemberInput struct {
	CommunityID uuid.UUID
	UserID      uuid.UUID
	ActorUserID uuid.UUID
	AuditID     uuid.UUID
	OutboxID    uuid.UUID
	Now         time.Time
}

// RoleRow is one community role projection (#25–#28).
type RoleRow struct {
	ID        uuid.UUID
	Name      string
	Priority  int
	AllowBits role.PermissionSet
	DenyBits  role.PermissionSet
	IsDefault bool
	IsManaged bool
	ColorHex  *string
	Version   int64
}

// CreateRoleInput drives #26.
type CreateRoleInput struct {
	CommunityID uuid.UUID
	RoleID      uuid.UUID
	Name        string
	Priority    int
	AllowBits   role.PermissionSet
	DenyBits    role.PermissionSet
	ColorHex    *string
	ActorUserID uuid.UUID
	AuditID     uuid.UUID
	OutboxID    uuid.UUID
	Now         time.Time
}

// PatchRoleInput drives #27.
type PatchRoleInput struct {
	CommunityID     uuid.UUID
	RoleID          uuid.UUID
	ExpectedVersion int64
	SetName         bool
	Name            string
	SetPriority     bool
	Priority        int
	SetColor        bool
	ColorHex        *string
	SetAllow        bool
	AllowBits       role.PermissionSet
	SetDeny         bool
	DenyBits        role.PermissionSet
	ActorUserID     uuid.UUID
	AuditID         uuid.UUID
	OutboxID        uuid.UUID
	Now             time.Time
}

// DeleteRoleInput drives #28 (§5.8).
type DeleteRoleInput struct {
	CommunityID uuid.UUID
	RoleID      uuid.UUID
	ActorUserID uuid.UUID
	AuditID     uuid.UUID
	OutboxID    uuid.UUID
	Now         time.Time
}

// RoleOrderItem is one row in #29 reorder.
type RoleOrderItem struct {
	RoleID          uuid.UUID
	Priority        int
	ExpectedVersion int64
}

// ReorderRolesInput drives #29.
type ReorderRolesInput struct {
	CommunityID uuid.UUID
	Items       []RoleOrderItem
	ActorUserID uuid.UUID
	AuditID     uuid.UUID
	OutboxID    uuid.UUID
	Now         time.Time
}

// GrantRoleInput drives #30.
type GrantRoleInput struct {
	CommunityID uuid.UUID
	UserID      uuid.UUID
	RoleID      uuid.UUID
	GrantID     uuid.UUID
	ExpiresAt   *time.Time
	ActorUserID uuid.UUID
	AuditID     uuid.UUID
	OutboxID    uuid.UUID
	Now         time.Time
}

// RevokeRoleInput drives #31.
type RevokeRoleInput struct {
	CommunityID uuid.UUID
	UserID      uuid.UUID
	RoleID      uuid.UUID
	ActorUserID uuid.UUID
	AuditID     uuid.UUID
	OutboxID    uuid.UUID
	Now         time.Time
}

// RoleMemberRow is one holder of a role (#32).
type RoleMemberRow struct {
	MembershipID uuid.UUID
	UserID       uuid.UUID
	GrantedAt    time.Time
	ExpiresAt    *time.Time
}

// AuthzSnapshot is §5.2 batch load for permission evaluation.
type AuthzSnapshot struct {
	MembershipID   uuid.UUID
	MemberStatus   string
	BannedUntil    *time.Time
	MutedUntil     *time.Time
	RolesVersion   int64
	OwnerUserID    uuid.UUID
	CommunityState string
	PolicyVersion  int64
	Roles          []role.EvalRole
	Channel        *role.ChannelEval
	Overrides      []role.ChannelOverride
	Found          bool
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
	JoinCommunity(ctx context.Context, in JoinInput) (JoinResult, error)
	LeaveCommunity(ctx context.Context, in LeaveInput) error
	ListMembers(ctx context.Context, communityID uuid.UUID, cursor *MemberCursor, limit int) ([]MemberListRow, error)
	GetMemberCard(ctx context.Context, communityID, userID uuid.UUID) (MemberCard, error)
	LoadAuthzSnapshot(ctx context.Context, communityID, userID uuid.UUID, channelID *uuid.UUID) (AuthzSnapshot, error)
	PatchMembership(ctx context.Context, in PatchMembershipInput) (MemberCard, error)
	ListJoinRequests(ctx context.Context, communityID uuid.UUID, cursor *JoinRequestCursor, limit int) ([]JoinRequestRow, error)
	ResolveJoinRequest(ctx context.Context, in ResolveJoinInput) (ResolveJoinResult, error)
	KickMember(ctx context.Context, in KickMemberInput) error
	// LoadMemberPriorities returns max role priority for an ACTIVE member (found=false if no ACTIVE membership).
	LoadMemberPriorities(ctx context.Context, communityID, userID uuid.UUID) (top int, found bool, err error)
	BanMember(ctx context.Context, in BanMemberInput) (BanRecordRow, error)
	UnbanMember(ctx context.Context, in UnbanMemberInput) error
	ListActiveBans(ctx context.Context, communityID uuid.UUID, cursorUserID *uuid.UUID, limit int) ([]BanRecordRow, error)
	ListBanHistory(ctx context.Context, communityID, userID uuid.UUID, cursor *BanHistoryCursor, limit int) ([]BanRecordRow, error)
	ListRoles(ctx context.Context, communityID uuid.UUID) ([]RoleRow, int64, error)
	GetRole(ctx context.Context, communityID, roleID uuid.UUID) (RoleRow, error)
	CreateRole(ctx context.Context, in CreateRoleInput) (RoleRow, error)
	PatchRole(ctx context.Context, in PatchRoleInput) (RoleRow, error)
	DeleteRole(ctx context.Context, in DeleteRoleInput) error
	ReorderRoles(ctx context.Context, in ReorderRolesInput) error
	GrantRole(ctx context.Context, in GrantRoleInput) (created bool, err error)
	RevokeRole(ctx context.Context, in RevokeRoleInput) error
	ListRoleMembers(ctx context.Context, communityID, roleID uuid.UUID, cursorMembershipID *uuid.UUID, limit int) ([]RoleMemberRow, error)
}
