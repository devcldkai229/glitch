package models

import (
	"time"

	"github.com/devcldkai229/glitch/services/community/internal/domain/role"
	"github.com/google/uuid"
)

// ChannelCategory maps community.channel_categories.
type ChannelCategory struct {
	ID          uuid.UUID `gorm:"column:id;type:uuid;primaryKey"`
	CommunityID uuid.UUID `gorm:"column:community_id;type:uuid"`
	Name        string    `gorm:"column:name"`
	Position    float64   `gorm:"column:position;type:numeric(18,6)"`
	State       string    `gorm:"column:state"`
	CreatedAt   time.Time `gorm:"column:created_at"`
	UpdatedAt   time.Time `gorm:"column:updated_at"`
	Version     int64     `gorm:"column:version"`
}

func (ChannelCategory) TableName() string { return "community.channel_categories" }

// Channel maps community.channels.
type Channel struct {
	ID                uuid.UUID  `gorm:"column:id;type:uuid;primaryKey"`
	CommunityID       uuid.UUID  `gorm:"column:community_id;type:uuid"`
	CategoryID        *uuid.UUID `gorm:"column:category_id;type:uuid"`
	Name              string     `gorm:"column:name"`
	Slug              string     `gorm:"column:slug"`
	ChannelType       string     `gorm:"column:channel_type"`
	Visibility        string     `gorm:"column:visibility"`
	Topic             *string    `gorm:"column:topic"`
	Position          float64    `gorm:"column:position;type:numeric(18,6)"`
	SlowmodeSeconds   *int       `gorm:"column:slowmode_seconds"`
	UserLimit         *int       `gorm:"column:user_limit"`
	NSFW              bool       `gorm:"column:nsfw"`
	RetentionDays     *int       `gorm:"column:retention_days"`
	MessageCount      int64      `gorm:"column:message_count"`
	LastMessageID     *uuid.UUID `gorm:"column:last_message_id;type:uuid"`
	PermissionVersion int64      `gorm:"column:permission_version"`
	State             string     `gorm:"column:state"`
	ArchivedAt        *time.Time `gorm:"column:archived_at"`
	CreatedAt         time.Time  `gorm:"column:created_at"`
	UpdatedAt         time.Time  `gorm:"column:updated_at"`
	Version           int64      `gorm:"column:version"`
}

func (Channel) TableName() string { return "community.channels" }

// ChannelPermissionOverride maps community.channel_permission_overrides.
type ChannelPermissionOverride struct {
	ID            uuid.UUID          `gorm:"column:id;type:uuid;primaryKey"`
	ChannelID     uuid.UUID          `gorm:"column:channel_id;type:uuid"`
	CommunityID   uuid.UUID          `gorm:"column:community_id;type:uuid"`
	PrincipalType string             `gorm:"column:principal_type"`
	PrincipalID   uuid.UUID          `gorm:"column:principal_id;type:uuid"`
	AllowBits     role.PermissionSet `gorm:"column:allow_bits;type:bit(128)"`
	DenyBits      role.PermissionSet `gorm:"column:deny_bits;type:bit(128)"`
	Priority      int16              `gorm:"column:priority"`
	CreatedAt     time.Time          `gorm:"column:created_at"`
	UpdatedAt     time.Time          `gorm:"column:updated_at"`
	Version       int64              `gorm:"column:version"`
}

func (ChannelPermissionOverride) TableName() string {
	return "community.channel_permission_overrides"
}
