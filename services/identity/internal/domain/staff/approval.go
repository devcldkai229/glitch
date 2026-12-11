package staff

import (
	"encoding/json"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"
)

// ApprovalStatus is the state of a four-eyes approval (contracts/ops/ops-approvals.md).
type ApprovalStatus string

// Approval states. REJECTED, EXPIRED, CANCELLED, EXECUTED and
// EXECUTION_FAILED are final.
const (
	ApprovalPending         ApprovalStatus = "PENDING"
	ApprovalApproved        ApprovalStatus = "APPROVED"
	ApprovalRejected        ApprovalStatus = "REJECTED"
	ApprovalExpired         ApprovalStatus = "EXPIRED"
	ApprovalCancelled       ApprovalStatus = "CANCELLED"
	ApprovalExecuting       ApprovalStatus = "EXECUTING"
	ApprovalExecuted        ApprovalStatus = "EXECUTED"
	ApprovalExecutionFailed ApprovalStatus = "EXECUTION_FAILED"
)

// Approval timings.
const (
	// ApprovalTTL: an approval expires 24 hours after it was asked, decided or not.
	ApprovalTTL = 24 * time.Hour
	// ExecutingStale: a claim not completed within this time is reconciled.
	ExecutingStale = 10 * time.Minute
)

// Audit actions of the approval lifecycle and of staff administration.
const (
	ActionApprovalCreate   = "governance.approval.create"
	ActionApprovalDecide   = "governance.approval.decide"
	ActionApprovalCancel   = "governance.approval.cancel"
	ActionApprovalClaim    = "governance.approval.claim"
	ActionApprovalComplete = "governance.approval.complete"
	ActionApprovalExpire   = "governance.approval.expire"

	ActionStaffInvite         = "identity.staff.invite"
	ActionStaffStatus         = "identity.staff.status"
	ActionStaffMFAReset       = "identity.staff.mfa_reset"
	ActionStaffSessionsRevoke = "identity.staff.sessions_revoke"
	ActionRoleChange          = "identity.role.assign"
)

// Approval is one request to run a T3 action once.
type Approval struct {
	ID               uuid.UUID
	Domain           string
	Action           string
	TargetRef        string
	ParamsHash       string
	Summary          map[string]any
	RequesterID      uuid.UUID
	ReasonCode       string
	ReasonNote       string
	CaseID           *uuid.UUID
	Status           ApprovalStatus
	ApproverID       *uuid.UUID
	DecisionNote     string
	DecidedAt        *time.Time
	ClaimedAt        *time.Time
	ExecutingService string
	CompletedAt      *time.Time
	AuditID          *uuid.UUID
	CreatedAt        time.Time
	ExpiresAt        time.Time
	Version          int64
}

// Final reports whether no transition leaves the state.
func (s ApprovalStatus) Final() bool {
	switch s {
	case ApprovalRejected, ApprovalExpired, ApprovalCancelled, ApprovalExecuted, ApprovalExecutionFailed:
		return true
	}
	return false
}

var targetRefRe = regexp.MustCompile(`^[a-z_]{1,32}:[A-Za-z0-9._@*-]{1,128}$`)

// ServiceOf is the service that executes a domain's actions: Identity runs
// the control plane (platform, AI and audit switches), every other domain
// is its own service.
func ServiceOf(domain string) string {
	switch domain {
	case "governance", "platform", "audit", "case", "ai":
		return "identity"
	}
	return domain
}

// ValidTargetRef checks the <type>:<id> shape of a target reference.
func ValidTargetRef(ref string) bool { return targetRefRe.MatchString(ref) }

// StaffTarget is the target reference of a staff member.
func StaffTarget(id uuid.UUID) string { return "staff:" + id.String() }

// NewStaffTarget is the target of an invitation: the staff member does not
// exist yet, so the email and roles are bound by params_hash.
const NewStaffTarget = "staff:new"

// MaxOpenApprovals bounds the undecided approvals of one requester, so that
// nobody buries a request among hundreds.
const MaxOpenApprovals = 20

// maxSummaryBytes leaves room for the jsonb encoding under the 2048 bytes of
// chk_ops_approvals_summary_size.
const maxSummaryBytes = 1400

// summaryKeys are the parameters an approval can show to its approver. A
// new action adds its parameters here: an approval whose parameters cannot
// all be shown is refused, so nobody approves what they were not shown. The
// email is that of a staff invitee, in full: a masked one would hide whose
// account is being created.
var summaryKeys = []string{
	"staff_id", "user_id", "roles", "grant", "revoke", "status", "expires_at", "email", "display_name",
	"refund_id", "intent_id", "gift_send_id", "settlement_id", "amount_minor", "currency",
	"reason", "bank_reference", "subscriber_id", "subscriber_type", "plan_code", "days", "key", "value", "service", "from", "to",
}

// Summary is what the approver sees of params: all of it, unchanged. ok is
// false when a key is unknown or a value is too long or nested.
func Summary(params map[string]any) (out map[string]any, ok bool) {
	for k, v := range params {
		if !slices.Contains(summaryKeys, k) || !showable(v, true) {
			return nil, false
		}
	}
	raw, err := json.Marshal(params)
	if err != nil || len(raw) > maxSummaryBytes || json.Unmarshal(raw, &out) != nil {
		return nil, false
	}
	return out, true
}

func showable(v any, list bool) bool {
	switch t := v.(type) {
	case string:
		return len(t) <= 320 && !strings.ContainsRune(t, 0)
	case []any:
		if !list || len(t) > 16 {
			return false
		}
		for _, e := range t {
			if !showable(e, false) {
				return false
			}
		}
		return true
	case []string:
		return list && len(t) <= 16
	case nil, bool, float64, json.Number, int, int64:
		return true
	}
	return false
}

// SummaryRoles lists the roles an approval would grant (grant or roles).
func SummaryRoles(summary map[string]any) []string {
	var out []string
	for _, k := range []string{"grant", "roles"} {
		list, _ := summary[k].([]any)
		for _, r := range list {
			if s, ok := r.(string); ok {
				out = append(out, s)
			}
		}
		if l, ok := summary[k].([]string); ok {
			out = append(out, l...)
		}
	}
	slices.Sort(out)
	return slices.Compact(out)
}

// TargetsStaff reports whether ref names staff member id.
func TargetsStaff(ref string, id uuid.UUID) bool {
	return strings.EqualFold(ref, StaffTarget(id))
}

// SortedRoles returns a sorted, de-duplicated copy (params_hash input).
func SortedRoles(roles []string) []string {
	out := slices.Clone(roles)
	if out == nil {
		out = []string{}
	}
	slices.Sort(out)
	return slices.Compact(out)
}
