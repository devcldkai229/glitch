package opsauth_test

import (
	"context"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"math/big"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/devcldkai229/glitch/libs/go/platform/opsauth"
	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"
)

const issuer = "https://auth.glitch.local/ops"

var (
	keyOnce sync.Once
	testKey *rsa.PrivateKey
)

func key(t *testing.T) *rsa.PrivateKey {
	t.Helper()
	keyOnce.Do(func() {
		k, err := rsa.GenerateKey(rand.Reader, 2048)
		if err != nil {
			panic(err)
		}
		testKey = k
	})
	return testKey
}

var (
	now   = time.Unix(1_800_000_000, 0)
	staff = uuid.MustParse("01938000-0000-7000-8000-000000000001")
	sid   = uuid.MustParse("01938000-0000-7000-8000-0000000000aa")
)

func baseClaims() jwt.MapClaims {
	return jwt.MapClaims{
		"iss": issuer, "aud": opsauth.Audience, "client_id": opsauth.Audience, "token_use": opsauth.TokenUse,
		"sub": staff.String(), "sid": sid.String(), "roles": []string{"BILLING_OPS"}, "perm_ver": 1,
		"auth_time": now.Add(-time.Hour).Unix(), "mfa_at": now.Add(-time.Minute).Unix(), "amr": []string{"pwd", "otp"},
		"iat": now.Unix(), "nbf": now.Unix(), "exp": now.Add(5 * time.Minute).Unix(), "jti": "j1",
	}
}

