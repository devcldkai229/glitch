package role

import "fmt"

// Permission bit indices (plan §6). Bit 0 is the leftmost bit of bit(128).
const (
	BitViewChannel     = 0
	BitReadHistory     = 1
	BitSendMessages    = 2
	BitSendInThreads   = 3
	BitCreateThreads   = 4
	BitAddReactions    = 5
	BitAttachFiles     = 6
	BitEmbedLinks      = 7
	BitMentionEveryone = 8
	BitManageMessages  = 9
	BitManageThreads   = 10
	BitCreateInvite    = 11
	BitManageInvites   = 12
	BitChangeNickname  = 13
	BitManageNicknames = 14
	BitModerateMembers = 15
	BitKickMembers     = 16
	BitBanMembers      = 17
	BitManageMembers   = 18
	BitManageChannels  = 19
	BitManageRoles     = 20
	BitManageCommunity = 21
	BitViewAuditLog    = 22
	BitStartLive       = 23
	BitAdministrator   = 24
	// Voice (GL-ADR-032). Meaningful on VOICE channels only (see effective.go).
	BitConnectVoice  = 25
	BitSpeak         = 26
	BitMuteMembers   = 27
	BitDeafenMembers = 28
	BitMoveMembers   = 29 // disconnect / move members out of a voice channel
	BitStream        = 30 // camera / live video in a voice channel
	BitShareScreen   = 31 // share the screen (and its audio) in a voice channel
	// Glints (GL-ADR-038): publish a Glint into a community / channel, and
	// manage (pin, feature, remove) Glints of others there.
	BitPublishGlints = 32
	BitManageGlints  = 33
)

// VoiceBits are the bits that only apply to VOICE channels.
var VoiceBits = PermissionSet{}.With(BitConnectVoice, BitSpeak, BitMuteMembers, BitDeafenMembers, BitMoveMembers, BitStream, BitShareScreen)

// AllBits is every defined permission bit set.
var AllBits = PermissionSet{}.With(
	BitViewChannel, BitReadHistory, BitSendMessages, BitSendInThreads, BitCreateThreads,
	BitAddReactions, BitAttachFiles, BitEmbedLinks, BitMentionEveryone, BitManageMessages,
	BitManageThreads, BitCreateInvite, BitManageInvites, BitChangeNickname, BitManageNicknames,
	BitModerateMembers, BitKickMembers, BitBanMembers, BitManageMembers, BitManageChannels,
	BitManageRoles, BitManageCommunity, BitViewAuditLog, BitStartLive, BitAdministrator,
	BitConnectVoice, BitSpeak, BitMuteMembers, BitDeafenMembers, BitMoveMembers, BitStream, BitShareScreen,
	BitPublishGlints, BitManageGlints,
)

// EveryoneDefaultAllow is the @everyone allow mask (plan §6 checkmarks).
var EveryoneDefaultAllow = PermissionSet{}.With(
	BitViewChannel, BitReadHistory, BitSendMessages, BitSendInThreads, BitCreateThreads,
	BitAddReactions, BitAttachFiles, BitEmbedLinks, BitCreateInvite, BitChangeNickname,
	BitConnectVoice, BitSpeak, BitStream, BitShareScreen,
	BitPublishGlints,
)

// With returns a copy of p with the given bit indices set.
func (p PermissionSet) With(bits ...int) PermissionSet {
	out := p
	for _, b := range bits {
		out = out.Set(b)
	}
	return out
}

// Set returns a copy with bit n set.
func (p PermissionSet) Set(n int) PermissionSet {
	if n < 0 || n >= permissionBitWidth {
		return p
	}
	if n < 64 {
		p[0] |= 1 << (63 - uint(n))
	} else {
		p[1] |= 1 << (127 - uint(n))
	}
	return p
}

// Has reports whether bit n is set.
func (p PermissionSet) Has(n int) bool {
	if n < 0 || n >= permissionBitWidth {
		return false
	}
	if n < 64 {
		return (p[0]>>(63-uint(n)))&1 == 1
	}
	return (p[1]>>(127-uint(n)))&1 == 1
}

// Or returns the bitwise OR of p and other.
func (p PermissionSet) Or(other PermissionSet) PermissionSet {
	return PermissionSet{p[0] | other[0], p[1] | other[1]}
}

// AndNot returns p with bits in other cleared (p &^ other).
func (p PermissionSet) AndNot(other PermissionSet) PermissionSet {
	return PermissionSet{p[0] &^ other[0], p[1] &^ other[1]}
}

// Covers reports whether every bit in subset is also set in p (F-014).
func (p PermissionSet) Covers(subset PermissionSet) bool {
	cleared := subset.AndNot(p)
	return cleared[0] == 0 && cleared[1] == 0
}

// Disjoint reports whether p and other share no bits.
func (p PermissionSet) Disjoint(other PermissionSet) bool {
	return p[0]&other[0] == 0 && p[1]&other[1] == 0
}

// BitString returns the PostgreSQL bit(128) literal form.
func (p PermissionSet) BitString() string {
	return p.toBitString()
}

// HexString returns 32 lowercase hex characters encoding the 128-bit set (event-backbone §3).
func (p PermissionSet) HexString() string {
	return fmt.Sprintf("%016x%016x", p[0], p[1])
}
