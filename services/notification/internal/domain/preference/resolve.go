package preference

import (
	"time"

	"github.com/google/uuid"
)

// Effective is the resolved preference of one recipient for one channel.
type Effective struct {
	Muted        bool
	MentionsOnly bool
	DeliverInApp bool
}

// Default applies when the user has no row (plan §4.2): in-app on.
var Default = Effective{DeliverInApp: true}

// Resolve merges a user's rows for (communityID, channelID) with the
// precedence CHANNEL > COMMUNITY > GLOBAL. A mute on any applicable scope
// mutes. Rows of other users or other scopes are ignored.
func Resolve(rows []Preference, userID, communityID, channelID uuid.UUID, now time.Time) Effective {
	var best *Preference
	rank := 0
	muted := false
	for i := range rows {
		p := &rows[i]
		if p.UserID != userID {
			continue
		}
		r := 0
		switch p.ScopeType {
		case ScopeGlobal:
			r = 1
		case ScopeCommunity:
			if p.CommunityID != nil && *p.CommunityID == communityID {
				r = 2
			}
		case ScopeChannel:
			if p.ChannelID != nil && *p.ChannelID == channelID {
				r = 3
			}
		}
		if r == 0 {
			continue
		}
		if p.MuteUntil != nil && p.MuteUntil.After(now) {
			muted = true
		}
		if r > rank {
			best, rank = p, r
		}
	}
	if best == nil {
		return Effective{Muted: muted, DeliverInApp: Default.DeliverInApp}
	}
	return Effective{Muted: muted, MentionsOnly: best.MentionsOnly, DeliverInApp: best.DeliverInApp}
}

// AllowsActivity reports whether a channel-activity notification (mention or
// reply) may be created. SYSTEM notifications bypass preferences.
func (e Effective) AllowsActivity(isMention bool) bool {
	if e.Muted || !e.DeliverInApp {
		return false
	}
	if e.MentionsOnly && !isMention {
		return false
	}
	return true
}
