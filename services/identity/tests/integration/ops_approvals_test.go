package integration_test

import (
	"context"
	"errors"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/devcldkai229/glitch/libs/go/platform/opsauth"
	"github.com/devcldkai229/glitch/services/identity/internal/application/opsapprovals"
	"github.com/devcldkai229/glitch/services/identity/internal/application/staffadmin"
	"github.com/devcldkai229/glitch/services/identity/internal/application/staffenrol"
	"github.com/devcldkai229/glitch/services/identity/internal/application/stafflogin"
	"github.com/devcldkai229/glitch/services/identity/internal/domain/staff"
	"github.com/devcldkai229/glitch/services/identity/internal/platform/totp"
	"github.com/devcldkai229/glitch/services/identity/internal/ports"
	"github.com/google/uuid"
)

type govEnv struct {
	staffEnv
	mail    *staffMail
	ap      *opsapprovals.Service
	admin   *staffadmin.Service
	a, b, c opsapprovals.Actor // PLATFORM_ADMINs: a and b bootstrapped, c invited
	secrets map[string][]byte  // TOTP secret by email
}

// staffMail captures staff tickets instead of mailing them.
type staffMail struct{ to, kind, ticket string }

func (m *staffMail) SendStaffTicket(_ context.Context, to, kind, ticket string) error {
	m.to, m.kind, m.ticket = to, kind, ticket
	return nil
}

func adminActor(id uuid.UUID) opsapprovals.Actor {
	return opsapprovals.Actor{StaffID: id, Roles: []string{"PLATFORM_ADMIN"}, ReasonCode: "ACCESS_CHANGE"}
}

// newGovEnv enrols three admins, the third through the invite flow. The use
// cases run without the HTTP guard, so the tests act as the guard: they
// claim before executing.
func newGovEnv(t *testing.T) govEnv {
	t.Helper()
	e := newStaffEnv(t)
	ctx := context.Background()
	secretA, _ := enrolStaff(t, e, "a@ops.example")
	secretB, _ := enrolStaff(t, e, "b@ops.example")
	list, err := e.repo.ListStaff(ctx, "", "", nil, 10)
	if err != nil || len(list) != 2 {
		t.Fatalf("list: %v %d", err, len(list))
	}
	ap := &opsapprovals.Service{Store: e.repo, Now: e.clk.now}
	mail := &staffMail{}
	g := govEnv{
		staffEnv: e, ap: ap, secrets: map[string][]byte{"a@ops.example": secretA, "b@ops.example": secretB},
		mail:  mail,
		admin: &staffadmin.Service{Store: e.repo, Approvals: ap, Mail: mail, Now: e.clk.now},
		a:     adminActor(list[0].Account.ID), b: adminActor(list[1].Account.ID),
	}
	roles := []string{"PLATFORM_ADMIN"}
	id := g.approved(t, g.a, g.b, "identity.staff.manage", staff.NewStaffTarget, staffadmin.InviteParams("c@ops.example", "Cleo", roles))
	inv, err := g.admin.Invite(ctx, g.a, id, staffadmin.InviteInput{Email: "c@ops.example", DisplayName: "Cleo", Roles: roles})
	if err != nil {
		t.Fatalf("invite c: %v", err)
	}
	acc, err := e.enrol.AcceptInvite(ctx, mail.ticket, "Correct-Horse-9x")
	if err != nil {
		t.Fatalf("accept c: %v", err)
	}
	if _, err := e.enrol.Enrol(ctx, acc.EnrolmentTicket, totp.Code(totpSecret(t, acc.TOTPURI), totp.StepAt(e.clk.now()))); err != nil {
		t.Fatalf("enrol c: %v", err)
	}
	g.c = adminActor(inv.ID)
	return g
}

// loginAs opens an ops session and returns its handle.
func (g govEnv) loginAs(t *testing.T, email string) string {
	t.Helper()
	ctx := context.Background()
	g.clk.add(30 * time.Second) // a fresh TOTP step
	lr, err := g.login.Login(ctx, email, "Correct-Horse-9x", src2)
	if err != nil {
		t.Fatalf("login %s: %v", email, err)
	}
	sess, err := g.login.VerifyTOTP(ctx, lr.MFATicket, totp.Code(g.secrets[email], totp.StepAt(g.clk.now())), src2)
	if err != nil {
		t.Fatalf("verify %s: %v", email, err)
	}
	return sess.Handle
}

