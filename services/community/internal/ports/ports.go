package ports

import (
	"context"
	"time"

	"github.com/devcldkai229/glitch/services/community/internal/domain/role"
	"github.com/google/uuid"
)

// UserResolver maps the token (issuer, subject) → Identity user_id + status.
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
	ID             uuid.UUID
	OwnerUserID    uuid.UUID
	Slug           string
	SlugNormalized string
	Name           string
	Description    *string
	Visibility     string
	JoinPolicy     string
	MemberLimit    *int
	// TopicKeys seeds settings.topic_keys (validated, at most 3; nil = none).
	TopicKeys       []string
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
	Rules           []string
	RulesVersion    int
	// AI is settings.ai (consent for AI features; zero value = disabled).
	AI AISettings
	// TopicKeys is settings.topic_keys: the community's topic identity, primary first.
	TopicKeys []string
	// PrimaryLanguage is the community's main language (ISO 639-1 / "mul"); nil = not set.
	PrimaryLanguage *string
	Version         int64
	CreatedAt       time.Time
	UpdatedAt       time.Time
}

// AISettings is communities.settings.ai: community-level consent for AI
// features (GL-ADR-029, default off) plus channels opted out of AI indexing.
type AISettings struct {
	Enabled            bool
	DisabledChannelIDs []uuid.UUID
}

// MembershipProbe is the caller's membership row (if any).
type MembershipProbe struct {
	ID     uuid.UUID
	Status string
	Found  bool
}

// DiscoverRow is one public discover entry.
type DiscoverRow struct {
	ID              uuid.UUID
	Slug            string
	Name            string
	Description     *string
	IconObjectKey   *string
	BannerObjectKey *string
	TopicKeys       []string
	MemberCount     int
	CreatedAt       time.Time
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
	Version  int64
}

// ChannelRow is a non-DELETED channel for tree preview / member tree.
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
	State             string
	PermissionVersion int64
	Version           int64
	SlowmodeSeconds   *int
	RetentionDays     *int
	UserLimit         *int
}

// ChannelOverrideRow is a ROLE principal override (guest: @everyone only).
type ChannelOverrideRow struct {
	ChannelID uuid.UUID
	Allow     role.PermissionSet
	Deny      role.PermissionSet
}

// TreeOverrideRow is a channel override for member tree EvaluateEffective (§5.9).
type TreeOverrideRow struct {
	ChannelID     uuid.UUID
	PrincipalType string
	PrincipalID   uuid.UUID
	Allow         role.PermissionSet
	Deny          role.PermissionSet
}

// ChannelTreeData is the §5.9 batch result for member channel tree (#33).
type ChannelTreeData struct {
	OwnerUserID    uuid.UUID
	CommunityState string
	PolicyVersion  int64
	RolesVersion   int64
	MembershipID   uuid.UUID
	MemberStatus   string
	BannedUntil    *time.Time
	MutedUntil     *time.Time
	Roles          []role.EvalRole
	Categories     []CategoryRow
	Channels       []ChannelRow
	Overrides      []TreeOverrideRow
	Found          bool // false when community missing
}

// ChannelStructure is the part of a channel tree every member shares.
type ChannelStructure struct {
	OwnerUserID    uuid.UUID
	CommunityState string
	PolicyVersion  int64
	Roles          []role.EvalRole // every role of the community
	Categories     []CategoryRow
	Channels       []ChannelRow
	Overrides      []TreeOverrideRow // every override of the community
	Found          bool
}

// MemberSlice is the part of a channel tree that belongs to one member.
type MemberSlice struct {
	MembershipID uuid.UUID
	Status       string
	BannedUntil  *time.Time
	MutedUntil   *time.Time
	RolesVersion int64
	RoleIDs      []uuid.UUID // granted and not expired; empty unless ACTIVE
}

