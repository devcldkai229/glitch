package integration_test

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/devcldkai229/glitch/libs/go/platform/opsauth"
	httpapi "github.com/devcldkai229/glitch/services/identity/internal/adapters/inbound/http"
	"github.com/devcldkai229/glitch/services/identity/internal/domain/staff"
	"github.com/google/uuid"
)

// TestOpsV1OverHTTP drives /ops/v1 through the production guard: tokens are
// verified, introspected, stepped up and audited as in cmd/api.
func TestOpsV1OverHTTP(t *testing.T) {
	g := newGovEnv(t)
	ctx := context.Background()
	const internalKey = "e2e-internal-key-0123456789abcdef"
	srv := httptest.NewServer(httpapi.NewMux(httpapi.Deps{
		Ops: httpapi.OpsDeps{
			ServiceKeys: map[string]string{"payment": internalKey},
			BFFKey:      "ops-bff", Login: g.login, Enrol: g.enrol, Introspect: g.introspec, JWKS: g.signer.JWKS,
			V1: httpapi.OpsV1Deps{
				Guard:     httpapi.NewOpsGuard(opsIssuer, g.signer.PublicKey, g.introspec, g.ap, g.repo.AppendAudit),
				Approvals: g.ap, Staff: g.admin,
			},
		},
	}))
	t.Cleanup(srv.Close)

	token := func(handle string) string {
		t.Helper()
		tok, err := g.login.Token(ctx, handle)
		if err != nil {
			t.Fatal(err)
		}
		return tok.AccessToken
	}
	type hdr map[string]string
	write := hdr{opsauth.HeaderReason: "ACCESS_CHANGE", opsauth.HeaderIdempotency: "e2e-key-0001"}
	call := func(method, path, tok string, h hdr, body any) (int, map[string]any) {
		t.Helper()
		b, _ := json.Marshal(body)
		req, _ := http.NewRequest(method, srv.URL+path, bytes.NewReader(b))
		if tok != "" {
			req.Header.Set("Authorization", "Bearer "+tok)
		}
		for k, v := range h {
			req.Header.Set(k, v)
		}
		res, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer res.Body.Close()
		out := map[string]any{}
		_ = json.NewDecoder(res.Body).Decode(&out)
		return res.StatusCode, out
	}
	want := func(what string, status int, code string, gotS int, out map[string]any) {
		t.Helper()
		got, _ := out["error"].(string)
		if gotS != status || got != code {
			t.Fatalf("%s: %d %v, want %d %q", what, gotS, out, status, code)
		}
	}
	denied := func(reason string) int {
		t.Helper()
		var n int
		if err := g.db.Pool.QueryRow(ctx, `SELECT count(*) FROM identity.ops_audit WHERE outcome = 'DENIED' AND denied_reason = $1`, reason).Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}

	handleB := g.loginAs(t, "b@ops.example")
	handleA := g.loginAs(t, "a@ops.example")
	a, b := token(handleA), token(handleB)

	// No token; a user access token is not an ops token.
	s, out := call("GET", "/ops/v1/staff", "", nil, nil)
	want("no token", 401, "unauthorized", s, out)
	s, out = call("GET", "/ops/v1/staff", "not.a.token", nil, nil)
	want("bad token", 401, "unauthorized", s, out)

	s, out = call("GET", "/ops/v1/staff", a, nil, nil)
	if items, _ := out["items"].([]any); s != 200 || len(items) != 3 || items[0].(map[string]any)["email_masked"] == "a@ops.example" {
		t.Fatalf("list staff: %d %v", s, out)
	}

	invite := map[string]any{"email": "Dee@Ops.example", "display_name": "Dee", "roles": []string{"SUPPORT"}}
	s, out = call("POST", "/ops/v1/staff/invite", a, write, invite)
	want("no approval", 403, opsauth.DeniedApprovalRequired, s, out)
	withID := func(id string) hdr {
		h := hdr{opsauth.HeaderApprovalID: id}
		for k, v := range write {
			h[k] = v
		}
		return h
	}
	s, out = call("POST", "/ops/v1/staff/invite", a, withID(uuid.NewString()), invite)
	want("random approval id", 409, opsauth.DeniedApprovalInvalid, s, out)

	create := map[string]any{
		"action": "identity.staff.manage", "target_ref": staff.NewStaffTarget,
		"params": map[string]any{"email": "dee@ops.example", "display_name": "Dee", "roles": []string{"SUPPORT"}},
	}
	s, out = call("POST", "/ops/v1/approvals", a, nil, create)
	want("no reason", 400, opsauth.DeniedReasonMissing, s, out)
	s, out = call("POST", "/ops/v1/approvals", a, write, map[string]any{"action": "identity.staff.read"})
	want("not a T3 action", 400, "not_approvable", s, out)
	s, out = call("POST", "/ops/v1/approvals", a, write, create)
	id, _ := out["id"].(string)
	if s != 201 || id == "" {
		t.Fatalf("create: %d %v", s, out)
	}

	decide := map[string]any{"decision": "APPROVE"}
	s, out = call("POST", "/ops/v1/approvals/"+id+"/decision", a, write, decide)
	want("self approval", 403, "self_approval", s, out)
	s, out = call("POST", "/ops/v1/approvals/"+uuid.NewString()+"/decision", b, write, decide)
	want("unknown approval", 404, "not_found", s, out)
	if s, out = call("POST", "/ops/v1/approvals/"+id+"/decision", b, write, decide); s != 200 || out["status"] != "APPROVED" {
		t.Fatalf("decide: %d %v", s, out)
	}

	// The approved parameters only, then exactly once.
	tampered := map[string]any{"email": "dee@ops.example", "display_name": "Dee", "roles": []string{"PLATFORM_ADMIN"}}
	s, out = call("POST", "/ops/v1/staff/invite", a, withID(id), tampered)
	want("tampered roles", 409, opsauth.DeniedApprovalInvalid, s, out)
	s, out = call("POST", "/ops/v1/staff/invite", b, withID(id), invite)
	want("another requester", 409, opsauth.DeniedApprovalInvalid, s, out)
	renamed := map[string]any{"email": "dee@ops.example", "display_name": "Someone else", "roles": []string{"SUPPORT"}}
	s, out = call("POST", "/ops/v1/staff/invite", a, withID(id), renamed)
	want("another name", 409, opsauth.DeniedApprovalInvalid, s, out)
	// The reason of the approval is audited, not the executing header's; the
	// ticket is mailed, never answered.
	other := withID(id)
	other[opsauth.HeaderReason] = "TEST"
	s, out = call("POST", "/ops/v1/staff/invite", a, other, invite)
	if s != 201 || out["mail_sent"] != true || out["invite_token"] != nil || g.mail.to != "Dee@Ops.example" {
		t.Fatalf("invite: %d %v", s, out)
	}
	var reason string
	if err := g.db.Pool.QueryRow(ctx, `SELECT reason_code FROM identity.ops_audit WHERE approval_id = $1 AND action = $2`, id, staff.ActionStaffInvite).Scan(&reason); err != nil || reason != "ACCESS_CHANGE" {
		t.Fatalf("audited reason: %q %v", reason, err)
	}
	s, out = call("POST", "/ops/v1/staff/invite", a, withID(id), invite)
	want("replay", 409, opsauth.DeniedApprovalInvalid, s, out)
	if s, out = call("GET", "/ops/v1/approvals/"+id, b, nil, nil); s != 200 || out["status"] != "EXECUTED" {
		t.Fatalf("get: %d %v", s, out)
	}

	// The internal claim route needs the internal key, not an ops token.
	s, _ = call("POST", "/internal/v1/ops/approvals/"+id+"/claim", a, nil, map[string]any{})
	if s != 401 && s != 403 {
		t.Fatalf("internal claim with an ops token: %d", s)
	}
	s, out = call("POST", "/internal/v1/ops/approvals/"+id+"/claim", "", hdr{"X-Glitch-Internal-Key": internalKey}, map[string]any{"service": "payment"})
	want("internal claim of nothing", 409, opsauth.DeniedApprovalInvalid, s, out)

	// B's session is ended: the unexpired token no longer writes.
	if s, out = call("DELETE", "/ops/v1/staff/"+g.b.StaffID.String()+"/sessions", a, write, nil); s != 204 {
		t.Fatalf("revoke sessions: %d %v", s, out)
	}
	s, out = call("DELETE", "/ops/v1/staff/"+g.a.StaffID.String()+"/sessions", b, write, nil)
	want("revoked session", 401, opsauth.DeniedSessionInactive, s, out)

	// A's MFA goes stale: writes need a step-up.
	g.clk.add(opsauth.StepUpWindow + 1e9)
	a = token(handleA)
	s, out = call("DELETE", "/ops/v1/staff/"+g.b.StaffID.String()+"/sessions", a, write, nil)
	want("stale MFA", 403, opsauth.DeniedStepUp, s, out)

	// Refusals are audit rows.
	for _, r := range []string{opsauth.DeniedApprovalRequired, opsauth.DeniedReasonMissing, opsauth.DeniedSessionInactive, opsauth.DeniedStepUp, "not_approvable", "self_approval"} {
		if denied(r) == 0 {
			t.Errorf("no DENIED audit row for %s", r)
		}
	}
}

// TestOpsV1DisabledWithoutTheRealm: an unconfigured realm answers 503.
func TestOpsV1DisabledWithoutTheRealm(t *testing.T) {
	srv := httptest.NewServer(httpapi.NewMux(httpapi.Deps{}))
	t.Cleanup(srv.Close)
	for _, path := range []string{"/ops/v1/staff", "/ops/v1/approvals"} {
		res, err := http.Get(srv.URL + path)
		if err != nil {
			t.Fatal(err)
		}
		_ = res.Body.Close()
		if res.StatusCode != http.StatusServiceUnavailable {
			t.Errorf("%s: %d", path, res.StatusCode)
		}
	}
}