func sign(t *testing.T, c jwt.MapClaims, mutate ...func(*jwt.Token)) string {
	t.Helper()
	tok := jwt.NewWithClaims(jwt.SigningMethodRS256, c)
	tok.Header["kid"] = "k1"
	for _, m := range mutate {
		m(tok)
	}
	s, err := tok.SignedString(key(t))
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func verifier(t *testing.T) *opsauth.Verifier {
	k := key(t)
	return &opsauth.Verifier{
		Issuer: issuer, Now: func() time.Time { return now },
		Keys: func(_ context.Context, kid string) (*rsa.PublicKey, error) {
			if kid != "k1" {
				return nil, opsauth.ErrInvalidToken
			}
			return &k.PublicKey, nil
		},
	}
}

func TestCatalogueIsFresh(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join("..", "..", "..", "..", "contracts", "ops", "permissions.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256([]byte(strings.ReplaceAll(string(raw), "\r\n", "\n")))
	if got := hex.EncodeToString(sum[:]); got != opsauth.SourceSHA256 {
		t.Fatalf("catalog_gen.go is stale: run `uv run --no-project --with pyyaml python tools/ops-perms-gen.py`")
	}
}

func TestCatalogueSeparationOfDuties(t *testing.T) {
	t.Parallel()
	for _, p := range opsauth.RolePermissions("PLATFORM_ADMIN") {
		d := strings.SplitN(p, ".", 2)[0]
		if d != "identity" && d != "governance" && d != "platform" && d != "audit" && d != "case" {
			t.Errorf("PLATFORM_ADMIN holds domain right %s", p)
		}
		if strings.HasPrefix(p, "identity.user.") && p != "identity.user.read" {
			t.Errorf("PLATFORM_ADMIN holds user action %s", p)
		}
	}
	for _, p := range opsauth.RolePermissions("SECURITY_AUDITOR") {
		perm := opsauth.MustLookup(p)
		if perm.Approve || perm.Tier == opsauth.T1 || perm.Tier == opsauth.T2 {
			t.Errorf("SECURITY_AUDITOR holds write or approve right %s", p)
		}
	}
	if !opsauth.Privileged("PLATFORM_ADMIN") || !opsauth.Privileged("SECURITY_AUDITOR") || opsauth.Privileged("SUPPORT") {
		t.Fatal("privileged roles")
	}
	if p := opsauth.MustLookup("payment.refund.manual_settle"); !p.NeedsApproval() || p.ApprovedBy != "payment.refund.approve" {
		t.Fatalf("manual settle: %+v", p)
	}
	if p := opsauth.MustLookup("governance.access.approve"); p.NeedsApproval() {
		t.Fatal("an approve permission does not itself need an approval")
	}
}

func TestVerifyValid(t *testing.T) {
	t.Parallel()
	c, err := verifier(t).Verify(context.Background(), "Bearer "+sign(t, baseClaims()))
	if err != nil {
		t.Fatal(err)
	}
	if c.StaffID != staff || c.SessionID != sid || c.PermVer != 1 || len(c.Roles) != 1 || c.MFAAt.Unix() != now.Add(-time.Minute).Unix() {
		t.Fatalf("claims %+v", c)
	}
}

func TestVerifyRejects(t *testing.T) {
	t.Parallel()
	edit := func(f func(jwt.MapClaims)) jwt.MapClaims { c := baseClaims(); f(c); return c }
	cases := map[string]string{
		"expired":          sign(t, edit(func(c jwt.MapClaims) { c["exp"] = now.Add(-time.Minute).Unix() })),
		"wrong issuer":     sign(t, edit(func(c jwt.MapClaims) { c["iss"] = "https://auth.glitch.local" })),
		"wrong audience":   sign(t, edit(func(c jwt.MapClaims) { c["aud"] = "glitch-web" })),
		"wrong client_id":  sign(t, edit(func(c jwt.MapClaims) { c["client_id"] = "glitch-web" })),
		"user token":       sign(t, edit(func(c jwt.MapClaims) { c["token_use"] = "access" })),
		"no sid":           sign(t, edit(func(c jwt.MapClaims) { delete(c, "sid") })),
		"unknown role":     sign(t, edit(func(c jwt.MapClaims) { c["roles"] = []string{"GOD"} })),
		"no perm_ver":      sign(t, edit(func(c jwt.MapClaims) { delete(c, "perm_ver") })),
		"no mfa_at":        sign(t, edit(func(c jwt.MapClaims) { delete(c, "mfa_at") })),
		"future iat":       sign(t, edit(func(c jwt.MapClaims) { c["iat"] = now.Add(time.Hour).Unix() })),
		"unknown kid":      sign(t, baseClaims(), func(tk *jwt.Token) { tk.Header["kid"] = "other" }),
		"no kid":           sign(t, baseClaims(), func(tk *jwt.Token) { delete(tk.Header, "kid") }),
		"garbage":          "not.a.jwt",
		"alg none":         noneToken(t),
		"hs256 public key": hsToken(t),
	}
	for name, tok := range cases {
		if _, err := verifier(t).Verify(context.Background(), "Bearer "+tok); !errors.Is(err, opsauth.ErrInvalidToken) {
			t.Errorf("%s: err = %v, want ErrInvalidToken", name, err)
		}
	}
	if _, err := verifier(t).Verify(context.Background(), ""); !errors.Is(err, opsauth.ErrMissingToken) {
		t.Errorf("missing: %v", err)
	}
}

func noneToken(t *testing.T) string {
	s, err := jwt.NewWithClaims(jwt.SigningMethodNone, baseClaims()).SignedString(jwt.UnsafeAllowNoneSignatureType)
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func hsToken(t *testing.T) string {
	tok := jwt.NewWithClaims(jwt.SigningMethodHS256, baseClaims())
	tok.Header["kid"] = "k1"
	s, err := tok.SignedString(key(t).PublicKey.N.Bytes())
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func TestVerifyKeySetDownIs503(t *testing.T) {
	t.Parallel()
	v := verifier(t)
	v.Keys = func(context.Context, string) (*rsa.PublicKey, error) { return nil, opsauth.ErrUnavailable }
	if _, err := v.Verify(context.Background(), sign(t, baseClaims())); !errors.Is(err, opsauth.ErrUnavailable) {
		t.Fatalf("err = %v", err)
	}
}

func jwksDoc(k *rsa.PublicKey, kid string) []byte {
	b, _ := json.Marshal(map[string]any{"keys": []map[string]string{{
		"kty": "RSA", "use": "sig", "alg": "RS256", "kid": kid,
		"n": base64.RawURLEncoding.EncodeToString(k.N.Bytes()),
		"e": base64.RawURLEncoding.EncodeToString(big.NewInt(int64(k.E)).Bytes()),
	}}})
	return b
}

func TestJWKSSendsInternalKeyAndLimitsRefresh(t *testing.T) {
	t.Parallel()
	var calls atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		if r.Header.Get("X-Glitch-Internal-Key") != "secret-key" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		_, _ = w.Write(jwksDoc(&key(t).PublicKey, "k1"))
	}))
	defer srv.Close()
	j := &opsauth.JWKS{URL: srv.URL, InternalKey: "secret-key"}
	if _, err := j.Key(context.Background(), "k1"); err != nil {
		t.Fatal(err)
	}
	for range 3 {
		if _, err := j.Key(context.Background(), "nope"); !errors.Is(err, opsauth.ErrInvalidToken) {
			t.Fatalf("unknown kid: %v", err)
		}
	}
	if calls.Load() != 1 {
		t.Fatalf("calls = %d, want 1 (unknown kid refresh is rate limited)", calls.Load())
	}
	bad := &opsauth.JWKS{URL: srv.URL, InternalKey: "wrong"}
	if _, err := bad.Key(context.Background(), "k1"); !errors.Is(err, opsauth.ErrUnavailable) {
		t.Fatalf("wrong key: %v", err)
	}
}

func TestJWKSFetchesOnceForConcurrentCallers(t *testing.T) {
	t.Parallel()
	var calls atomic.Int32
	release := make(chan struct{})
	doc := jwksDoc(&key(t).PublicKey, "k1")
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		calls.Add(1)
		<-release
		_, _ = w.Write(doc)
	}))
	defer srv.Close()
	j := &opsauth.JWKS{URL: srv.URL, InternalKey: "secret-key"}
	var wg sync.WaitGroup
	errs := make(chan error, 8)
	for range 8 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, err := j.Key(context.Background(), "k1")
			errs <- err
		}()
	}
	time.Sleep(50 * time.Millisecond)
	close(release)
	wg.Wait()
	close(errs)
	for err := range errs {
		if err != nil {
			t.Fatalf("key: %v", err)
		}
	}
	if calls.Load() != 1 {
		t.Fatalf("calls = %d, want 1", calls.Load())
	}
}

