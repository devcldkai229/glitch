package ports

import (
	"time"

	"github.com/devcldkai229/glitch/services/community/internal/domain/role"
	"github.com/google/uuid"
)

// MemberAuthz is one user's membership in a MembersAuthz load (absent = not a member).
type MemberAuthz struct {
	MembershipID uuid.UUID
	Status       string
	BannedUntil  *time.Time
	MutedUntil   *time.Time
	RolesVersion int64
	// Roles are the user's granted (non-expired) roles; default roles are separate.
	Roles []role.EvalRole
}

// MembersAuthz is the many-users authorization load of one community (#63–#65).
type MembersAuthz struct {
	CommunityID    uuid.UUID
	OwnerUserID    uuid.UUID
	CommunityState string
	PolicyVersion  int64
	DefaultRoles   []role.EvalRole
	Members        map[uuid.UUID]*MemberAuthz
}
