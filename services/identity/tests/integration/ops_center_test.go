package integration_test

import (
	"context"
	"net/http"
	"testing"

	"github.com/google/uuid"

	"github.com/devcldkai229/glitch/libs/go/platform/opsauth"
	"github.com/devcldkai229/glitch/libs/go/platform/opskit/opskittest"
	httpapi "github.com/devcldkai229/glitch/services/identity/internal/adapters/inbound/http"
	"github.com/devcldkai229/glitch/services/identity/internal/domain/staff"
)

// TestOpsCenter drives users, cases, flags and the audit view on the real
// schema: each action is audited, roles decide, and repeats run once.
func TestOpsCenter(t *testing.T) {
	g := newGovEnv(t)
	ctx := context.Background()
	const issuer = "https://id.test.glitch.local"
	h := opskittest.New(t, "identity", "identity", g.db.Pool, nil)
	var evicted []uuid.UUID
	center := &httpapi.OpsCenter{Kit: httpapi.NewOpsKit(h.Kit, h.Kit.Guard), UserIssuer: issuer,
		EvictUser: func(_ context.Context, id uuid.UUID) { evicted = append(evicted, id) }}
	mux := http.NewServeMux()
	center.Register(mux)
	h.Handler = mux
	h.Staff = g.a.StaffID

	user, account := uuid.Must(uuid.NewV7()), uuid.Must(uuid.NewV7())
	exec := func(sql string, args ...any) {
		t.Helper()
		if _, err := g.db.Pool.Exec(ctx, sql, args...); err != nil {
			t.Fatal(err)
		}
	}
	exec(`INSERT INTO identity.auth_accounts (id, email, email_normalized, password_hash, email_verified_at)
		VALUES ($1, 'Mina@example.com', 'mina@example.com', 'x', now())`, account)
	exec(`INSERT INTO identity.user_profiles (id, oidc_issuer, oidc_subject, handle, handle_normalized, display_name, status, profile_visibility)
		VALUES ($1, $2, $3, 'mina', 'mina', 'Mina', 'ACTIVE', 'PUBLIC')`, user, issuer, account.String())
	exec(`INSERT INTO identity.auth_refresh_tokens (id, account_id, family_id, token_hash, auth_time, expires_at)
		VALUES ($1, $2, $1, '\x01', now(), now() + interval '1 day')`, uuid.Must(uuid.NewV7()), account)

	do := func(method, path, role string, body any, want int, hdr ...opskittest.Header) map[string]any {
		t.Helper()
		c, b := h.Do(method, path, role, body, hdr...)
		if c != want {
			t.Fatalf("%s %s as %q: %d %v, want %d", method, path, role, c, b, want)
		}
		return b
	}
	items := func(b map[string]any) []any { l, _ := b["items"].([]any); return l }

	// Every role may open the center; nobody without a token.
	for _, r := range opsauth.Roles() {
		if b := do("GET", "/ops/v1/me", r, nil, 200); len(b["permissions"].([]any)) == 0 {
			t.Fatalf("%s has no permissions", r)
		}
	}
	do("GET", "/ops/v1/me", "", nil, 401)

	// Lookup is exact: id, handle, email. The email is masked.
	for _, q := range []string{user.String(), "mina", "@Mina", "MINA@example.com"} {
		b := do("GET", "/ops/v1/users?q="+q, "SUPPORT", nil, 200)
		l := items(b)
		if len(l) != 1 || l[0].(map[string]any)["email_masked"] == "Mina@example.com" {
			t.Fatalf("lookup %q: %v", q, b)
		}
	}
	if l := items(do("GET", "/ops/v1/users?q=mina@example.co", "SUPPORT", nil, 200)); len(l) != 0 {
		t.Fatalf("no prefix search: %v", l)
	}
	do("GET", "/ops/v1/users?q=mina", "PLATFORM_OPS", nil, 403)
	u := "/ops/v1/users/" + user.String()
	if b := do("GET", u, "SUPPORT", nil, 200); b["sessions"].(map[string]any)["active"] != float64(1) {
		t.Fatalf("detail: %v", b)
	}
	if b := do("POST", u+"/pii/reveal", "SUPPORT", map[string]any{"fields": []string{"email"}}, 200); b["email"] != "Mina@example.com" {
		t.Fatalf("reveal: %v", b)
	}
	if h.Audits("identity.user.pii_reveal", "SUCCEEDED") != 1 {
		t.Fatal("a reveal is audited")
	}

	do("POST", u+"/suspend", "SUPPORT", nil, 403)
	do("POST", u+"/suspend", "TRUST_SAFETY", nil, 409, opskittest.Header{Name: "If-Match", Value: "99"})
	if b := do("POST", u+"/suspend", "TRUST_SAFETY", nil, 200); b["status"] != "SUSPENDED" || b["sessions"].(map[string]any)["active"] != float64(0) {
		t.Fatalf("suspend: %v", b)
	}
	do("POST", u+"/suspend", "TRUST_SAFETY", nil, 409)
	var events int
	if err := g.db.Pool.QueryRow(ctx, `SELECT count(*) FROM identity.outbox_events WHERE event_type = 'identity.user.status_changed' AND payload ->> 'status' = 'SUSPENDED'`).Scan(&events); err != nil || events != 1 {
		t.Fatalf("outbox: %d %v", events, err)
	}
	if len(evicted) == 0 || evicted[len(evicted)-1] != user {
		t.Fatal("the cached profile is dropped")
	}
	do("POST", u+"/unsuspend", "TRUST_SAFETY", nil, 200)
	if b := do("POST", u+"/disable", "TRUST_SAFETY", nil, 403); b["error"] != "approval_required" {
		t.Fatalf("disable: %v", b)
	}
	hash, _ := opsauth.ParamsHash(map[string]any{"user_id": user.String()})
	h.Approved = func(c opsauth.Claim) bool {
		return c.Action == "identity.user.disable" && c.TargetRef == "user:"+user.String() && c.ParamsHash == hash
	}
	approval := func() opskittest.Header {
		return opskittest.Header{Name: opsauth.HeaderApprovalID, Value: uuid.NewString()}
	}
	if b := do("POST", u+"/disable", "TRUST_SAFETY", nil, 200, approval()); b["status"] != "DEACTIVATED" {
		t.Fatalf("disable: %v", b)
	}
	do("POST", u+"/unsuspend", "TRUST_SAFETY", nil, 409)

	// Cases.
	do("POST", "/ops/v1/cases", "SECURITY_AUDITOR", map[string]any{"subject": "nope", "kind": "ACCOUNT"}, 403)
	do("POST", "/ops/v1/cases", "SUPPORT", map[string]any{"subject": "bad kind", "kind": "X"}, 400)
	cs := do("POST", "/ops/v1/cases", "SUPPORT", map[string]any{"subject": "Cannot sign in", "kind": "ACCOUNT", "target_type": "user", "target_id": user.String(), "note": "called"}, 200)
	cp := "/ops/v1/cases/" + cs["id"].(string)
	if b := do("POST", cp+"/assign", "SUPPORT", map[string]any{"assignee_id": "me"}, 200); b["assignee_id"] != h.Staff.String() {
		t.Fatalf("assign: %v", b)
	}
	if b := do("POST", cp, "SUPPORT", map[string]any{"status": "RESOLVED", "note": "done"}, 200); b["closed_at"] == nil || len(b["notes"].([]any)) != 2 {
		t.Fatalf("resolve: %v", b)
	}
	if n := len(items(do("GET", "/ops/v1/cases", "SUPPORT", nil, 200))); n != 0 {
		t.Fatalf("the open queue: %d", n)
	}
	if n := len(items(do("GET", "/ops/v1/cases?status=all&assignee=me&target="+user.String(), "AI_OPS", nil, 200))); n != 1 {
		t.Fatalf("all cases: %d", n)
	}

	// AI switches.
	key := opskittest.Header{Name: opsauth.HeaderIdempotency, Value: "stop-lens-0001"}
	do("POST", "/ops/v1/ai/stop/lens", "PLATFORM_OPS", map[string]any{"value": false}, 403)
	do("POST", "/ops/v1/ai/stop/lens", "AI_OPS", map[string]any{"value": false}, 200, key)
	if b := do("POST", "/ops/v1/ai/stop/lens", "AI_OPS", map[string]any{"value": false}, 200, key); b["replayed"] != true {
		t.Fatalf("a repeat runs once: %v", b)
	}
	do("POST", "/ops/v1/ai/stop/nothing", "AI_OPS", map[string]any{"value": false}, 404)
	do("POST", "/ops/v1/ai/stop-all", "AI_OPS", map[string]any{"value": "no"}, 400)
	do("POST", "/ops/v1/ai/scopes/lens", "AI_OPS", map[string]any{"value": false, "scope_type": "community", "scope_id": uuid.NewString()}, 200)
	// The scoped permission never changes the platform-wide switch.
	do("POST", "/ops/v1/ai/scopes/lens", "AI_OPS", map[string]any{"value": false}, 400)
	do("POST", "/ops/v1/ai/budgets", "AI_OPS", map[string]any{"value": 5000, "scope_type": "community", "scope_id": uuid.NewString()}, 200)
	do("POST", "/ops/v1/ai/budgets", "AI_OPS", map[string]any{"value": -1}, 400)
	do("POST", "/ops/v1/ai/providers/meta", "AI_OPS", map[string]any{"value": false}, 200)
	if b := do("GET", "/ops/v1/ai/state", "AI_OPS", nil, 200); len(b["overrides"].([]any)) != 4 {
		t.Fatalf("state: %v", b)
	}

	// Configuration needs an approval for exactly this value.
	cfg := "/ops/v1/config/platform.registration.enabled"
	hash, _ = opsauth.ParamsHash(map[string]any{"key": "platform.registration.enabled", "value": false})
	h.Approved = func(c opsauth.Claim) bool {
		return c.TargetRef == "config:platform.registration.enabled" && c.ParamsHash == hash
	}
	do("POST", cfg, "PLATFORM_OPS", map[string]any{"value": false}, 403)
	do("POST", cfg, "PLATFORM_OPS", map[string]any{"value": true}, 409, approval())
	do("POST", cfg, "PLATFORM_OPS", map[string]any{"value": false}, 200, approval())
	flags := httpapi.NewOpsFlags(h.Kit)
	if !flags.Off(ctx, "platform.registration.enabled") || flags.Off(ctx, "platform.google_signin.enabled") {
		t.Fatal("identity obeys its flags")
	}
	// The AI permission cannot reach a platform key through the policy route.
	h.Approved = func(opsauth.Claim) bool { return true }
	do("POST", "/ops/v1/ai/policies/platform.registration.enabled", "AI_OPS", map[string]any{"value": true}, 400, approval())
	do("POST", "/ops/v1/ai/policies/ai.policy.routing", "AI_OPS", map[string]any{"value": "local_only"}, 200, approval())
	do("POST", "/ops/v1/ai/policies/ai.policy.routing", "AI_OPS", map[string]any{"value": nil}, 200, approval())

	// Audit: all of it for the auditor, its own domains for a domain role.
	all := items(do("GET", "/ops/v1/audit?limit=100", "SECURITY_AUDITOR", nil, 200))
	ai := items(do("GET", "/ops/v1/audit?limit=100", "AI_OPS", nil, 200))
	if len(ai) == 0 || len(ai) >= len(all) {
		t.Fatalf("audit scope: %d of %d", len(ai), len(all))
	}
	do("POST", "/ops/v1/audit/export", "SECURITY_AUDITOR", map[string]any{"service": "identity", "from": "2020-01-01T00:00:00Z", "to": "2099-01-01T00:00:00Z"}, 403)
	if l := items(do("POST", "/ops/v1/audit/export", "SECURITY_AUDITOR", map[string]any{"service": "identity", "from": "2020-01-01T00:00:00Z", "to": "2099-01-01T00:00:00Z"}, 200, approval())); len(l) < len(all) {
		t.Fatalf("export: %d", len(l))
	}

	// The control plane's approvals are executed by Identity only.
	for d, s := range map[string]string{"ai": "identity", "platform": "identity", "audit": "identity", "payment": "payment"} {
		if staff.ServiceOf(d) != s {
			t.Fatalf("%s runs in %s", d, staff.ServiceOf(d))
		}
	}
}