type fakeIntrospector struct {
	d     opsauth.Decision
	err   error
	calls atomic.Int32
}

func (f *fakeIntrospector) Introspect(_ context.Context, in opsauth.IntrospectRequest) (opsauth.Decision, error) {
	f.calls.Add(1)
	return f.d, f.err
}

func allowed() opsauth.Decision {
	return opsauth.Decision{Active: true, Allowed: true, StaffID: staff, Roles: []string{"BILLING_OPS"}, PolicyVersion: 1, MFAAt: now.Add(-time.Minute).Unix()}
}

func serve(t *testing.T, g *opsauth.Guard, perm string, tok string, hdr map[string]string) (*httptest.ResponseRecorder, *opsauth.Principal) {
	t.Helper()
	var got *opsauth.Principal
	next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		p, _ := opsauth.PrincipalFrom(r.Context())
		got = &p
		w.WriteHeader(http.StatusOK)
	})
	var h http.Handler
	if opsauth.MustLookup(perm).NeedsApproval() {
		h = g.RequireApproved(perm, func(r *http.Request, _ opsauth.Principal) (opsauth.Claim, error) {
			return opsauth.Claim{TargetRef: "refund:x", ParamsHash: "h", Service: "forged", RequesterID: uuid.New()}, nil
		}, next)
	} else {
		h = g.Require(perm, next)
	}
	req := httptest.NewRequest(http.MethodPost, "/ops/v1/refunds/x/retry", nil)
	if tok != "" {
		req.Header.Set("Authorization", "Bearer "+tok)
	}
	for k, v := range hdr {
		req.Header.Set(k, v)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec, got
}

func errCode(rec *httptest.ResponseRecorder) string {
	var b map[string]any
	_ = json.Unmarshal(rec.Body.Bytes(), &b)
	s, _ := b["error"].(string)
	return s
}

func guard(t *testing.T, in opsauth.Introspector) (*opsauth.Guard, *[]opsauth.Denial) {
	var denials []opsauth.Denial
	var mu sync.Mutex
	return &opsauth.Guard{
		Service: "test", Verifier: verifier(t), Introspect: in, Now: func() time.Time { return now },
		OnDeny: func(_ context.Context, d opsauth.Denial) { mu.Lock(); denials = append(denials, d); mu.Unlock() },
	}, &denials
}

