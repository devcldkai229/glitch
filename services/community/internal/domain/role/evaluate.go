package role

import "github.com/google/uuid"

// RoleBits is the allow/deny pair used by EvaluateBase.
type RoleBits struct {
	Allow PermissionSet
	Deny  PermissionSet
}

// EvaluateBase computes community-level permissions (no channel overrides).
// Owner receives AllBits. Otherwise: OR(allows) &^ OR(denies); ADMINISTRATOR → AllBits.
// Non-member / empty roles (and non-owner) → empty set (deny).
func EvaluateBase(ownerID, userID uuid.UUID, roles []RoleBits) PermissionSet {
	if userID == uuid.Nil {
		return PermissionSet{}
	}
	if ownerID != uuid.Nil && ownerID == userID {
		return AllBits
	}
	if len(roles) == 0 {
		return PermissionSet{}
	}
	var allow, deny PermissionSet
	for _, r := range roles {
		allow = allow.Or(r.Allow)
		deny = deny.Or(r.Deny)
	}
	base := allow.AndNot(deny)
	if base.Has(BitAdministrator) {
		return AllBits
	}
	return base
}
