package models

import (
	"time"

	"github.com/devcldkai229/glitch/services/community/internal/domain/role"
	"github.com/google/uuid"
)

// CommunityMembership maps community.community_memberships.
type CommunityMembership struct {
	ID              uuid.UUID  `gorm:"column:id;type:uuid;primaryKey"`
	CommunityID     uuid.UUID  `gorm:"column:community_id;type:uuid"`
	UserID          uuid.UUID  `gorm:"column:user_id;type:uuid"`
	Status          string     `gorm:"column:status"`
	JoinedAt        *time.Time `gorm:"column:joined_at"`
	LeftAt          *time.Time `gorm:"column:left_at"`
	BannedUntil     *time.Time `gorm:"column:banned_until"`
	BanReason       *string    `gorm:"column:ban_reason"`
	InvitedByUserID *uuid.UUID `gorm:"column:invited_by_user_id;type:uuid"`
	Nickname        *string    `gorm:"column:nickname"`
	RolesVersion    int64      `gorm:"column:roles_version"`
	LastReadAt      *time.Time `gorm:"column:last_read_at"`
	LastActiveAt    *time.Time `gorm:"column:last_active_at"`
	MutedUntil      *time.Time `gorm:"column:muted_until"`
	CreatedAt       time.Time  `gorm:"column:created_at"`
	UpdatedAt       time.Time  `gorm:"column:updated_at"`
	Version         int64      `gorm:"column:version"`
}

func (CommunityMembership) TableName() string { return "community.community_memberships" }

// CommunityRole maps community.community_roles.
type CommunityRole struct {
	ID          uuid.UUID          `gorm:"column:id;type:uuid;primaryKey"`
	CommunityID uuid.UUID          `gorm:"column:community_id;type:uuid"`
	Name        string             `gorm:"column:name"`
	Priority    int                `gorm:"column:priority"`
	AllowBits   role.PermissionSet `gorm:"column:allow_bits;type:bit(128)"`
	DenyBits    role.PermissionSet `gorm:"column:deny_bits;type:bit(128)"`
	IsDefault   bool               `gorm:"column:is_default"`
	IsManaged   bool               `gorm:"column:is_managed"`
	ColorHex    *string            `gorm:"column:color_hex"`
	Position    *int               `gorm:"column:position"`
	CreatedAt   time.Time          `gorm:"column:created_at"`
	UpdatedAt   time.Time          `gorm:"column:updated_at"`
	Version     int64              `gorm:"column:version"`
}

func (CommunityRole) TableName() string { return "community.community_roles" }

// MembershipRoleGrant maps community.membership_role_grants.
type MembershipRoleGrant struct {
	ID              uuid.UUID  `gorm:"column:id;type:uuid;primaryKey"`
	CommunityID     uuid.UUID  `gorm:"column:community_id;type:uuid"`
	MembershipID    uuid.UUID  `gorm:"column:membership_id;type:uuid"`
	RoleID          uuid.UUID  `gorm:"column:role_id;type:uuid"`
	GrantedByUserID *uuid.UUID `gorm:"column:granted_by_user_id;type:uuid"`
	GrantedAt       time.Time  `gorm:"column:granted_at"`
	ExpiresAt       *time.Time `gorm:"column:expires_at"`
	CreatedAt       time.Time  `gorm:"column:created_at"`
	UpdatedAt       time.Time  `gorm:"column:updated_at"`
	Version         int64      `gorm:"column:version"`
}

func (MembershipRoleGrant) TableName() string { return "community.membership_role_grants" }

// MemberBanRecord maps community.member_ban_records.
type MemberBanRecord struct {
	ID          uuid.UUID  `gorm:"column:id;type:uuid;primaryKey"`
	CommunityID uuid.UUID  `gorm:"column:community_id;type:uuid"`
	UserID      uuid.UUID  `gorm:"column:user_id;type:uuid"`
	ActorUserID uuid.UUID  `gorm:"column:actor_user_id;type:uuid"`
	Reason      *string    `gorm:"column:reason"`
	StartsAt    time.Time  `gorm:"column:starts_at"`
	EndsAt      *time.Time `gorm:"column:ends_at"`
	RevokedAt   *time.Time `gorm:"column:revoked_at"`
	Status      string     `gorm:"column:status"`
	CreatedAt   time.Time  `gorm:"column:created_at"`
	UpdatedAt   time.Time  `gorm:"column:updated_at"`
	Version     int64      `gorm:"column:version"`
}

func (MemberBanRecord) TableName() string { return "community.member_ban_records" }