var writeHeaders = map[string]string{opsauth.HeaderReason: "PROVIDER_FAILURE", opsauth.HeaderIdempotency: "retry-0001"}

func TestGuardAllowsWithIntrospection(t *testing.T) {
	t.Parallel()
	in := &fakeIntrospector{d: allowed()}
	g, _ := guard(t, in)
	h := map[string]string{opsauth.HeaderNote: "PSP%20back%20up", opsauth.HeaderCaseID: uuid.NewString()}
	for k, v := range writeHeaders {
		h[k] = v
	}
	rec, p := serve(t, g, "payment.refund.retry", sign(t, baseClaims()), h)
	if rec.Code != http.StatusOK || p == nil {
		t.Fatalf("status %d %s", rec.Code, rec.Body)
	}
	if p.Claims.StaffID != staff || p.ReasonCode != "PROVIDER_FAILURE" || p.ReasonNote != "PSP back up" || p.CaseID == nil || p.Decision == nil || in.calls.Load() != 1 {
		t.Fatalf("principal %+v", p)
	}
}

func TestGuardReadSkipsIntrospection(t *testing.T) {
	t.Parallel()
	in := &fakeIntrospector{err: opsauth.ErrUnavailable}
	g, _ := guard(t, in)
	rec, p := serve(t, g, "payment.intent.read", sign(t, baseClaims()), nil)
	if rec.Code != http.StatusOK || p.Decision != nil || in.calls.Load() != 0 {
		t.Fatalf("status %d calls %d", rec.Code, in.calls.Load())
	}
}

func TestGuardRefusals(t *testing.T) {
	t.Parallel()
	staleMFA := baseClaims()
	staleMFA["mfa_at"] = now.Add(-10 * time.Minute).Unix()
	userTok := baseClaims()
	userTok["token_use"] = "access"
	futurePolicy := baseClaims()
	futurePolicy["perm_ver"] = opsauth.PolicyVersion + 1
	support := baseClaims()
	support["roles"] = []string{"SUPPORT"}

	inactive := allowed()
	inactive.Active, inactive.Allowed, inactive.DeniedReason = false, false, opsauth.DeniedSessionInactive
	revokedRole := allowed()
	revokedRole.Allowed, revokedRole.DeniedReason = false, opsauth.DeniedPermission
	oldMFA := allowed()
	oldMFA.MFAAt = now.Add(-6 * time.Minute).Unix()
	otherStaff := allowed()
	otherStaff.StaffID = uuid.New()

	cases := []struct {
		name    string
		perm    string
		tok     string
		hdr     map[string]string
		in      opsauth.Introspector
		status  int
		code    string
		audited bool
	}{
		{"no token", "payment.refund.retry", "", writeHeaders, &fakeIntrospector{d: allowed()}, 401, "unauthorized", false},
		{"user token", "payment.refund.retry", sign(t, userTok), writeHeaders, &fakeIntrospector{d: allowed()}, 401, "unauthorized", false},
		{"role lacks permission", "payment.refund.retry", sign(t, support), writeHeaders, &fakeIntrospector{d: allowed()}, 403, opsauth.DeniedPermission, true},
		{"newer policy", "payment.refund.retry", sign(t, futurePolicy), writeHeaders, &fakeIntrospector{d: allowed()}, 503, opsauth.DeniedPolicyOutdated, true},
		{"identity down", "payment.refund.retry", sign(t, baseClaims()), writeHeaders, &fakeIntrospector{err: opsauth.ErrUnavailable}, 503, "authority_unavailable", false},
		{"session revoked", "payment.refund.retry", sign(t, baseClaims()), writeHeaders, &fakeIntrospector{d: inactive}, 401, opsauth.DeniedSessionInactive, true},
		{"role removed since token", "payment.refund.retry", sign(t, baseClaims()), writeHeaders, &fakeIntrospector{d: revokedRole}, 403, opsauth.DeniedPermission, true},
		{"introspection for another staff", "payment.refund.retry", sign(t, baseClaims()), writeHeaders, &fakeIntrospector{d: otherStaff}, 403, opsauth.DeniedPermission, true},
		{"stale mfa", "payment.refund.retry", sign(t, staleMFA), writeHeaders, &fakeIntrospector{d: oldMFA}, 403, opsauth.DeniedStepUp, true},
		{"no reason", "payment.refund.retry", sign(t, baseClaims()), map[string]string{opsauth.HeaderIdempotency: "retry-0001"}, &fakeIntrospector{d: allowed()}, 400, opsauth.DeniedReasonMissing, true},
		{"unknown reason", "payment.refund.retry", sign(t, baseClaims()), map[string]string{opsauth.HeaderReason: "BECAUSE", opsauth.HeaderIdempotency: "retry-0001"}, &fakeIntrospector{d: allowed()}, 400, opsauth.DeniedReasonMissing, true},
		{"no idempotency key", "payment.refund.retry", sign(t, baseClaims()), map[string]string{opsauth.HeaderReason: "INCIDENT"}, &fakeIntrospector{d: allowed()}, 400, opsauth.DeniedIdempotencyKey, true},
		{"t3 without approval", "payment.refund.manual_settle", sign(t, baseClaims()), writeHeaders, &fakeIntrospector{d: allowed()}, 403, opsauth.DeniedApprovalRequired, true},
		{"bad case id", "payment.refund.retry", sign(t, baseClaims()), map[string]string{opsauth.HeaderReason: "INCIDENT", opsauth.HeaderIdempotency: "retry-0001", opsauth.HeaderCaseID: "x"}, &fakeIntrospector{d: allowed()}, 400, opsauth.DeniedInvalidHeader, true},
		{"long note", "payment.refund.retry", sign(t, baseClaims()), map[string]string{opsauth.HeaderReason: "INCIDENT", opsauth.HeaderIdempotency: "retry-0001", opsauth.HeaderNote: strings.Repeat("a", 501)}, &fakeIntrospector{d: allowed()}, 400, opsauth.DeniedInvalidHeader, true},
	}
	for _, c := range cases {
		g, denials := guard(t, c.in)
		rec, p := serve(t, g, c.perm, c.tok, c.hdr)
		if rec.Code != c.status || errCode(rec) != c.code || p != nil {
			t.Errorf("%s: status %d code %q, want %d %q", c.name, rec.Code, errCode(rec), c.status, c.code)
		}
		if (len(*denials) == 1) != c.audited {
			t.Errorf("%s: denials %d, audited want %v", c.name, len(*denials), c.audited)
		}
		if c.audited && len(*denials) == 1 && (*denials)[0].Claims.StaffID != staff {
			t.Errorf("%s: denial actor", c.name)
		}
	}
}

