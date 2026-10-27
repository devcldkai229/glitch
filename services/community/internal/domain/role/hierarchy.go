package role

// TopPriority returns the maximum role priority (empty → 0).
func TopPriority(roles []EvalRole) int {
	top := 0
	for _, r := range roles {
		if r.Priority > top {
			top = r.Priority
		}
	}
	return top
}

// CanModerate reports whether actor may moderate target (FR-015 hierarchy).
// Owner actor always may; target owner never; else actorTop > targetTop.
func CanModerate(actorIsOwner bool, actorTop, targetTop int, targetIsOwner bool) bool {
	if targetIsOwner {
		return false
	}
	if actorIsOwner {
		return true
	}
	return actorTop > targetTop
}

// CanAssignRoleBits reports whether actor may set allow/deny on a role (F-014).
// Owner is exempt; otherwise actor must cover every allow and deny bit.
func CanAssignRoleBits(actorIsOwner bool, actor, allow, deny PermissionSet) bool {
	if actorIsOwner {
		return true
	}
	return actor.Covers(allow) && actor.Covers(deny)
}

// CanManageRolesHierarchy reports whether a non-owner with MANAGE_ROLES
// may mutate roles (must hold priority above @everyone's 0).
func CanManageRolesHierarchy(actorIsOwner bool, actorTop int) bool {
	if actorIsOwner {
		return true
	}
	return actorTop > 0
}
