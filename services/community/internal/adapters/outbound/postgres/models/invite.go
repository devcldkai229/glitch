package models

import (
	"time"

	"github.com/google/uuid"
)

// CommunityInvite maps community.community_invites.
type CommunityInvite struct {
	ID              uuid.UUID  `gorm:"column:id;type:uuid;primaryKey"`
	CommunityID     uuid.UUID  `gorm:"column:community_id;type:uuid"`
	CodeHash        []byte     `gorm:"column:code_hash"`
	CodePrefix      string     `gorm:"column:code_prefix"`
	CreatedByUserID uuid.UUID  `gorm:"column:created_by_user_id;type:uuid"`
	ChannelID       *uuid.UUID `gorm:"column:channel_id;type:uuid"`
	ExpiresAt       *time.Time `gorm:"column:expires_at"`
	MaxUses         *int       `gorm:"column:max_uses"`
	UsedCount       int        `gorm:"column:used_count"`
	State           string     `gorm:"column:state"`
	RevokedAt       *time.Time `gorm:"column:revoked_at"`
	RequireApproval bool       `gorm:"column:require_approval"`
	CreatedAt       time.Time  `gorm:"column:created_at"`
	UpdatedAt       time.Time  `gorm:"column:updated_at"`
	Version         int64      `gorm:"column:version"`
}

func (CommunityInvite) TableName() string { return "community.community_invites" }

// InviteRedemption maps community.invite_redemptions.
type InviteRedemption struct {
	ID             uuid.UUID  `gorm:"column:id;type:uuid;primaryKey"`
	InviteID       uuid.UUID  `gorm:"column:invite_id;type:uuid"`
	RedeemerUserID uuid.UUID  `gorm:"column:redeemer_user_id;type:uuid"`
	MembershipID   *uuid.UUID `gorm:"column:membership_id;type:uuid"`
	RedeemedAt     time.Time  `gorm:"column:redeemed_at"`
	IdempotencyKey uuid.UUID  `gorm:"column:idempotency_key;type:uuid"`
	Result         string     `gorm:"column:result"`
	CreatedAt      time.Time  `gorm:"column:created_at"`
}

func (InviteRedemption) TableName() string { return "community.invite_redemptions" }