// approved creates an approval as req, approves it as by and claims it.
func (g govEnv) approved(t *testing.T, req, by opsapprovals.Actor, action, target string, params map[string]any) uuid.UUID {
	t.Helper()
	ctx := context.Background()
	x, err := g.ap.Create(ctx, req, opsapprovals.CreateInput{Action: action, TargetRef: target, Params: params})
	if err != nil {
		t.Fatalf("create %s: %v", action, err)
	}
	if _, err := g.ap.Decide(ctx, by, x.ID, opsapprovals.DecideInput{Approve: true}); err != nil {
		t.Fatalf("decide %s: %v", action, err)
	}
	if _, err := g.ap.Claim(ctx, x.ID, claimOf(req, action, target, params)); err != nil {
		t.Fatalf("claim %s: %v", action, err)
	}
	return x.ID
}

func claimOf(req opsapprovals.Actor, action, target string, params map[string]any) ports.ClaimRequest {
	h, _ := opsauth.ParamsHash(params)
	return ports.ClaimRequest{Service: "identity", Action: action, TargetRef: target, ParamsHash: h, RequesterID: req.StaffID}
}

func claimDetail(err error) ports.ClaimDetail {
	var ce *opsapprovals.ClaimError
	if errors.As(err, &ce) {
		return ce.Detail
	}
	return ""
}

func (g govEnv) status(t *testing.T, id uuid.UUID) staff.ApprovalStatus {
	t.Helper()
	x, err := g.ap.Load(context.Background(), id)
	if err != nil {
		t.Fatal(err)
	}
	return x.Status
}

