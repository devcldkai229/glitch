package invite

import (
	"time"

	"github.com/google/uuid"
)

// Invite is a hashed community join link.
type Invite struct {
	ID              uuid.UUID
	CommunityID     uuid.UUID
	CodeHash        []byte
	CodePrefix      string
	CreatedByUserID uuid.UUID
	ChannelID       *uuid.UUID
	ExpiresAt       *time.Time
	MaxUses         *int
	UsedCount       int
	State           State
	RevokedAt       *time.Time
	RequireApproval bool
	CreatedAt       time.Time
	UpdatedAt       time.Time
	Version         int64
}

// Redemption is an append-only invite use record.
type Redemption struct {
	ID             uuid.UUID
	InviteID       uuid.UUID
	RedeemerUserID uuid.UUID
	MembershipID   *uuid.UUID
	RedeemedAt     time.Time
	IdempotencyKey uuid.UUID
	Result         RedemptionResult
	CreatedAt      time.Time
}
