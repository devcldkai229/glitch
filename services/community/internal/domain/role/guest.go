package role

// GuestCanViewChannel reports whether a guest (@everyone only) may see a channel.
// base = everyoneAllow &^ everyoneDeny; then ROLE override: (base &^ deny) | allow.
// PRIVATE channels stay hidden unless the @everyone ROLE override explicitly allows VIEW_CHANNEL.
func GuestCanViewChannel(everyoneBase PermissionSet, channelVisibility string, overrideAllow, overrideDeny PermissionSet) bool {
	bits := everyoneBase.AndNot(overrideDeny).Or(overrideAllow)
	if !bits.Has(BitViewChannel) {
		return false
	}
	switch channelVisibility {
	case "INHERIT", "PUBLIC":
		return true
	case "PRIVATE":
		return overrideAllow.Has(BitViewChannel)
	default:
		return false
	}
}