func TestOpsApprovalLifecycle(t *testing.T) {
	g := newGovEnv(t)
	ctx := context.Background()
	params := staffadmin.InviteParams("Eve@Ops.Example", "Eve", []string{"SUPPORT"})
	x, err := g.ap.Create(ctx, g.a, opsapprovals.CreateInput{Action: "identity.staff.manage", TargetRef: staff.NewStaffTarget, Params: params})
	if err != nil {
		t.Fatal(err)
	}
	// The approver sees everything that will run; anything else is refused.
	if x.Summary["email"] != "eve@ops.example" || x.Summary["display_name"] != "Eve" {
		t.Fatalf("summary hides the invitee: %v", x.Summary)
	}
	for name, v := range map[string]map[string]any{
		"unknown key": {"staff_id": "x", "plan": "ultra"},
		"nested":      {"staff_id": map[string]any{"a": 1}},
		"long":        {"staff_id": strings.Repeat("x", 400)},
	} {
		if _, err := g.ap.Create(ctx, g.a, opsapprovals.CreateInput{Action: "identity.staff.manage", TargetRef: staff.NewStaffTarget, Params: v}); !errors.Is(err, opsapprovals.ErrInvalidInput) {
			t.Fatalf("%s params: %v", name, err)
		}
	}

	// Not approvable, bad target, missing reason.
	if _, err := g.ap.Create(ctx, g.a, opsapprovals.CreateInput{Action: "identity.staff.read", TargetRef: staff.NewStaffTarget, Params: params}); !errors.Is(err, opsapprovals.ErrNotApprovable) {
		t.Fatalf("T0 action: %v", err)
	}
	if _, err := g.ap.Create(ctx, g.a, opsapprovals.CreateInput{Action: "identity.staff.manage", TargetRef: "staff new", Params: params}); !errors.Is(err, opsapprovals.ErrInvalidInput) {
		t.Fatalf("bad target: %v", err)
	}
	noReason := g.a
	noReason.ReasonCode = ""
	if _, err := g.ap.Create(ctx, noReason, opsapprovals.CreateInput{Action: "identity.staff.manage", TargetRef: staff.NewStaffTarget, Params: params}); !errors.Is(err, opsapprovals.ErrInvalidInput) {
		t.Fatalf("no reason: %v", err)
	}

	// A claim before the decision is refused.
	if _, err := g.ap.Claim(ctx, x.ID, claimOf(g.a, "identity.staff.manage", staff.NewStaffTarget, params)); claimDetail(err) != ports.ClaimNotApproved {
		t.Fatalf("claim of a pending approval: %v", err)
	}
	// Four eyes; an approver needs governance.access.approve.
	if _, err := g.ap.Decide(ctx, g.a, x.ID, opsapprovals.DecideInput{Approve: true}); !errors.Is(err, opsapprovals.ErrSelfApproval) {
		t.Fatalf("self approval: %v", err)
	}
	support := opsapprovals.Actor{StaffID: uuid.Must(uuid.NewV7()), Roles: []string{"SUPPORT"}}
	if _, err := g.ap.Decide(ctx, support, x.ID, opsapprovals.DecideInput{Approve: true}); !errors.Is(err, opsapprovals.ErrNotApprover) {
		t.Fatalf("approver without the permission: %v", err)
	}
	stale := x.Version + 1
	if _, err := g.ap.Decide(ctx, g.b, x.ID, opsapprovals.DecideInput{Approve: true, Version: &stale}); !errors.Is(err, opsapprovals.ErrNotPending) {
		t.Fatalf("stale If-Match: %v", err)
	}
	if _, err := g.ap.Decide(ctx, g.b, x.ID, opsapprovals.DecideInput{Approve: true, Note: "ok"}); err != nil {
		t.Fatal(err)
	}
	if _, err := g.ap.Decide(ctx, g.b, x.ID, opsapprovals.DecideInput{Approve: false}); !errors.Is(err, opsapprovals.ErrNotPending) {
		t.Fatalf("second decision: %v", err)
	}
	if err := g.ap.Cancel(ctx, g.a, x.ID); !errors.Is(err, opsapprovals.ErrNotPending) {
		t.Fatalf("cancel after approval: %v", err)
	}

	// The claim binds requester, action, target and params.
	other := staffadmin.InviteParams("d@ops.example", "Eve", []string{"SUPPORT"})
	if _, err := g.ap.Claim(ctx, x.ID, claimOf(g.a, "identity.staff.manage", staff.NewStaffTarget, other)); claimDetail(err) != ports.ClaimMismatch {
		t.Fatalf("other params: %v", err)
	}
	if _, err := g.ap.Claim(ctx, x.ID, claimOf(g.b, "identity.staff.manage", staff.NewStaffTarget, params)); claimDetail(err) != ports.ClaimMismatch {
		t.Fatalf("other requester: %v", err)
	}
	if _, err := g.ap.Claim(ctx, x.ID, claimOf(g.a, "identity.staff.manage", staff.NewStaffTarget, params)); err != nil {
		t.Fatalf("claim: %v", err)
	}
	if _, err := g.ap.Claim(ctx, x.ID, claimOf(g.a, "identity.staff.manage", staff.NewStaffTarget, params)); claimDetail(err) != ports.ClaimUsed {
		t.Fatalf("second claim: %v", err)
	}

	inv, err := g.admin.Invite(ctx, g.a, x.ID, staffadmin.InviteInput{Email: "Eve@Ops.Example", DisplayName: "Eve", Roles: []string{"SUPPORT"}})
	if err != nil {
		t.Fatalf("invite: %v", err)
	}
	done, _ := g.ap.Load(ctx, x.ID)
	if done.Status != staff.ApprovalExecuted || done.AuditID == nil {
		t.Fatalf("approval after execution: %s %v", done.Status, done.AuditID)
	}
	// A late complete with the same outcome and audit row is idempotent;
	// another outcome is refused.
	if err := g.ap.Complete(ctx, x.ID, "identity", true, *done.AuditID); err != nil {
		t.Fatalf("idempotent complete: %v", err)
	}
	if err := g.ap.Complete(ctx, x.ID, "identity", false, uuid.Nil); !errors.Is(err, opsapprovals.ErrCompleteState) {
		t.Fatalf("conflicting complete: %v", err)
	}
	sum, err := g.admin.Get(ctx, inv.ID)
	if err != nil || sum.Account.Status != staff.StatusInvited || len(sum.Roles) != 1 || sum.Roles[0].Role != "SUPPORT" {
		t.Fatalf("invited staff: %+v %v", sum, err)
	}

	// Visibility: SUPPORT sees neither the approval nor the list; its own
	// requests only.
	if _, err := g.ap.Get(ctx, support, x.ID); !errors.Is(err, opsapprovals.ErrNotFound) {
		t.Fatalf("support reads an identity approval: %v", err)
	}
	if l, err := g.ap.List(ctx, support, opsapprovals.ListInput{}); err != nil || len(l) != 0 {
		t.Fatalf("support list: %d %v", len(l), err)
	}
	if l, err := g.ap.List(ctx, g.b, opsapprovals.ListInput{Status: "EXECUTED"}); err != nil || len(l) != 2 { // c's invite and this one
		t.Fatalf("admin list: %d %v", len(l), err)
	}
}

