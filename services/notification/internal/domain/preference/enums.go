package preference

// ScopeType is the granularity of a notification preference row.
type ScopeType string

const (
	ScopeGlobal    ScopeType = "GLOBAL"
	ScopeCommunity ScopeType = "COMMUNITY"
	ScopeChannel   ScopeType = "CHANNEL"
)

// Valid reports whether s is an allowed ScopeType.
func (s ScopeType) Valid() bool {
	switch s {
	case ScopeGlobal, ScopeCommunity, ScopeChannel:
		return true
	default:
		return false
	}
}

// DigestMode controls batched delivery for a preference scope.
type DigestMode string

const (
	DigestOff     DigestMode = "OFF"
	DigestInstant DigestMode = "INSTANT"
	DigestDaily   DigestMode = "DAILY"
	DigestWeekly  DigestMode = "WEEKLY"
)

// Valid reports whether d is an allowed DigestMode.
func (d DigestMode) Valid() bool {
	switch d {
	case DigestOff, DigestInstant, DigestDaily, DigestWeekly:
		return true
	default:
		return false
	}
}
