// Package opsauth verifies ops tokens and enforces platform RBAC on /ops/v1
// routes (GL-ADR-068, contracts/ops/ops-auth.md).
//
// The permission catalogue is generated from contracts/ops/permissions.yaml
// by tools/ops-perms-gen.py (catalog_gen.go); a unit test fails when the
// generated file is older than the YAML.
package opsauth

import (
	"slices"
	"strings"
)

// Tier is the risk tier of a permission.
type Tier int

// Risk tiers: T0 read, T1 light, T2 important but reversible, T3 irreversible
// or money (four-eyes approval).
const (
	T0 Tier = iota
	T1
	T2
	T3
)

// String is "T0".."T3".
func (t Tier) String() string {
	switch t {
	case T0:
		return "T0"
	case T1:
		return "T1"
	case T2:
		return "T2"
	case T3:
		return "T3"
	}
	return "T?"
}

// NeedsReason reports whether the tier requires X-Glitch-Ops-Reason.
func (t Tier) NeedsReason() bool { return t >= T1 }

// NeedsStepUp reports whether the tier requires a recent MFA.
func (t Tier) NeedsStepUp() bool { return t >= T2 }

// NeedsIdempotencyKey reports whether the tier requires Idempotency-Key.
func (t Tier) NeedsIdempotencyKey() bool { return t >= T2 }

// Permission is one entry of permissions.yaml.
type Permission struct {
	ID         string
	Tier       Tier
	ApprovedBy string // T3 actions: the permission an approver must hold
	Approve    bool   // this permission decides approvals (kind: approve)
	Emergency  bool   // T2 incident stop: no approval, post-incident review
	GrantOnly  bool   // only a break-glass grant gives it, never a role
}

// NeedsApproval reports whether running the action needs a four-eyes approval.
func (p Permission) NeedsApproval() bool { return p.Tier == T3 && !p.Approve }

// Permissions lists the catalogue, sorted by id.
func Permissions() []Permission {
	out := make([]Permission, 0, len(permissions))
	for _, p := range permissions {
		out = append(out, p)
	}
	slices.SortFunc(out, func(a, b Permission) int { return strings.Compare(a.ID, b.ID) })
	return out
}

// Domain is the first segment of a permission id ("payment" for
// "payment.refund.retry").
func (p Permission) Domain() string {
	d, _, _ := strings.Cut(p.ID, ".")
	return d
}

// ApprovableActions lists the T3 actions roles may approve: those whose
// approved_by one of the roles grants.
func ApprovableActions(roleNames []string) []string {
	var out []string
	for _, p := range permissions {
		if p.NeedsApproval() && p.ApprovedBy != "" && Granted(roleNames, p.ApprovedBy) {
			out = append(out, p.ID)
		}
	}
	slices.Sort(out)
	return out
}

// Lookup returns the catalogue entry for id.
func Lookup(id string) (Permission, bool) {
	p, ok := permissions[id]
	return p, ok
}

// MustLookup returns the entry for id and panics when it is unknown. Routes
// call it at registration, so a typo fails at startup, not at request time.
func MustLookup(id string) Permission {
	p, ok := permissions[id]
	if !ok {
		panic("opsauth: unknown permission " + id)
	}
	return p
}

// KnownRole reports whether name is a role of the catalogue.
func KnownRole(name string) bool {
	_, ok := roles[name]
	return ok
}

// Roles lists the role names, sorted.
func Roles() []string {
	out := make([]string, 0, len(roles))
	for r := range roles {
		out = append(out, r)
	}
	slices.Sort(out)
	return out
}

// RolePermissions lists the permissions of role (nil when unknown).
func RolePermissions(role string) []string { return slices.Clone(roles[role]) }

// Granted reports whether any of roles grants perm.
func Granted(roleNames []string, perm string) bool {
	for _, r := range roleNames {
		if slices.Contains(roles[r], perm) {
			return true
		}
	}
	return false
}

// AuditScope lists the audit domains a role may read ("all" for every domain).
func AuditScope(role string) []string { return slices.Clone(auditScopes[role]) }

// Privileged reports whether granting role needs governance.access.approve
// from another PLATFORM_ADMIN.
func Privileged(role string) bool { return slices.Contains(privilegedRoles, role) }

// ValidReason reports whether code is in the reason catalogue.
func ValidReason(code string) bool { return slices.Contains(reasonCodes, code) }

// ReasonCodes lists the reason catalogue.
func ReasonCodes() []string { return slices.Clone(reasonCodes) }