func TestOpsApprovalExpiryAndCancel(t *testing.T) {
	g := newGovEnv(t)
	ctx := context.Background()
	target := staff.StaffTarget(g.b.StaffID)
	params := staffadmin.MFAResetParams(g.b.StaffID)
	x, err := g.ap.Create(ctx, g.a, opsapprovals.CreateInput{Action: "identity.staff.mfa_reset", TargetRef: target, Params: params})
	if err != nil {
		t.Fatal(err)
	}
	// The target may not approve a change to itself.
	if _, err := g.ap.Decide(ctx, g.b, x.ID, opsapprovals.DecideInput{Approve: true}); !errors.Is(err, opsapprovals.ErrSelfApproval) {
		t.Fatalf("target approves: %v", err)
	}
	if err := g.ap.Cancel(ctx, g.b, x.ID); !errors.Is(err, opsapprovals.ErrNotRequester) {
		t.Fatalf("cancel by another: %v", err)
	}
	if err := g.ap.Cancel(ctx, g.a, x.ID); err != nil {
		t.Fatal(err)
	}
	if s := g.status(t, x.ID); s != staff.ApprovalCancelled {
		t.Fatalf("after cancel: %s", s)
	}

	y, err := g.ap.Create(ctx, g.a, opsapprovals.CreateInput{Action: "identity.staff.mfa_reset", TargetRef: target, Params: params})
	if err != nil {
		t.Fatal(err)
	}
	rec := &opsapprovals.Reconciler{Service: g.ap}
	st, err := rec.RunOnce(ctx)
	if err != nil || st.Pending["identity"] != 1 || st.Oldest["identity"].IsZero() {
		t.Fatalf("pending stats: %+v %v", st, err)
	}
	g.clk.add(staff.ApprovalTTL)
	if _, err := g.ap.Decide(ctx, g.b, y.ID, opsapprovals.DecideInput{Approve: true}); err == nil {
		t.Fatal("decision after the deadline accepted")
	}
	st, err = rec.RunOnce(ctx)
	if err != nil || st.Expired != 1 || st.Pending["identity"] != 0 {
		t.Fatalf("expiry: %+v %v", st, err)
	}
	if s := g.status(t, y.ID); s != staff.ApprovalExpired {
		t.Fatalf("after expiry: %s", s)
	}
	if _, err := g.ap.Claim(ctx, y.ID, claimOf(g.a, "identity.staff.mfa_reset", target, params)); claimDetail(err) != ports.ClaimExpired && claimDetail(err) != ports.ClaimNotApproved {
		t.Fatalf("claim of an expired approval: %v", err)
	}
}

func TestOpsApprovalReconcilesStaleIdentityClaims(t *testing.T) {
	g := newGovEnv(t)
	ctx := context.Background()
	// Claimed, then the process died before the change.
	target := staff.StaffTarget(g.b.StaffID)
	id := g.approved(t, g.a, g.c, "identity.staff.mfa_reset", target, staffadmin.MFAResetParams(g.b.StaffID))
	rec := &opsapprovals.Reconciler{Service: g.ap}
	if st, err := rec.RunOnce(ctx); err != nil || st.Resolved != 0 || st.Stuck != 0 {
		t.Fatalf("fresh claim touched: %+v %v", st, err)
	}
	g.clk.add(staff.ExecutingStale + time.Minute)
	st, err := rec.RunOnce(ctx)
	if err != nil || st.Resolved != 1 {
		t.Fatalf("reconcile: %+v %v", st, err)
	}
	if s := g.status(t, id); s != staff.ApprovalExecutionFailed {
		t.Fatalf("stale claim without a change: %s", s)
	}
}

