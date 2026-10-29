package models

import (
	"time"

	"github.com/google/uuid"
)

// Community maps community.communities.
type Community struct {
	ID                 uuid.UUID  `gorm:"column:id;type:uuid;primaryKey"`
	OwnerUserID        uuid.UUID  `gorm:"column:owner_user_id;type:uuid"`
	Slug               string     `gorm:"column:slug"`
	SlugNormalized     string     `gorm:"column:slug_normalized"`
	Name               string     `gorm:"column:name"`
	Description        *string    `gorm:"column:description"`
	IconObjectKey      *string    `gorm:"column:icon_object_key"`
	BannerObjectKey    *string    `gorm:"column:banner_object_key"`
	Visibility         string     `gorm:"column:visibility"`
	JoinPolicy         string     `gorm:"column:join_policy"`
	MemberLimit        *int       `gorm:"column:member_limit"`
	MaxMembersReserved *int       `gorm:"column:max_members_reserved"`
	MemberCount        int        `gorm:"column:member_count"`
	State              string     `gorm:"column:state"`
	RulesVersion       int        `gorm:"column:rules_version"`
	PolicyVersion      int64      `gorm:"column:policy_version"`
	Settings           []byte     `gorm:"column:settings;type:jsonb"`
	ArchivedAt         *time.Time `gorm:"column:archived_at"`
	DeletedAt          *time.Time `gorm:"column:deleted_at"`
	CreatedAt          time.Time  `gorm:"column:created_at"`
	UpdatedAt          time.Time  `gorm:"column:updated_at"`
	Version            int64      `gorm:"column:version"`
}

func (Community) TableName() string { return "community.communities" }

// OwnershipTransfer maps community.ownership_transfers.
type OwnershipTransfer struct {
	ID              uuid.UUID  `gorm:"column:id;type:uuid;primaryKey"`
	CommunityID     uuid.UUID  `gorm:"column:community_id;type:uuid"`
	FromUserID      uuid.UUID  `gorm:"column:from_user_id;type:uuid"`
	ToUserID        uuid.UUID  `gorm:"column:to_user_id;type:uuid"`
	State           string     `gorm:"column:state"`
	ExpiresAt       time.Time  `gorm:"column:expires_at"`
	AcceptedAt      *time.Time `gorm:"column:accepted_at"`
	ReauthProofHash []byte     `gorm:"column:reauth_proof_hash"`
	RequestID       uuid.UUID  `gorm:"column:request_id;type:uuid"`
	CreatedAt       time.Time  `gorm:"column:created_at"`
	UpdatedAt       time.Time  `gorm:"column:updated_at"`
	Version         int64      `gorm:"column:version"`
}

func (OwnershipTransfer) TableName() string { return "community.ownership_transfers" }

// AccessPolicyAudit maps community.access_policy_audit.
type AccessPolicyAudit struct {
	ID            uuid.UUID `gorm:"column:id;type:uuid;primaryKey"`
	CommunityID   uuid.UUID `gorm:"column:community_id;type:uuid"`
	ResourceType  string    `gorm:"column:resource_type"`
	ResourceID    uuid.UUID `gorm:"column:resource_id;type:uuid"`
	ActorUserID   uuid.UUID `gorm:"column:actor_user_id;type:uuid"`
	Action        string    `gorm:"column:action"`
	BeforeHash    []byte    `gorm:"column:before_hash"`
	AfterHash     []byte    `gorm:"column:after_hash"`
	PolicyVersion int64     `gorm:"column:policy_version"`
	Reason        *string   `gorm:"column:reason"`
	CreatedAt     time.Time `gorm:"column:created_at"`
}

func (AccessPolicyAudit) TableName() string { return "community.access_policy_audit" }
