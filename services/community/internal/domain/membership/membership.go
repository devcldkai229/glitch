package membership

import (
	"time"

	"github.com/google/uuid"
)

// Membership links a platform user to a community.
type Membership struct {
	ID              uuid.UUID
	CommunityID     uuid.UUID
	UserID          uuid.UUID
	Status          Status
	JoinedAt        *time.Time
	LeftAt          *time.Time
	BannedUntil     *time.Time
	BanReason       *string
	InvitedByUserID *uuid.UUID
	Nickname        *string
	RolesVersion    int64
	LastReadAt      *time.Time
	LastActiveAt    *time.Time
	MutedUntil      *time.Time
	CreatedAt       time.Time
	UpdatedAt       time.Time
	Version         int64
}

// RoleGrant binds a role to a membership within a community.
type RoleGrant struct {
	ID              uuid.UUID
	CommunityID     uuid.UUID
	MembershipID    uuid.UUID
	RoleID          uuid.UUID
	GrantedByUserID *uuid.UUID
	GrantedAt       time.Time
	ExpiresAt       *time.Time
	CreatedAt       time.Time
	UpdatedAt       time.Time
	Version         int64
}

// BanRecord tracks moderation bans for a user in a community.
type BanRecord struct {
	ID          uuid.UUID
	CommunityID uuid.UUID
	UserID      uuid.UUID
	ActorUserID uuid.UUID
	Reason      *string
	StartsAt    time.Time
	EndsAt      *time.Time
	RevokedAt   *time.Time
	Status      BanStatus
	CreatedAt   time.Time
	UpdatedAt   time.Time
	Version     int64
}