func TestStaffAdminUnderApproval(t *testing.T) {
	g := newGovEnv(t)
	ctx := context.Background()

	// Self assignment is refused and fails the approval.
	self := staffadmin.RolesParams(g.a.StaffID, []string{"SUPPORT"}, nil, nil)
	sid := g.approved(t, g.a, g.b, "identity.role.assign", staff.StaffTarget(g.a.StaffID), self)
	if err := g.admin.ChangeRoles(ctx, g.a, sid, g.a.StaffID, staffadmin.RolesInput{Grant: []string{"SUPPORT"}}); !errors.Is(err, staffadmin.ErrSelfAssignment) {
		t.Fatalf("self assignment: %v", err)
	}
	if s := g.status(t, sid); s != staff.ApprovalExecutionFailed {
		t.Fatalf("approval after a refused change: %s", s)
	}

	// Revoking a role ends the sessions of the target.
	g.loginAs(t, "b@ops.example")
	if s, _ := g.admin.Sessions(ctx, g.b.StaffID); len(s) != 1 || s[0].RevokedAt != nil {
		t.Fatalf("sessions of b before: %+v", s)
	}
	params := staffadmin.RolesParams(g.b.StaffID, []string{"SECURITY_AUDITOR"}, []string{"PLATFORM_ADMIN"}, nil)
	rid := g.approved(t, g.a, g.c, "identity.role.assign", staff.StaffTarget(g.b.StaffID), params)
	if err := g.admin.ChangeRoles(ctx, g.a, rid, g.b.StaffID, staffadmin.RolesInput{Grant: []string{"SECURITY_AUDITOR"}, Revoke: []string{"PLATFORM_ADMIN"}}); err != nil {
		t.Fatalf("change roles: %v", err)
	}
	sum, _ := g.admin.Get(ctx, g.b.StaffID)
	if active := activeRoles(sum); len(active) != 1 || active[0] != "SECURITY_AUDITOR" {
		t.Fatalf("roles after change: %v", active)
	}
	if s, _ := g.admin.Sessions(ctx, g.b.StaffID); len(s) != 1 || s[0].RevokedAt == nil || s[0].RevokeReason != "ROLE_REMOVED" {
		t.Fatalf("session of b survived a role revocation: %+v", s)
	}
	if s := g.status(t, rid); s != staff.ApprovalExecuted {
		t.Fatalf("role approval: %s", s)
	}

	// Status transitions of b: ACTIVE -> SUSPENDED -> DISABLED, which is final.
	setStatus := func(to string) error {
		id := g.approved(t, g.a, g.c, "identity.staff.manage", staff.StaffTarget(g.b.StaffID), staffadmin.StatusParams(g.b.StaffID, to))
		return g.admin.SetStatus(ctx, g.a, id, g.b.StaffID, to)
	}
	if err := setStatus("SUSPENDED"); err != nil {
		t.Fatalf("suspend: %v", err)
	}
	if err := setStatus("INVITED"); !errors.Is(err, staffadmin.ErrInvalidTransition) {
		t.Fatalf("to INVITED: %v", err)
	}
	if err := setStatus("DISABLED"); err != nil {
		t.Fatalf("disable: %v", err)
	}
	if err := setStatus("ACTIVE"); !errors.Is(err, staffadmin.ErrInvalidTransition) {
		t.Fatalf("DISABLED is final: %v", err)
	}

	// The last active PLATFORM_ADMIN cannot be removed. a and c remain; a
	// is suspended behind the use case's back, after approving, so c is the
	// last one.
	last := staffadmin.StatusParams(g.c.StaffID, "SUSPENDED")
	lid := g.approved(t, g.b, g.a, "identity.staff.manage", staff.StaffTarget(g.c.StaffID), last)
	if _, err := g.db.Pool.Exec(ctx, `UPDATE identity.staff_accounts SET status = 'SUSPENDED' WHERE id = $1`, g.a.StaffID); err != nil {
		t.Fatal(err)
	}
	if err := g.admin.SetStatus(ctx, g.b, lid, g.c.StaffID, "SUSPENDED"); !errors.Is(err, staffadmin.ErrLastAdmin) {
		t.Fatalf("last admin suspended: %v", err)
	}
	if s := g.status(t, lid); s != staff.ApprovalExecutionFailed {
		t.Fatalf("last admin approval: %s", s)
	}
	if sum, _ := g.admin.Get(ctx, g.c.StaffID); sum.Account.Status != staff.StatusActive {
		t.Fatalf("c after a refused suspension: %s", sum.Account.Status)
	}
}

func activeRoles(s ports.StaffSummary) []string {
	var out []string
	for _, r := range s.Roles {
		if r.RevokedAt == nil {
			out = append(out, r.Role)
		}
	}
	return out
}

