package role

import (
	"time"

	"github.com/google/uuid"
)

// Role is a community-scoped RBAC role with bitwise permissions.
type Role struct {
	ID          uuid.UUID
	CommunityID uuid.UUID
	Name        string
	Priority    int
	AllowBits   PermissionSet
	DenyBits    PermissionSet
	IsDefault   bool
	IsManaged   bool
	ColorHex    *string
	Position    *int
	CreatedAt   time.Time
	UpdatedAt   time.Time
	Version     int64
}