// Tree is the member's channel tree: the shared structure narrowed to the
// roles and overrides that apply to them. The structure is only read.
func (c ChannelStructure) Tree(m MemberSlice) ChannelTreeData {
	if !c.Found {
		return ChannelTreeData{}
	}
	out := ChannelTreeData{
		OwnerUserID: c.OwnerUserID, CommunityState: c.CommunityState, PolicyVersion: c.PolicyVersion,
		RolesVersion: m.RolesVersion, MembershipID: m.MembershipID, MemberStatus: m.Status,
		BannedUntil: m.BannedUntil, MutedUntil: m.MutedUntil,
		Categories: c.Categories, Channels: c.Channels, Found: true,
	}
	held := make(map[uuid.UUID]bool, len(m.RoleIDs)+1)
	for _, id := range m.RoleIDs {
		held[id] = true
	}
	for _, r := range c.Roles {
		if r.IsDefault {
			held[r.ID] = true
		}
		if held[r.ID] {
			out.Roles = append(out.Roles, r)
		}
	}
	for _, o := range c.Overrides {
		if (o.PrincipalType == "ROLE" && held[o.PrincipalID]) ||
			(o.PrincipalType == "MEMBER" && m.MembershipID != uuid.Nil && o.PrincipalID == m.MembershipID) {
			out.Overrides = append(out.Overrides, o)
		}
	}
	return out
}

// CreateCategoryInput inserts an ACTIVE category at end of list.
type CreateCategoryInput struct {
	CommunityID uuid.UUID
	CategoryID  uuid.UUID
	Name        string
	ActorUserID uuid.UUID
	AuditID     uuid.UUID
	OutboxID    uuid.UUID
	Now         time.Time
}

// PatchCategoryInput renames and/or moves a category (§5.10).
type PatchCategoryInput struct {
	CommunityID     uuid.UUID
	CategoryID      uuid.UUID
	ExpectedVersion int64
	Name            *string
	BeforeID        *uuid.UUID
	AfterID         *uuid.UUID
	ActorUserID     uuid.UUID
	AuditID         uuid.UUID
	OutboxID        uuid.UUID
	Now             time.Time
}

// ArchiveCategoryInput soft-archives a category (#36).
type ArchiveCategoryInput struct {
	CommunityID uuid.UUID
	CategoryID  uuid.UUID
	ActorUserID uuid.UUID
	AuditID     uuid.UUID
	OutboxID    uuid.UUID
	Now         time.Time
}

// CreateChannelInput creates a live channel (#37).
type CreateChannelInput struct {
	// MaxChannels is the plan limit (community.channel_max); 0 = hard cap only.
	MaxChannels     int
	CommunityID     uuid.UUID
	ChannelID       uuid.UUID
	CategoryID      *uuid.UUID
	Name            string
	Slug            string
	ChannelType     string
	Visibility      string
	Topic           *string
	NSFW            bool
	SlowmodeSeconds *int
	UserLimit       *int
	ActorUserID     uuid.UUID
	AuditID         uuid.UUID
	OutboxID        uuid.UUID
	Now             time.Time
}

// PatchChannelInput updates mutable channel fields (#39).
type PatchChannelInput struct {
	ChannelID       uuid.UUID
	ExpectedVersion int64
	Name            *string
	Topic           *string
	ClearTopic      bool
	SlowmodeSeconds *int
	ClearSlowmode   bool
	NSFW            *bool
	Visibility      *string
	RetentionDays   *int
	ClearRetention  bool
	UserLimit       *int
	ClearUserLimit  bool
	ActorUserID     uuid.UUID
	AuditID         uuid.UUID
	OutboxID        uuid.UUID
	OutboxPermID    uuid.UUID // used when visibility changes
	Now             time.Time
}

// MoveChannelInput relocates a channel (§5.10 / #40).
type MoveChannelInput struct {
	ChannelID       uuid.UUID
	ExpectedVersion int64
	CategoryID      *uuid.UUID // nil pointer = leave; explicit null via ClearCategory
	SetCategory     bool
	ClearCategory   bool
	BeforeID        *uuid.UUID
	AfterID         *uuid.UUID
	ActorUserID     uuid.UUID
	AuditID         uuid.UUID
	OutboxID        uuid.UUID
	Now             time.Time
}

