package channel

import (
	"time"

	"github.com/devcldkai229/glitch/services/community/internal/domain/role"
	"github.com/google/uuid"
)

// Category groups channels within a community.
type Category struct {
	ID          uuid.UUID
	CommunityID uuid.UUID
	Name        string
	Position    float64
	State       CategoryState
	CreatedAt   time.Time
	UpdatedAt   time.Time
	Version     int64
}

// Channel is a conversation surface inside a community.
type Channel struct {
	ID                uuid.UUID
	CommunityID       uuid.UUID
	CategoryID        *uuid.UUID
	Name              string
	Slug              string
	ChannelType       ChannelType
	Visibility        Visibility
	Topic             *string
	Position          float64
	SlowmodeSeconds   *int
	UserLimit         *int // VOICE only; nil = DefaultVoiceUserLimit
	NSFW              bool
	RetentionDays     *int
	MessageCount      int64
	LastMessageID     *uuid.UUID
	PermissionVersion int64
	State             State
	ArchivedAt        *time.Time
	CreatedAt         time.Time
	UpdatedAt         time.Time
	Version           int64
}

// PermissionOverride adjusts effective permissions for a channel principal.
type PermissionOverride struct {
	ID            uuid.UUID
	ChannelID     uuid.UUID
	CommunityID   uuid.UUID
	PrincipalType PrincipalType
	PrincipalID   uuid.UUID
	AllowBits     role.PermissionSet
	DenyBits      role.PermissionSet
	Priority      int16
	CreatedAt     time.Time
	UpdatedAt     time.Time
	Version       int64
}
