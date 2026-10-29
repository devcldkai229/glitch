package membership

// Status is a member's relationship to a community.
type Status string

const (
	StatusInvited Status = "INVITED"
	StatusPending Status = "PENDING"
	StatusActive  Status = "ACTIVE"
	StatusLeft    Status = "LEFT"
	StatusKicked  Status = "KICKED"
	StatusBanned  Status = "BANNED"
)

func (s Status) Valid() bool {
	switch s {
	case StatusInvited, StatusPending, StatusActive, StatusLeft, StatusKicked, StatusBanned:
		return true
	default:
		return false
	}
}

// BanStatus is the lifecycle of a ban record.
type BanStatus string

const (
	BanStatusActive  BanStatus = "ACTIVE"
	BanStatusRevoked BanStatus = "REVOKED"
	BanStatusExpired BanStatus = "EXPIRED"
)

func (s BanStatus) Valid() bool {
	switch s {
	case BanStatusActive, BanStatusRevoked, BanStatusExpired:
		return true
	default:
		return false
	}
}
