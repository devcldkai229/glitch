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
