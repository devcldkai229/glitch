package message

import "github.com/google/uuid"

// BodyFormat is how message body text is interpreted.
type BodyFormat string

const (
	BodyFormatPlain    BodyFormat = "PLAIN"
	BodyFormatMarkdown BodyFormat = "MARKDOWN"
)

// Valid reports whether f is an allowed BodyFormat.
func (f BodyFormat) Valid() bool {
	switch f {
	case BodyFormatPlain, BodyFormatMarkdown:
		return true
	default:
		return false
	}
}

// Kind classifies the message author/source.
type Kind string

const (
	KindUser   Kind = "USER"
	KindSystem Kind = "SYSTEM"
	KindBot    Kind = "BOT"
)

// AssistantUserID authors every BOT message ("GLITCH Assistant", AI-3 Q&A).
// It is not an Identity user: clients render kind=BOT with this author as the
// assistant, and the shared author column keeps dedup (uq_messages_client_dedup),
// outbox and enrichment working unchanged.
var AssistantUserID = uuid.MustParse("01930000-0000-7000-8000-00000000a551")

// AutoModUserID files the reports of AI moderation (GL-ADR-070). Like the
// assistant it is not an Identity user; message_reports.source says 'AI'.
var AutoModUserID = uuid.MustParse("01930000-0000-7000-8000-00000000a552")

// Valid reports whether k is an allowed Kind.
func (k Kind) Valid() bool {
	switch k {
	case KindUser, KindSystem, KindBot:
		return true
	default:
		return false
	}
}

// Status is the visibility/lifecycle of a message row.
type Status string

const (
	StatusActive  Status = "ACTIVE"
	StatusDeleted Status = "DELETED"
	StatusHidden  Status = "HIDDEN"
)

// Valid reports whether s is an allowed Status.
func (s Status) Valid() bool {
	switch s {
	case StatusActive, StatusDeleted, StatusHidden:
		return true
	default:
		return false
	}
}

// DeleteReason explains why a message was deleted.
type DeleteReason string

const (
	DeleteReasonUser      DeleteReason = "USER"
	DeleteReasonModerator DeleteReason = "MODERATOR"
	DeleteReasonRetention DeleteReason = "RETENTION"
	DeleteReasonLegal     DeleteReason = "LEGAL"
	// DeleteReasonAccountDeletion: Identity account-deletion workflow (#28).
	DeleteReasonAccountDeletion DeleteReason = "ACCOUNT_DELETION"
)

// Valid reports whether r is an allowed DeleteReason.
func (r DeleteReason) Valid() bool {
	switch r {
	case DeleteReasonUser, DeleteReasonModerator, DeleteReasonRetention, DeleteReasonLegal, DeleteReasonAccountDeletion:
		return true
	default:
		return false
	}
}

// ModerationState is content moderation visibility.
type ModerationState string

const (
	ModerationVisible    ModerationState = "VISIBLE"
	ModerationPending    ModerationState = "PENDING"
	ModerationRestricted ModerationState = "RESTRICTED"
)

// Valid reports whether m is an allowed ModerationState.
func (m ModerationState) Valid() bool {
	switch m {
	case ModerationVisible, ModerationPending, ModerationRestricted:
		return true
	default:
		return false
	}
}

// MentionType classifies an @-mention target.
type MentionType string

const (
	MentionTypeUser     MentionType = "USER"
	MentionTypeRole     MentionType = "ROLE"
	MentionTypeEveryone MentionType = "EVERYONE"
)

// Valid reports whether t is an allowed MentionType.
func (t MentionType) Valid() bool {
	switch t {
	case MentionTypeUser, MentionTypeRole, MentionTypeEveryone:
		return true
	default:
		return false
	}
}

// ScanState is antivirus/quarantine state for attachments and assets.
type ScanState string

const (
	ScanStatePending     ScanState = "PENDING"
	ScanStateClean       ScanState = "CLEAN"
	ScanStateQuarantined ScanState = "QUARANTINED"
	ScanStateFailed      ScanState = "FAILED"
)

// Valid reports whether s is an allowed ScanState.
func (s ScanState) Valid() bool {
	switch s {
	case ScanStatePending, ScanStateClean, ScanStateQuarantined, ScanStateFailed:
		return true
	default:
		return false
	}
}