type fakeApprovals struct {
	ok  bool
	err error
	got opsauth.Claim
	id  uuid.UUID
}

func (f *fakeApprovals) Claim(_ context.Context, id uuid.UUID, c opsauth.Claim) (opsauth.Claimed, error) {
	f.got, f.id = c, id
	if f.err != nil {
		return opsauth.Claimed{}, f.err
	}
	if !f.ok {
		return opsauth.Claimed{}, opsauth.ErrApprovalInvalid
	}
	return opsauth.Claimed{ID: id, ApproverID: uuid.New()}, nil
}

func (f *fakeApprovals) Complete(context.Context, uuid.UUID, bool, uuid.UUID) error { return nil }

func TestGuardApprovalTemplate(t *testing.T) {
	t.Parallel()
	g, _ := guard(t, &fakeIntrospector{d: allowed()})
	g.Approvals = &fakeApprovals{ok: true}
	rec, _ := serve(t, g, "payment.refund.manual_settle", sign(t, baseClaims()), writeHeaders)
	var b struct {
		Template map[string]string `json:"approval_template"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &b)
	if b.Template["action"] != "payment.refund.manual_settle" || b.Template["approved_by"] != "payment.refund.approve" {
		t.Fatalf("template %s", rec.Body)
	}
}

func TestGuardClaimsTheApprovalBeforeTheHandler(t *testing.T) {
	t.Parallel()
	approvalID := uuid.New()
	h := map[string]string{opsauth.HeaderApprovalID: approvalID.String()}
	for k, v := range writeHeaders {
		h[k] = v
	}

	// A well-formed id that does not claim never reaches the handler.
	g, denials := guard(t, &fakeIntrospector{d: allowed()})
	g.Approvals = &fakeApprovals{ok: false}
	if rec, p := serve(t, g, "payment.refund.manual_settle", sign(t, baseClaims()), h); rec.Code != 409 || p != nil || len(*denials) != 1 {
		t.Fatalf("unclaimed approval: %d %v %d", rec.Code, p, len(*denials))
	}

	// No approvals client: fail closed.
	g, _ = guard(t, &fakeIntrospector{d: allowed()})
	if rec, p := serve(t, g, "payment.refund.manual_settle", sign(t, baseClaims()), h); rec.Code != 503 || p != nil {
		t.Fatalf("no approvals client: %d", rec.Code)
	}

	// Approvals down: fail closed.
	g, _ = guard(t, &fakeIntrospector{d: allowed()})
	g.Approvals = &fakeApprovals{err: opsauth.ErrUnavailable}
	if rec, p := serve(t, g, "payment.refund.manual_settle", sign(t, baseClaims()), h); rec.Code != 503 || p != nil {
		t.Fatalf("approvals down: %d", rec.Code)
	}

	// Claimed: the guard, not the route, names service, action and requester.
	g, _ = guard(t, &fakeIntrospector{d: allowed()})
	fa := &fakeApprovals{ok: true}
	g.Approvals = fa
	rec, p := serve(t, g, "payment.refund.manual_settle", sign(t, baseClaims()), h)
	if rec.Code != 200 || p == nil || p.Approval == nil || p.Approval.ID != approvalID {
		t.Fatalf("claimed: %d %+v", rec.Code, p)
	}
	if fa.id != approvalID || fa.got.Service != "test" || fa.got.Action != "payment.refund.manual_settle" || fa.got.RequesterID != staff || fa.got.TargetRef != "refund:x" {
		t.Fatalf("claim %+v", fa.got)
	}
}

func TestGuardRequireRefusesApprovalPermissions(t *testing.T) {
	t.Parallel()
	defer func() {
		if recover() == nil {
			t.Fatal("want panic")
		}
	}()
	(&opsauth.Guard{}).Require("payment.refund.manual_settle", http.NotFoundHandler())
}

func TestGuardUnknownPermissionPanics(t *testing.T) {
	t.Parallel()
	defer func() {
		if recover() == nil {
			t.Fatal("want panic")
		}
	}()
	(&opsauth.Guard{}).Require("payment.refund.typo", http.NotFoundHandler())
}

func TestCachedIntrospector(t *testing.T) {
	t.Parallel()
	clock := now
	in := &fakeIntrospector{d: allowed()}
	c := &opsauth.CachedIntrospector{Inner: in, TTL: time.Minute, Now: func() time.Time { return clock }}
	req := opsauth.IntrospectRequest{SessionID: sid, StaffID: staff, Permission: "payment.refund.retry"}
	for range 3 {
		if _, err := c.Introspect(context.Background(), req); err != nil {
			t.Fatal(err)
		}
	}
	if in.calls.Load() != 1 {
		t.Fatalf("calls %d", in.calls.Load())
	}
	clock = clock.Add(10 * time.Second) // TTL is capped at 10s
	_, _ = c.Introspect(context.Background(), req)
	if in.calls.Load() != 2 {
		t.Fatalf("calls %d after 10s", in.calls.Load())
	}
	in.err = opsauth.ErrUnavailable
	clock = clock.Add(11 * time.Second)
	if _, err := c.Introspect(context.Background(), req); !errors.Is(err, opsauth.ErrUnavailable) {
		t.Fatal("errors pass through")
	}
}

func TestHTTPIntrospector(t *testing.T) {
	t.Parallel()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("X-Glitch-Internal-Key") != "k" || r.URL.Path != "/internal/v1/ops/introspect" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		var in opsauth.IntrospectRequest
		_ = json.NewDecoder(r.Body).Decode(&in)
		d := allowed()
		d.Allowed = in.Permission == "payment.refund.retry"
		_ = json.NewEncoder(w).Encode(d)
	}))
	defer srv.Close()
	h := &opsauth.HTTPIntrospector{URL: srv.URL + "/internal/v1/ops/introspect", InternalKey: "k"}
	d, err := h.Introspect(context.Background(), opsauth.IntrospectRequest{SessionID: sid, StaffID: staff, Permission: "payment.refund.retry"})
	if err != nil || !d.Allowed {
		t.Fatalf("%v %+v", err, d)
	}
	h.InternalKey = "wrong"
	if _, err := h.Introspect(context.Background(), opsauth.IntrospectRequest{}); !errors.Is(err, opsauth.ErrUnavailable) {
		t.Fatalf("err %v", err)
	}
}

func TestParamsHashIsCanonical(t *testing.T) {
	t.Parallel()
	a, _ := opsauth.ParamsHash(map[string]any{"refund_id": "r1", "bank_reference": "VCB-1"})
	b, _ := opsauth.ParamsHash(struct {
		BankReference string `json:"bank_reference"`
		RefundID      string `json:"refund_id"`
	}{"VCB-1", "r1"})
	c, _ := opsauth.ParamsHash(map[string]any{"refund_id": "r1", "bank_reference": "VCB-2"})
	if a != b || a == c || len(a) != 64 {
		t.Fatalf("%s %s %s", a, b, c)
	}
	big1, _ := opsauth.ParamsHash(map[string]any{"amount": json.Number("12345678901234567890")})
	big2, _ := opsauth.ParamsHash(map[string]any{"amount": json.Number("12345678901234567891")})
	if big1 == big2 {
		t.Fatal("large integers must not lose precision")
	}
}

func TestGuardDynamic(t *testing.T) {
	t.Parallel()
	run := func(g *opsauth.Guard, res opsauth.Resolver, hdr map[string]string) (*httptest.ResponseRecorder, bool) {
		ran := false
		h := g.RequireDynamic(res, http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { ran = true }))
		req := httptest.NewRequest(http.MethodPost, "/ops/v1/approvals", nil)
		req.Header.Set("Authorization", "Bearer "+sign(t, baseClaims()))
		for k, v := range hdr {
			req.Header.Set(k, v)
		}
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		return rec, ran
	}
	choose := func(id string, c opsauth.Checks) opsauth.Resolver {
		return func(*http.Request, opsauth.Claims) (string, opsauth.Checks, error) { return id, c, nil }
	}
	strict := opsauth.Checks{Introspect: true, StepUp: true, Reason: true}

	for name, tc := range map[string]struct {
		res     opsauth.Resolver
		hdr     map[string]string
		in      opsauth.Decision
		status  int
		code    string
		denials int
	}{
		"allowed":            {choose("payment.refund.manual_settle", strict), writeHeaders, allowed(), 200, "", 0},
		"permission missing": {choose("identity.staff.manage", strict), writeHeaders, allowed(), 403, opsauth.DeniedPermission, 1},
		"reason missing":     {choose("payment.refund.manual_settle", strict), nil, allowed(), 400, opsauth.DeniedReasonMissing, 1},
		"stale mfa": {choose("payment.refund.manual_settle", strict), writeHeaders,
			func() opsauth.Decision { d := allowed(); d.MFAAt = now.Add(-time.Hour).Unix(); return d }(), 403, opsauth.DeniedStepUp, 1},
		"session ended": {choose("payment.refund.manual_settle", strict), writeHeaders,
			opsauth.Decision{StaffID: staff, PolicyVersion: 1, DeniedReason: opsauth.DeniedSessionInactive}, 401, opsauth.DeniedSessionInactive, 1},
		"resolver refuses": {func(*http.Request, opsauth.Claims) (string, opsauth.Checks, error) {
			return "", opsauth.Checks{}, &opsauth.RequestError{Status: 404, Code: "not_found"}
		}, writeHeaders, allowed(), 404, "not_found", 1},
		"resolver down": {func(*http.Request, opsauth.Claims) (string, opsauth.Checks, error) {
			return "", opsauth.Checks{}, errors.New("db down")
		}, writeHeaders, allowed(), 503, "authority_unavailable", 0},
		"unknown permission": {choose("no.such.permission", strict), writeHeaders, allowed(), 503, "authority_unavailable", 0},
	} {
		g, denials := guard(t, &fakeIntrospector{d: tc.in})
		rec, ran := run(g, tc.res, tc.hdr)
		if rec.Code != tc.status || errCode(rec) != tc.code || len(*denials) != tc.denials || ran != (tc.status == 200) {
			t.Errorf("%s: %d %q denials=%d ran=%v", name, rec.Code, errCode(rec), len(*denials), ran)
		}
	}
}
