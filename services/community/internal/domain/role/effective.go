package role

import (
	"time"

	"github.com/google/uuid"
)

// EvalRole is a role row used by EvaluateEffective (includes id for override matching).
type EvalRole struct {
	ID        uuid.UUID
	Allow     PermissionSet
	Deny      PermissionSet
	IsDefault bool
	Priority  int
}

// ChannelOverride is one channel_permission_overrides row.
type ChannelOverride struct {
	PrincipalType string // ROLE | MEMBER
	PrincipalID   uuid.UUID
	Allow         PermissionSet
	Deny          PermissionSet
}

// ChannelEval is the channel snapshot for §5.2 Q3.
type ChannelEval struct {
	ID                uuid.UUID
	CommunityID       uuid.UUID
	Visibility        string
	State             string
	ChannelType       string
	PermissionVersion int64
	SlowmodeSeconds   *int
}

// EffectiveInput is the full §5.2 evaluation input.
type EffectiveInput struct {
	OwnerUserID    uuid.UUID
	UserID         uuid.UUID
	MembershipID   uuid.UUID
	MemberStatus   string
	BannedUntil    *time.Time
	MutedUntil     *time.Time
	CommunityID    uuid.UUID
	CommunityState string
	Roles          []EvalRole
	Channel        *ChannelEval // nil → community-level bits only
	Overrides      []ChannelOverride
	Now            time.Time
}