// ChannelDetail is a full channel row for GET/PATCH responses.
type ChannelDetail struct {
	ID                uuid.UUID
	CommunityID       uuid.UUID
	CategoryID        *uuid.UUID
	Name              string
	Slug              string
	ChannelType       string
	Visibility        string
	Topic             *string
	Position          float64
	SlowmodeSeconds   *int
	NSFW              bool
	RetentionDays     *int
	PermissionVersion int64
	State             string
	Version           int64
	UpdatedAt         time.Time
	UserLimit         *int
}

// ChannelLifecycleInput drives archive / restore / soft-delete (#41–#42).
type ChannelLifecycleInput struct {
	ChannelID       uuid.UUID
	ExpectedVersion int64
	ActorUserID     uuid.UUID
	AuditID         uuid.UUID
	OutboxID        uuid.UUID
	Now             time.Time
}

// ChannelOverrideRowDetail is one permission override for list/upsert responses.
type ChannelOverrideRowDetail struct {
	ID            uuid.UUID
	ChannelID     uuid.UUID
	CommunityID   uuid.UUID
	PrincipalType string
	PrincipalID   uuid.UUID
	AllowBits     role.PermissionSet
	DenyBits      role.PermissionSet
	Priority      int16
	Version       int64
	UpdatedAt     time.Time
}

// UpsertChannelOverrideInput drives #44.
type UpsertChannelOverrideInput struct {
	ChannelID     uuid.UUID
	OverrideID    uuid.UUID // used on insert
	PrincipalType string
	PrincipalID   uuid.UUID
	AllowBits     role.PermissionSet
	DenyBits      role.PermissionSet
	ActorUserID   uuid.UUID
	AuditID       uuid.UUID
	OutboxID      uuid.UUID
	Now           time.Time
}

