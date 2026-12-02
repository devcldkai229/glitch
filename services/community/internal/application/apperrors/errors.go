package apperrors

import (
	"errors"
	"time"
)

var (
	ErrInvalidInput       = errors.New("community: invalid input")
	ErrForbidden          = errors.New("community: forbidden")
	ErrNotFound           = errors.New("community: not found")
	ErrSlugTaken          = errors.New("community: slug taken")
	ErrVersionConflict    = errors.New("community: version conflict")
	ErrQuotaExceeded      = errors.New("community: quota exceeded")
	ErrUnavailable        = errors.New("community: unavailable")
	ErrInactive           = errors.New("community: actor inactive")
	ErrInvalidState       = errors.New("community: invalid state")
	ErrReauthRequired     = errors.New("community: reauth required")
	ErrNotMember          = errors.New("community: not a member")
	ErrBanned             = errors.New("community: banned")
	ErrCommunityFull      = errors.New("community: member limit reached")
	ErrHierarchyViolation = errors.New("community: hierarchy violation")
	ErrAlreadyBanned      = errors.New("community: already banned")
	ErrRoleNameTaken      = errors.New("community: role name taken")
	ErrInviteInvalid      = errors.New("community: invite invalid")
	ErrInviteExhausted    = errors.New("community: invite exhausted")
	ErrTransferPending    = errors.New("community: ownership transfer already pending")
	ErrTransferInvalid    = errors.New("community: ownership transfer invalid")
)

// MaxOwnedCommunities is D9 hard cap.
const MaxOwnedCommunities = 200

// MaxActiveInvitesPerCommunity is D9 hard cap (plan §3).
const MaxActiveInvitesPerCommunity = 25

// MaxRolesPerCommunity is D9 hard cap (plan §3).
const MaxRolesPerCommunity = 250

// MaxCategoriesPerCommunity is D9 hard cap (plan §4.4).
const MaxCategoriesPerCommunity = 50

// MaxChannelsPerCommunity is D9 hard cap (plan §4.4).
const MaxChannelsPerCommunity = 500

// MaxOverridesPerChannel is D9 hard cap (plan §4.4).
const MaxOverridesPerChannel = 100

// MaxAuthzBatchChannels caps #58 check-batch (Realtime max_subs per frame).
const MaxAuthzBatchChannels = 100

// DeleteReauthWindow is the max age of auth_time for DELETE (#10).
const DeleteReauthWindow = 5 * time.Minute

// QuotaError is ErrQuotaExceeded with the plan feature and limit, so the
// client can show an upgrade prompt.
type QuotaError struct {
	Feature string
	Limit   int64
}

func (e *QuotaError) Error() string { return "community: quota exceeded: " + e.Feature }

// Unwrap keeps errors.Is(err, ErrQuotaExceeded) working.
func (e *QuotaError) Unwrap() error { return ErrQuotaExceeded }
