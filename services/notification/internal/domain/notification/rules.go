package notification

import (
	"strings"
	"unicode/utf8"

	"github.com/google/uuid"
)

// Fan-out bounds (notification-api-plan N3, D-N1).
const (
	// MaxRoleMembers: a mentioned role larger than this creates no rows.
	MaxRoleMembers = 500
	// MaxMentionedRoles: role mentions beyond this many are ignored.
	MaxMentionedRoles = 10
	// MaxRecipients caps one event's fan-out after dedupe.
	MaxRecipients = 1000
	// MaxPreviewRunes is the stored body preview length (N5: preview only).
	MaxPreviewRunes = 140
)

// MessageEvent is the part of message.created that decides recipients.
type MessageEvent struct {
	EventID     uuid.UUID
	MessageID   uuid.UUID
	CommunityID uuid.UUID
	ChannelID   uuid.UUID
	AuthorID    uuid.UUID
	ThreadID    *uuid.UUID
	Seq         int64
	Body        string

	MentionUsers []uuid.UUID
	MentionRoles []uuid.UUID
	Everyone     bool

	ReplyToAuthorID    *uuid.UUID
	ThreadRootAuthorID *uuid.UUID
}

// Candidate is a recipient before the ACL, block and preference filters.
type Candidate struct {
	UserID uuid.UUID
	Type   Type
}

// MessageCandidates applies plan §3: mentioned users and members of mentioned
// roles get MENTION; the reply target's and the thread root's authors get
// REPLY unless already mentioned. The author never notifies themself.
// @everyone creates no rows (N3). roleMembers holds only roles that were
// small enough to expand.
func MessageCandidates(e MessageEvent, roleMembers []uuid.UUID) []Candidate {
	seen := map[uuid.UUID]bool{e.AuthorID: true, uuid.Nil: true}
	out := make([]Candidate, 0, len(e.MentionUsers)+len(roleMembers)+2)
	add := func(id uuid.UUID, t Type) {
		if seen[id] || len(out) >= MaxRecipients {
			return
		}
		seen[id] = true
		out = append(out, Candidate{UserID: id, Type: t})
	}
	for _, id := range e.MentionUsers {
		add(id, TypeMention)
	}
	for _, id := range roleMembers {
		add(id, TypeMention)
	}
	if e.ReplyToAuthorID != nil {
		add(*e.ReplyToAuthorID, TypeReply)
	}
	if e.ThreadRootAuthorID != nil {
		add(*e.ThreadRootAuthorID, TypeReply)
	}
	return out
}

// Preview collapses whitespace and cuts body to MaxPreviewRunes with "…".
func Preview(body string) string {
	s := strings.Join(strings.Fields(body), " ")
	if utf8.RuneCountInString(s) <= MaxPreviewRunes {
		return s
	}
	r := []rune(s)
	return strings.TrimRight(string(r[:MaxPreviewRunes-1]), " ") + "…"
}
