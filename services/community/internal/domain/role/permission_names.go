package role

import "strings"

// NameToBit maps permission names used by internal authz (#57) to bit indices.
var NameToBit = map[string]int{
	"VIEW_CHANNEL":     BitViewChannel,
	"READ_HISTORY":     BitReadHistory,
	"SEND_MESSAGES":    BitSendMessages,
	"SEND_IN_THREADS":  BitSendInThreads,
	"CREATE_THREADS":   BitCreateThreads,
	"ADD_REACTIONS":    BitAddReactions,
	"ATTACH_FILES":     BitAttachFiles,
	"EMBED_LINKS":      BitEmbedLinks,
	"MENTION_EVERYONE": BitMentionEveryone,
	"MANAGE_MESSAGES":  BitManageMessages,
	"MANAGE_THREADS":   BitManageThreads,
	"CREATE_INVITE":    BitCreateInvite,
	"MANAGE_INVITES":   BitManageInvites,
	"CHANGE_NICKNAME":  BitChangeNickname,
	"MANAGE_NICKNAMES": BitManageNicknames,
	"MODERATE_MEMBERS": BitModerateMembers,
	"KICK_MEMBERS":     BitKickMembers,
	"BAN_MEMBERS":      BitBanMembers,
	"MANAGE_MEMBERS":   BitManageMembers,
	"MANAGE_CHANNELS":  BitManageChannels,
	"MANAGE_ROLES":     BitManageRoles,
	"MANAGE_COMMUNITY": BitManageCommunity,
	"VIEW_AUDIT_LOG":   BitViewAuditLog,
	"START_LIVE":       BitStartLive,
	"CONNECT_VOICE":    BitConnectVoice,
	"SPEAK":            BitSpeak,
	"MUTE_MEMBERS":     BitMuteMembers,
	"DEAFEN_MEMBERS":   BitDeafenMembers,
	"MOVE_MEMBERS":     BitMoveMembers,
	"STREAM":           BitStream,
	"SHARE_SCREEN":     BitShareScreen,
	"PUBLISH_GLINTS":   BitPublishGlints,
	"MANAGE_GLINTS":    BitManageGlints,
	"ADMINISTRATOR":    BitAdministrator,
}

// ParsePermissionNames builds a PermissionSet from uppercase permission names.
// Unknown names return ok=false.
func ParsePermissionNames(names []string) (PermissionSet, bool) {
	var out PermissionSet
	for _, raw := range names {
		name := strings.ToUpper(strings.TrimSpace(raw))
		if name == "" {
			continue
		}
		bit, ok := NameToBit[name]
		if !ok {
			return PermissionSet{}, false
		}
		out = out.Set(bit)
	}
	return out, true
}

// MissingNames returns permission names in required that are not set in bits.
func MissingNames(bits PermissionSet, names []string) []string {
	var missing []string
	for _, raw := range names {
		name := strings.ToUpper(strings.TrimSpace(raw))
		if name == "" {
			continue
		}
		bit, ok := NameToBit[name]
		if !ok || !bits.Has(bit) {
			missing = append(missing, name)
		}
	}
	return missing
}