func TestStaffMFAResetAndSessions(t *testing.T) {
	g := newGovEnv(t)
	ctx := context.Background()
	id := g.approved(t, g.a, g.c, "identity.staff.mfa_reset", staff.StaffTarget(g.b.StaffID), staffadmin.MFAResetParams(g.b.StaffID))
	reset, err := g.admin.ResetMFA(ctx, g.a, id, g.b.StaffID)
	if err != nil {
		t.Fatalf("reset: %v", err)
	}
	if s := g.status(t, id); s != staff.ApprovalExecuted {
		t.Fatalf("approval: %s", s)
	}
	// The ticket goes to the target only, and needs their password too.
	if !reset.Delivered || g.mail.to != "b@ops.example" || g.mail.kind != ports.StaffMailMFAReset {
		t.Fatalf("reset mail: %+v %s %s", reset, g.mail.to, g.mail.kind)
	}
	if _, err := g.login.Login(ctx, "b@ops.example", "Correct-Horse-9x", src3); !errors.Is(err, stafflogin.ErrMFANotEnrolled) {
		t.Fatalf("login without a factor: %v", err)
	}
	if _, err := g.enrol.AcceptInvite(ctx, g.mail.ticket, "Not-The-Password-9x"); !errors.Is(err, staffenrol.ErrInvalidTicket) {
		t.Fatalf("reset ticket without the password: %v", err)
	}
	acc, err := g.enrol.AcceptInvite(ctx, g.mail.ticket, "Correct-Horse-9x")
	if err != nil {
		t.Fatalf("redeem the reset ticket: %v", err)
	}
	secret := totpSecret(t, acc.TOTPURI)
	if _, err := g.enrol.Enrol(ctx, acc.EnrolmentTicket, totp.Code(secret, totp.StepAt(g.clk.now()))); err != nil {
		t.Fatalf("enrol after reset: %v", err)
	}
	if _, err := g.admin.RevokeSessions(ctx, g.a, uuid.Must(uuid.NewV7()), nil); !errors.Is(err, staffadmin.ErrNotFound) {
		t.Fatalf("revoke for an unknown staff: %v", err)
	}
	g.secrets["b@ops.example"] = secret
	g.loginAs(t, "b@ops.example")
	if n, err := g.admin.RevokeSessions(ctx, g.a, g.b.StaffID, nil); err != nil || n != 1 {
		t.Fatalf("revoke: %d %v", n, err)
	}
	if n, err := g.admin.RevokeSessions(ctx, g.a, g.b.StaffID, nil); err != nil || n != 0 {
		t.Fatalf("second revoke: %d %v", n, err)
	}
}

// The approver is checked again when the approval is used.
func TestOpsApprovalRechecksTheApproverAtClaim(t *testing.T) {
	g := newGovEnv(t)
	ctx := context.Background()
	target, params := staff.StaffTarget(g.b.StaffID), staffadmin.StatusParams(g.b.StaffID, "SUSPENDED")
	x, err := g.ap.Create(ctx, g.a, opsapprovals.CreateInput{Action: "identity.staff.manage", TargetRef: target, Params: params})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := g.ap.Decide(ctx, g.c, x.ID, opsapprovals.DecideInput{Approve: true}); err != nil {
		t.Fatal(err)
	}
	set := func(sql string) {
		t.Helper()
		if _, err := g.db.Pool.Exec(ctx, sql, g.c.StaffID); err != nil {
			t.Fatal(err)
		}
	}
	claim := func() error {
		_, err := g.ap.Claim(ctx, x.ID, claimOf(g.a, "identity.staff.manage", target, params))
		return err
	}
	set(`UPDATE identity.staff_accounts SET status = 'SUSPENDED' WHERE id = $1`)
	if d := claimDetail(claim()); d != ports.ClaimNotApproved {
		t.Fatalf("suspended approver: %q", d)
	}
	set(`UPDATE identity.staff_accounts SET status = 'ACTIVE' WHERE id = $1`)
	set(`UPDATE identity.staff_role_assignments SET expires_at = now() - interval '1 hour' WHERE staff_id = $1`)
	if d := claimDetail(claim()); d != ports.ClaimNotApproved {
		t.Fatalf("approver without the role: %q", d)
	}
	set(`UPDATE identity.staff_role_assignments SET expires_at = NULL WHERE staff_id = $1`)
	if err := claim(); err != nil {
		t.Fatalf("restored approver: %v", err)
	}
	// Another service may not complete it.
	if err := g.ap.Complete(ctx, x.ID, "payment", false, uuid.Nil); !errors.Is(err, opsapprovals.ErrCompleteState) {
		t.Fatalf("complete by another service: %v", err)
	}
}

