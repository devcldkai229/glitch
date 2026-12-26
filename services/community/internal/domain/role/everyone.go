package role

// EveryMemberHas reports whether every active member of the community holds
// `need` on a channel, whatever roles they carry. It is stricter than "the
// default role may": one role or member that is denied any of the bits is
// enough to say no, because content shown to all members must not reach
// someone who was shut out. Anything unknown answers false (fail closed).
//
// overrides are the rows of this channel only.
func EveryMemberHas(roles []EvalRole, ch ChannelEval, overrides []ChannelOverride, need PermissionSet) bool {
	if need == (PermissionSet{}) || ch.State == "DELETED" {
		return false
	}
	var def *EvalRole
	for i := range roles {
		if roles[i].IsDefault {
			def = &roles[i]
		}
		if overlaps(roles[i].Deny, need) {
			return false // holders of this role lose the bit everywhere
		}
	}
	if def == nil {
		return false
	}
	bits := def.Allow
	if bits.Has(BitAdministrator) {
		bits = AllBits
	}
	viewFromOverride := false
	for _, o := range overrides {
		if overlaps(o.Deny, need) {
			return false
		}
		if o.PrincipalType == "ROLE" && o.PrincipalID == def.ID {
			bits = bits.Or(o.Allow)
			viewFromOverride = o.Allow.Has(BitViewChannel)
		}
	}
	switch ch.Visibility {
	case "PUBLIC", "INHERIT":
	case "PRIVATE":
		if !viewFromOverride {
			return false
		}
	default:
		return false
	}
	return bits.Covers(need)
}

func overlaps(a, b PermissionSet) bool { return b.AndNot(a) != b }