// DeleteChannelOverrideInput drives #45.
type DeleteChannelOverrideInput struct {
	ChannelID     uuid.UUID
	PrincipalType string
	PrincipalID   uuid.UUID
	ActorUserID   uuid.UUID
	AuditID       uuid.UUID
	OutboxID      uuid.UUID
	Now           time.Time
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
	// Rules when non-nil replaces settings.rules and bumps rules_version.
	Rules *[]string
	// AI when non-nil replaces settings.ai and emits community.ai_settings_changed.
	AI *AISettings
	// PrimaryLanguage when non-nil sets the main language ("" clears it).
	PrimaryLanguage *string
	// TopicKeys when non-nil replaces settings.topic_keys.
	TopicKeys   *[]string
	ActorUserID uuid.UUID
	AuditID     uuid.UUID
	OutboxID    uuid.UUID
	AIOutboxID  uuid.UUID
	Now         time.Time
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
	// Non-owners may only move roles strictly below ActorTop, checked on the
	// locked row (current priority) as well as the new one.
	ActorIsOwner bool
	ActorTop     int
	AuditID      uuid.UUID
	OutboxID     uuid.UUID
	Now          time.Time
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

// CommunityAuthz is the caller's membership + roles in one community (part of AuthzBatch).
type CommunityAuthz struct {
	MembershipID   uuid.UUID
	MemberStatus   string
	BannedUntil    *time.Time
	MutedUntil     *time.Time
	RolesVersion   int64
	OwnerUserID    uuid.UUID
	CommunityState string
	PolicyVersion  int64
	Roles          []role.EvalRole
}

// AuthzBatch is the 1-RTT load behind #57/#58: channels that exist (not DELETED),
// the caller's membership per community (absent = not a member), and the
// overrides on those channels that target the caller's principals only.
type AuthzBatch struct {
	Channels    map[uuid.UUID]role.ChannelEval
	Communities map[uuid.UUID]*CommunityAuthz
	Overrides   map[uuid.UUID][]role.ChannelOverride
}

// InviteRow is metadata for list/get invite (never includes raw code).
type InviteRow struct {
	ID              uuid.UUID
	CommunityID     uuid.UUID
	CodePrefix      string
	CreatedByUserID uuid.UUID
	ChannelID       *uuid.UUID
	ExpiresAt       *time.Time
	MaxUses         *int
	UsedCount       int
	State           string
	RequireApproval bool
	CreatedAt       time.Time
	UpdatedAt       time.Time
	Version         int64
}

// CreateInviteInput inserts a hashed invite (#46).
type CreateInviteInput struct {
	ID              uuid.UUID
	CommunityID     uuid.UUID
	CodeHash        []byte
	CodePrefix      string
	CreatedByUserID uuid.UUID
	ChannelID       *uuid.UUID
	ExpiresAt       *time.Time
	MaxUses         *int
	RequireApproval bool
	Now             time.Time
}

// RevokeInviteInput soft-revokes an invite (#48).
type RevokeInviteInput struct {
	CommunityID     uuid.UUID
	InviteID        uuid.UUID
	ExpectedVersion int64
	ActorUserID     uuid.UUID
	Now             time.Time
}

// InvitePreview is public preview projection (#49).
type InvitePreview struct {
	InviteID        uuid.UUID
	CommunityID     uuid.UUID
	Name            string
	Slug            string
	IconObjectKey   *string
	MemberCount     int
	Visibility      string
	JoinPolicy      string
	RequireApproval bool
	ChannelID       *uuid.UUID
	ExpiresAt       *time.Time
	MaxUses         *int
	UsedCount       int
}

// RedeemInviteInput drives redeem TX (§5.5 / #50).
type RedeemInviteInput struct {
	InviteID       uuid.UUID
	CommunityID    uuid.UUID
	UserID         uuid.UUID
	MembershipID   uuid.UUID
	IdempotencyKey uuid.UUID
	RedemptionID   uuid.UUID
	AuditID        uuid.UUID
	OutboxID       uuid.UUID
	TargetStatus   string // ACTIVE | PENDING
	Now            time.Time
}

// RedeemInviteResult is returned after redeem (or idempotent re-read).
type RedeemInviteResult struct {
	MembershipID uuid.UUID
	Status       string
	MemberCount  int
	Created      bool // false when already ACTIVE/PENDING member or prior redemption
}

// InviteRedemptionCursor is keyset for forensic redemptions (#51).
type InviteRedemptionCursor struct {
	RedeemedAt time.Time
	ID         uuid.UUID
}

// InviteRedemptionRow is one forensic redemption entry.
type InviteRedemptionRow struct {
	ID             uuid.UUID
	InviteID       uuid.UUID
	RedeemerUserID uuid.UUID
	MembershipID   *uuid.UUID
	RedeemedAt     time.Time
	Result         string
}

// OwnershipTransferRow is the transfer projection (#52–#55).
type OwnershipTransferRow struct {
	ID          uuid.UUID
	CommunityID uuid.UUID
	FromUserID  uuid.UUID
	ToUserID    uuid.UUID
	State       string
	ExpiresAt   time.Time
	AcceptedAt  *time.Time
	RequestID   uuid.UUID
	CreatedAt   time.Time
	UpdatedAt   time.Time
	Version     int64
}

// CreateOwnershipTransferInput inserts a PENDING transfer (#52).
type CreateOwnershipTransferInput struct {
	ID              uuid.UUID
	CommunityID     uuid.UUID
	FromUserID      uuid.UUID
	ToUserID        uuid.UUID
	RequestID       uuid.UUID
	ReauthProofHash []byte
	ExpiresAt       time.Time
	Now             time.Time
}

// AcceptOwnershipTransferInput drives accept TX (#53).
type AcceptOwnershipTransferInput struct {
	TransferID      uuid.UUID
	ExpectedVersion int64
	ActorUserID     uuid.UUID
	AuditID         uuid.UUID
	OutboxID        uuid.UUID
	Now             time.Time
}

// AcceptOwnershipTransferResult is returned after a successful accept.
type AcceptOwnershipTransferResult struct {
	Transfer OwnershipTransferRow
	Header   CommunityHeader
}

// CancelOwnershipTransferInput cancels a PENDING transfer (#54).
type CancelOwnershipTransferInput struct {
	TransferID      uuid.UUID
	CommunityID     uuid.UUID
	ExpectedVersion int64
	ActorUserID     uuid.UUID
	Now             time.Time
}

// AuditLogCursor is keyset for audit list (#56).
type AuditLogCursor struct {
	CreatedAt time.Time
	ID        uuid.UUID
}

// AuditLogRow is one access_policy_audit entry.
type AuditLogRow struct {
	ID            uuid.UUID
	CommunityID   uuid.UUID
	ResourceType  string
	ResourceID    uuid.UUID
	ActorUserID   uuid.UUID
	Action        string
	PolicyVersion int64
	Reason        *string
	CreatedAt     time.Time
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
	// LoadAuthzBatch loads everything needed to evaluate many channels (any communities) in one pgx.Batch.
	LoadAuthzBatch(ctx context.Context, userID uuid.UUID, channelIDs []uuid.UUID) (AuthzBatch, error)
	// ListActiveCommunityIDs returns the communities where the user is an ACTIVE member (#60, cap 200).
	ListActiveCommunityIDs(ctx context.Context, userID uuid.UUID) ([]uuid.UUID, error)
	PatchMembership(ctx context.Context, in PatchMembershipInput) (MemberCard, error)
	ListJoinRequests(ctx context.Context, communityID uuid.UUID, cursor *JoinRequestCursor, limit int) ([]JoinRequestRow, error)
	ResolveJoinRequest(ctx context.Context, in ResolveJoinInput) (ResolveJoinResult, error)
	KickMember(ctx context.Context, in KickMemberInput) error
	// LoadMemberPriorities returns max role priority for an ACTIVE member (found=false if no ACTIVE membership).
	LoadMemberPriorities(ctx context.Context, communityID, userID uuid.UUID) (top int, found bool, err error)
	// MembershipUser maps an ACTIVE membership of the community to its user
	// (postgres.ErrNotFound otherwise); MEMBER overrides check hierarchy with it.
	MembershipUser(ctx context.Context, communityID, membershipID uuid.UUID) (uuid.UUID, error)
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
	LoadChannelTree(ctx context.Context, communityID, userID uuid.UUID) (ChannelTreeData, error)
	CreateCategory(ctx context.Context, in CreateCategoryInput) (CategoryRow, error)
	PatchCategory(ctx context.Context, in PatchCategoryInput) (CategoryRow, error)
	ArchiveCategory(ctx context.Context, in ArchiveCategoryInput) (alreadyArchived bool, err error)
	CreateChannel(ctx context.Context, in CreateChannelInput) (ChannelDetail, error)
	GetChannelDetail(ctx context.Context, channelID uuid.UUID) (ChannelDetail, error)
	// LookupChannelMeta returns community_id/state/version including DELETED rows (#42 idempotent).
	LookupChannelMeta(ctx context.Context, channelID uuid.UUID) (communityID uuid.UUID, state string, version int64, err error)
	PatchChannel(ctx context.Context, in PatchChannelInput) (ChannelDetail, error)
	MoveChannel(ctx context.Context, in MoveChannelInput) (ChannelDetail, error)
	ArchiveChannel(ctx context.Context, in ChannelLifecycleInput) (alreadyArchived bool, detail ChannelDetail, err error)
	RestoreChannel(ctx context.Context, in ChannelLifecycleInput) (ChannelDetail, error)
	SoftDeleteChannel(ctx context.Context, in ChannelLifecycleInput) (alreadyDeleted bool, err error)
	ListChannelOverrides(ctx context.Context, channelID uuid.UUID) ([]ChannelOverrideRowDetail, error)
	UpsertChannelOverride(ctx context.Context, in UpsertChannelOverrideInput) (ChannelOverrideRowDetail, error)
	DeleteChannelOverride(ctx context.Context, in DeleteChannelOverrideInput) error
	CountActiveInvites(ctx context.Context, communityID uuid.UUID) (int, error)
	CreateInvite(ctx context.Context, in CreateInviteInput) (InviteRow, error)
	ListActiveInvites(ctx context.Context, communityID uuid.UUID, createdBy *uuid.UUID) ([]InviteRow, error)
	GetInviteByID(ctx context.Context, communityID, inviteID uuid.UUID) (InviteRow, error)
	RevokeInvite(ctx context.Context, in RevokeInviteInput) (InviteRow, error)
	GetInviteByCodeHash(ctx context.Context, codeHash []byte) (InviteRow, error)
	GetInvitePreview(ctx context.Context, codeHash []byte) (InvitePreview, error)
	RedeemInvite(ctx context.Context, in RedeemInviteInput) (RedeemInviteResult, error)
	ListInviteRedemptions(ctx context.Context, communityID, inviteID uuid.UUID, cursor *InviteRedemptionCursor, limit int) ([]InviteRedemptionRow, error)
	CreateOwnershipTransfer(ctx context.Context, in CreateOwnershipTransferInput) (OwnershipTransferRow, error)
	GetPendingOwnershipTransfer(ctx context.Context, communityID uuid.UUID) (OwnershipTransferRow, error)
	GetOwnershipTransferByID(ctx context.Context, transferID uuid.UUID) (OwnershipTransferRow, error)
	AcceptOwnershipTransfer(ctx context.Context, in AcceptOwnershipTransferInput) (AcceptOwnershipTransferResult, error)
	CancelOwnershipTransfer(ctx context.Context, in CancelOwnershipTransferInput) (OwnershipTransferRow, error)
	ListAuditLog(ctx context.Context, communityID uuid.UUID, resourceType *string, cursor *AuditLogCursor, limit int) ([]AuditLogRow, error)
}

// OwnedCommunity is one row of #61 (Identity's deletion guard).
type OwnedCommunity struct {
	ID   uuid.UUID `json:"id"`
	Slug string    `json:"slug"`
	Name string    `json:"name"`
}

// ErasureRepository serves the account erasure saga.
type ErasureRepository interface {
	OwnedActive(ctx context.Context, userID uuid.UUID) ([]OwnedCommunity, error)
	// EraseUserStep runs one short transaction; done=true after the completion event.
	EraseUserStep(ctx context.Context, userID, requestID uuid.UUID, now time.Time) (bool, error)
}

// Entitlement is one plan feature of a subscriber (Subscription #13).
type Entitlement struct {
	Allowed bool
	Limit   *int64 // nil = unlimited
}

// Entitlements resolves plan limits; errors mean "unknown" (fail closed).
type Entitlements interface {
	Feature(ctx context.Context, subscriberType string, subscriberID uuid.UUID, feature string) (Entitlement, error)
}

// ChannelRef is a channel id with its lifecycle state.
type ChannelRef struct {
	ID    uuid.UUID
	State string
	// CategoryID is nil for a channel outside any category.
	CategoryID *uuid.UUID
}

// CommunityChannels is a community's live channels plus its AI settings
// (ReadableChannels / ListChannels for Search, GL-ADR-029).
type CommunityChannels struct {
	CommunityState string
	AI             AISettings
	Channels       []ChannelRef
}

// ChannelDirectory lists the non-deleted channels of one community.
// Separate from CommunityRepository so existing fakes stay small.
type ChannelDirectory interface {
	// LoadCommunityChannels returns ErrNotFound-equivalent (found=false) when the
	// community does not exist or is deleted.
	LoadCommunityChannels(ctx context.Context, communityID uuid.UUID) (CommunityChannels, bool, error)
}
