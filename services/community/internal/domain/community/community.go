package community

import (
	"encoding/json"
	"time"

	"github.com/google/uuid"
)

// Community is the tenant aggregate for channels, members, and policy.
type Community struct {
	ID                 uuid.UUID
	OwnerUserID        uuid.UUID
	Slug               string
	SlugNormalized     string
	Name               string
	Description        *string
	IconObjectKey      *string
	BannerObjectKey    *string
	Visibility         Visibility
	JoinPolicy         JoinPolicy
	MemberLimit        *int
	MaxMembersReserved *int
	MemberCount        int
	State              State
	RulesVersion       int
	PolicyVersion      int64
	Settings           json.RawMessage
	ArchivedAt         *time.Time
	DeletedAt          *time.Time
	CreatedAt          time.Time
	UpdatedAt          time.Time
	Version            int64
}

// OwnershipTransfer records a pending or completed owner handoff.
type OwnershipTransfer struct {
	ID              uuid.UUID
	CommunityID     uuid.UUID
	FromUserID      uuid.UUID
	ToUserID        uuid.UUID
	State           TransferState
	ExpiresAt       time.Time
	AcceptedAt      *time.Time
	ReauthProofHash []byte
	RequestID       uuid.UUID
	CreatedAt       time.Time
	UpdatedAt       time.Time
	Version         int64
}

// PolicyAudit is an append-only access policy change record.
type PolicyAudit struct {
	ID            uuid.UUID
	CommunityID   uuid.UUID
	ResourceType  string
	ResourceID    uuid.UUID
	ActorUserID   uuid.UUID
	Action        string
	BeforeHash    []byte
	AfterHash     []byte
	PolicyVersion int64
	Reason        *string
	CreatedAt     time.Time
}