// Open approvals are capped, and an invitation can be withdrawn.
func TestOpsApprovalCapAndInviteWithdrawal(t *testing.T) {
	g := newGovEnv(t)
	ctx := context.Background()
	roles := []string{"SUPPORT"}
	id := g.approved(t, g.a, g.b, "identity.staff.manage", staff.NewStaffTarget, staffadmin.InviteParams("z@ops.example", "Zed", roles))
	inv, err := g.admin.Invite(ctx, g.a, id, staffadmin.InviteInput{Email: "z@ops.example", DisplayName: "Zed", Roles: roles})
	if err != nil {
		t.Fatal(err)
	}
	ticket := g.mail.ticket
	did := g.approved(t, g.a, g.b, "identity.staff.manage", staff.StaffTarget(inv.ID), staffadmin.StatusParams(inv.ID, "DISABLED"))
	if err := g.admin.SetStatus(ctx, g.a, did, inv.ID, "DISABLED"); err != nil {
		t.Fatalf("withdraw: %v", err)
	}
	if _, err := g.enrol.AcceptInvite(ctx, ticket, "Correct-Horse-9x"); !errors.Is(err, staffenrol.ErrInvalidTicket) {
		t.Fatalf("withdrawn invitation: %v", err)
	}
	for i := range staff.MaxOpenApprovals + 1 {
		_, err := g.ap.Create(ctx, g.a, opsapprovals.CreateInput{Action: "identity.staff.mfa_reset", TargetRef: staff.StaffTarget(g.b.StaffID), Params: staffadmin.MFAResetParams(g.b.StaffID)})
		if full := i == staff.MaxOpenApprovals; full != errors.Is(err, opsapprovals.ErrTooMany) {
			t.Fatalf("approval %d: %v", i, err)
		}
	}
}

// parallel runs fn n times at once and returns how many succeeded.
func parallel(n int, fn func(i int) error) int {
	var ok atomic.Int32
	var wg sync.WaitGroup
	for i := range n {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if fn(i) == nil {
				ok.Add(1)
			}
		}()
	}
	wg.Wait()
	return int(ok.Load())
}

func TestOpsApprovalRaces(t *testing.T) {
	g := newGovEnv(t)
	ctx := context.Background()
	target, params := staff.StaffTarget(g.b.StaffID), staffadmin.MFAResetParams(g.b.StaffID)
	x, err := g.ap.Create(ctx, g.a, opsapprovals.CreateInput{Action: "identity.staff.mfa_reset", TargetRef: target, Params: params})
	if err != nil {
		t.Fatal(err)
	}
	if n := parallel(6, func(i int) error {
		_, err := g.ap.Decide(ctx, g.c, x.ID, opsapprovals.DecideInput{Approve: i > 0})
		return err
	}); n != 1 {
		t.Fatalf("%d decisions won", n)
	}
	if x, _ = g.ap.Load(ctx, x.ID); x.Status != staff.ApprovalApproved { // the rejection won: take another
		id := g.approved(t, g.a, g.c, "identity.staff.mfa_reset", target, params)
		if s := g.status(t, id); s != staff.ApprovalExecuting {
			t.Fatal(s)
		}
	} else if n := parallel(6, func(int) error {
		_, err := g.ap.Claim(ctx, x.ID, claimOf(g.a, "identity.staff.mfa_reset", target, params))
		return err
	}); n != 1 {
		t.Fatalf("%d claims won", n)
	}

	// Two admins suspending each other, with c already out: one survives.
	suspend := func(by, on opsapprovals.Actor) uuid.UUID {
		return g.approved(t, by, g.c, "identity.staff.manage", staff.StaffTarget(on.StaffID), staffadmin.StatusParams(on.StaffID, "SUSPENDED"))
	}
	ids := []uuid.UUID{suspend(g.a, g.b), suspend(g.b, g.a)}
	if _, err := g.db.Pool.Exec(ctx, `UPDATE identity.staff_accounts SET status = 'SUSPENDED' WHERE id = $1`, g.c.StaffID); err != nil {
		t.Fatal(err)
	}
	if n := parallel(2, func(i int) error {
		if i == 0 {
			return g.admin.SetStatus(ctx, g.a, ids[0], g.b.StaffID, "SUSPENDED")
		}
		return g.admin.SetStatus(ctx, g.b, ids[1], g.a.StaffID, "SUSPENDED")
	}); n != 1 {
		t.Fatalf("%d of two mutual suspensions won", n)
	}
}
