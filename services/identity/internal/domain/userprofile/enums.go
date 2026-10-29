package userprofile

// UserStatus is the account lifecycle state.
type UserStatus string

const (
	UserStatusActive          UserStatus = "ACTIVE"
	UserStatusSuspended       UserStatus = "SUSPENDED"
	UserStatusDeactivated     UserStatus = "DEACTIVATED"
	UserStatusDeletionPending UserStatus = "DELETION_PENDING"
	UserStatusDeleted         UserStatus = "DELETED"
)

// Valid reports whether s is an allowed UserStatus.
func (s UserStatus) Valid() bool {
	switch s {
	case UserStatusActive, UserStatusSuspended, UserStatusDeactivated,
		UserStatusDeletionPending, UserStatusDeleted:
		return true
	default:
		return false
	}
}

// Visibility controls public profile exposure.
type Visibility string

const (
	VisibilityPublic   Visibility = "PUBLIC"
	VisibilityPrivate  Visibility = "PRIVATE"
	VisibilityUnlisted Visibility = "UNLISTED"
)

// Valid reports whether v is an allowed Visibility.
func (v Visibility) Valid() bool {
	switch v {
	case VisibilityPublic, VisibilityPrivate, VisibilityUnlisted:
		return true
	default:
		return false
	}
}

// DigestFrequency is the notification digest preference.
type DigestFrequency string

const (
	DigestOff     DigestFrequency = "OFF"
	DigestInstant DigestFrequency = "INSTANT"
	DigestDaily   DigestFrequency = "DAILY"
	DigestWeekly  DigestFrequency = "WEEKLY"
)

// Valid reports whether d is an allowed DigestFrequency.
func (d DigestFrequency) Valid() bool {
	switch d {
	case DigestOff, DigestInstant, DigestDaily, DigestWeekly:
		return true
	default:
		return false
	}
}

// AvatarKind is how the profile avatar is represented.
type AvatarKind string

const (
	AvatarKindNone     AvatarKind = "NONE"
	AvatarKindDicebear AvatarKind = "DICEBEAR"
	AvatarKindObject   AvatarKind = "OBJECT"
)

// Valid reports whether k is an allowed AvatarKind.
func (k AvatarKind) Valid() bool {
	switch k {
	case AvatarKindNone, AvatarKindDicebear, AvatarKindObject:
		return true
	default:
		return false
	}
}

// InterestSource is how a topic interest was captured.
type InterestSource string

const (
	InterestSourceExplicit InterestSource = "EXPLICIT"
	InterestSourceImported InterestSource = "IMPORTED"
)

// Valid reports whether s is an allowed InterestSource.
func (s InterestSource) Valid() bool {
	switch s {
	case InterestSourceExplicit, InterestSourceImported:
		return true
	default:
		return false
	}
}

// BlockReason is an optional reason for a user block.
type BlockReason string

const (
	BlockReasonUserChoice BlockReason = "USER_CHOICE"
	BlockReasonSafety     BlockReason = "SAFETY"
)

// Valid reports whether r is an allowed BlockReason.
func (r BlockReason) Valid() bool {
	switch r {
	case BlockReasonUserChoice, BlockReasonSafety:
		return true
	default:
		return false
	}
}