// EvaluateEffective implements plan §5.2 steps 1–8.
// ok=false means deny (caller maps to 404 concealment).
func EvaluateEffective(in EffectiveInput) (bits PermissionSet, ok bool) {
	now := in.Now
	if now.IsZero() {
		now = time.Now().UTC()
	}

	if in.UserID == uuid.Nil {
		return PermissionSet{}, false
	}
	if in.MemberStatus != "ACTIVE" {
		return PermissionSet{}, false
	}
	if in.BannedUntil != nil && in.BannedUntil.After(now) {
		return PermissionSet{}, false
	}
	if in.CommunityState != "ACTIVE" {
		return PermissionSet{}, false
	}

	if in.OwnerUserID != uuid.Nil && in.OwnerUserID == in.UserID {
		bits = AllBits
	} else {
		var allow, deny PermissionSet
		for _, r := range in.Roles {
			allow = allow.Or(r.Allow)
			deny = deny.Or(r.Deny)
		}
		bits = allow.AndNot(deny)
		if bits.Has(BitAdministrator) {
			bits = AllBits
		}
	}

	if in.Channel != nil {
		ch := in.Channel
		if ch.CommunityID != in.CommunityID || ch.State == "DELETED" {
			return PermissionSet{}, false
		}
		if bits.Has(BitAdministrator) && in.OwnerUserID == in.UserID {
			// owner already AllBits; still apply mute/announcement gates below
		} else if bits.Has(BitAdministrator) {
			bits = AllBits
		} else {
			roleIDs := make(map[uuid.UUID]struct{}, len(in.Roles))
			var everyoneID uuid.UUID
			for _, r := range in.Roles {
				roleIDs[r.ID] = struct{}{}
				if r.IsDefault {
					everyoneID = r.ID
				}
			}

			var everyoneAllow, everyoneDeny PermissionSet
			var roleAllow, roleDeny PermissionSet
			var memberAllow, memberDeny PermissionSet
			var hasEveryone, hasMember bool
			viewFromOverride := false

			for _, o := range in.Overrides {
				switch o.PrincipalType {
				case "ROLE":
					if o.PrincipalID == everyoneID && everyoneID != uuid.Nil {
						everyoneAllow, everyoneDeny = o.Allow, o.Deny
						hasEveryone = true
						if o.Allow.Has(BitViewChannel) {
							viewFromOverride = true
						}
					} else if _, ok := roleIDs[o.PrincipalID]; ok {
						roleAllow = roleAllow.Or(o.Allow)
						roleDeny = roleDeny.Or(o.Deny)
						if o.Allow.Has(BitViewChannel) {
							viewFromOverride = true
						}
					}
				case "MEMBER":
					if o.PrincipalID == in.MembershipID {
						memberAllow, memberDeny = o.Allow, o.Deny
						hasMember = true
						if o.Allow.Has(BitViewChannel) {
							viewFromOverride = true
						}
					}
				}
			}

			if hasEveryone {
				bits = bits.AndNot(everyoneDeny).Or(everyoneAllow)
			}
			if roleAllow != (PermissionSet{}) || roleDeny != (PermissionSet{}) {
				bits = bits.AndNot(roleDeny).Or(roleAllow)
			}
			if hasMember {
				bits = bits.AndNot(memberDeny).Or(memberAllow)
			}

			switch ch.Visibility {
			case "PRIVATE":
				if !bits.Has(BitViewChannel) || !viewFromOverride {
					return PermissionSet{}, false
				}
			case "INHERIT", "PUBLIC":
				if !bits.Has(BitViewChannel) {
					return PermissionSet{}, false
				}
			default:
				return PermissionSet{}, false
			}
		}

		if ch.ChannelType == "ANNOUNCEMENT" {
			if !bits.Has(BitManageMessages) {
				// Strip SEND unless explicitly allowed via override — already in bits;
				// plan: SEND only with MANAGE_MESSAGES or explicit override allow.
				// If neither MANAGE_MESSAGES nor BitSendMessages from a dedicated allow path,
				// clear SEND when MANAGE_MESSAGES missing and channel is ANNOUNCEMENT.
				// Explicit override may have set SEND; keep SEND only if MANAGE_MESSAGES or SEND was set after overrides.
				// Spec: "SEND_MESSAGES chỉ khi có MANAGE_MESSAGES hoặc override allow tường minh."
				// We treat Has(SEND) after overrides as explicit allow; also keep if MANAGE_MESSAGES.
				if !bits.Has(BitManageMessages) && !bits.Has(BitSendMessages) {
					// nothing
				} else if !bits.Has(BitManageMessages) {
					// Has SEND from somewhere — keep (override allow tường minh)
				} else {
					// has MANAGE_MESSAGES — keep SEND
				}
				if !bits.Has(BitManageMessages) {
					// If SEND only came from community base (EveryoneDefaultAllow), strip for ANNOUNCEMENT
					// unless an override explicitly allowed SEND. Tracked via: if no MANAGE_MESSAGES,
					// require SEND was granted by override. Approximate: clear SEND when no MANAGE_MESSAGES
					// and we cannot prove override — use viewFromOverride-style flag.
					// Simpler faithful rule used in tests: without MANAGE_MESSAGES, clear SEND_MESSAGES
					// unless member/role override Allow has SEND.
					explicitSend := false
					for _, o := range in.Overrides {
						if !o.Allow.Has(BitSendMessages) {
							continue
						}
						switch o.PrincipalType {
						case "MEMBER":
							if o.PrincipalID == in.MembershipID {
								explicitSend = true
							}
						case "ROLE":
							for _, r := range in.Roles {
								if r.ID == o.PrincipalID {
									explicitSend = true
									break
								}
							}
						}
					}
					if !explicitSend {
						bits = bits.AndNot(PermissionSet{}.With(BitSendMessages))
					}
				}
			}
		}
	}

	if in.Channel != nil && in.Channel.ChannelType != "VOICE" {
		// Voice bits only mean something on a VOICE channel (GL-ADR-032).
		bits = bits.AndNot(VoiceBits)
	}

	if in.Channel != nil && in.Channel.State == "ARCHIVED" {
		// Archive = read-only (#41): keep VIEW/READ; strip write/manage-content bits.
		bits = bits.AndNot(PermissionSet{}.With(
			BitSendMessages, BitSendInThreads, BitCreateThreads,
			BitAddReactions, BitAttachFiles, BitEmbedLinks, BitMentionEveryone,
			BitManageMessages, BitManageThreads, BitStartLive,
			BitConnectVoice, BitSpeak, BitStream, BitShareScreen,
			BitPublishGlints,
		))
	}

	if in.MutedUntil != nil && in.MutedUntil.After(now) {
		bits = bits.AndNot(PermissionSet{}.With(
			BitSendMessages, BitSendInThreads, BitAddReactions, BitStartLive,
			BitConnectVoice, BitSpeak, BitStream, BitShareScreen, // a timed-out member cannot join or talk in voice
			BitPublishGlints,
		))
	}

	return bits, true
}
