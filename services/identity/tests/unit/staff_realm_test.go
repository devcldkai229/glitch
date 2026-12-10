package unit_test

import (
	"bytes"
	"crypto/rand"
	"encoding/base64"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	httpapi "github.com/devcldkai229/glitch/services/identity/internal/adapters/inbound/http"
	"github.com/devcldkai229/glitch/services/identity/internal/application/stafflogin"
	"github.com/devcldkai229/glitch/services/identity/internal/domain/staff"
	"github.com/devcldkai229/glitch/services/identity/internal/platform/secretbox"
	"github.com/devcldkai229/glitch/services/identity/internal/platform/totp"
)

// RFC 6238 appendix B, SHA-1 secret, last 6 of the 8-digit values.
func TestTOTPRFC6238Vectors(t *testing.T) {
	t.Parallel()
	secret := []byte("12345678901234567890")
	for unix, want := range map[int64]string{
		59: "287082", 1111111109: "081804", 1111111111: "050471",
		1234567890: "005924", 2000000000: "279037", 20000000000: "353130",
	} {
		if got := totp.Code(secret, totp.StepAt(time.Unix(unix, 0))); got != want {
			t.Errorf("t=%d: %s, want %s", unix, got, want)
		}
	}
}

func TestTOTPVerifySkewAndReplay(t *testing.T) {
	t.Parallel()
	secret, _ := totp.NewSecret()
	now := time.Unix(1_800_000_000, 0)
	cur := totp.StepAt(now)
	for _, d := range []int64{-1, 0, 1} {
		if step, ok := totp.Verify(secret, totp.Code(secret, cur+d), now, nil); !ok || step != cur+d {
			t.Errorf("drift %d refused", d)
		}
	}
	for _, d := range []int64{-2, 2} {
		if _, ok := totp.Verify(secret, totp.Code(secret, cur+d), now, nil); ok {
			t.Errorf("drift %d accepted", d)
		}
	}
	last := cur
	if _, ok := totp.Verify(secret, totp.Code(secret, cur), now, &last); ok {
		t.Error("replayed step accepted")
	}
	prev := cur - 1
	if _, ok := totp.Verify(secret, totp.Code(secret, cur-1), now, &prev); ok {
		t.Error("older step accepted after a newer one")
	}
	for _, bad := range []string{"", "12345", "1234567", "12a456"} {
		if _, ok := totp.Verify(secret, bad, now, nil); ok {
			t.Errorf("%q accepted", bad)
		}
	}
	if !strings.Contains(totp.URI("GLITCH Ops", "a@ops.example", secret), "period=30") {
		t.Error("uri")
	}
}

func TestSecretboxBindsRowAndKey(t *testing.T) {
	t.Parallel()
	k1, k2 := make([]byte, 32), make([]byte, 32)
	_, _ = rand.Read(k1)
	_, _ = rand.Read(k2)
	b1, _ := secretbox.New(k1)
	b2, _ := secretbox.New(k2)
	sealed, err := b1.Seal([]byte("seed"), staff.FactorAAD("f1"))
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(sealed, []byte("seed")) {
		t.Fatal("plaintext visible")
	}
	if got, err := b1.Open(sealed, staff.FactorAAD("f1")); err != nil || string(got) != "seed" {
		t.Fatalf("open: %v", err)
	}
	if _, err := b1.Open(sealed, staff.FactorAAD("f2")); err == nil {
		t.Fatal("opened with another row's binding")
	}
	if _, err := b2.Open(sealed, staff.FactorAAD("f1")); err == nil {
		t.Fatal("opened with another key")
	}
	dir := t.TempDir()
	p := filepath.Join(dir, "k.b64")
	_ = os.WriteFile(p, []byte(base64.StdEncoding.EncodeToString(k1)+"\n"), 0o600)
	fb, err := secretbox.FromFile(p)
	if err != nil {
		t.Fatal(err)
	}
	if got, err := fb.Open(sealed, staff.FactorAAD("f1")); err != nil || string(got) != "seed" {
		t.Fatal("key file")
	}
	_ = os.WriteFile(p, []byte("too-short"), 0o600)
	if _, err := secretbox.FromFile(p); err == nil {
		t.Fatal("short key accepted")
	}
}

func TestStaffSecretsHelpers(t *testing.T) {
	t.Parallel()
	codes, _ := staff.NewRecoveryCodes(10)
	seen := map[string]bool{}
	for _, c := range codes {
		if len(c) != 11 || c[5] != '-' || seen[c] {
			t.Fatalf("code %q", c)
		}
		seen[c] = true
		if !bytes.Equal(staff.RecoveryCodeMessage("s1", c), staff.RecoveryCodeMessage("s1", strings.ToLower(strings.ReplaceAll(c, "-", " ")))) {
			t.Fatal("normalization")
		}
	}
	// Recovery codes are MACed under the MFA key and bound to the staff member.
	k1, k2 := bytes.Repeat([]byte{1}, 32), bytes.Repeat([]byte{2}, 32)
	b1, _ := secretbox.New(k1)
	b2, _ := secretbox.New(k2)
	m := staff.RecoveryCodeMessage("s1", codes[0])
	if bytes.Equal(b1.MAC(m), b1.MAC(staff.RecoveryCodeMessage("s2", codes[0]))) {
		t.Fatal("the same code of two staff members must not share a hash")
	}
	if bytes.Equal(b1.MAC(m), b2.MAC(m)) || len(b1.MAC(m)) != 32 || !bytes.Equal(b1.MAC(m), b1.MAC(m)) {
		t.Fatal("MAC must depend on the key, be 32 bytes and be stable")
	}
	if bytes.Equal(staff.HashOpaque("session", "x"), staff.HashOpaque("MFA_LOGIN", "x")) {
		t.Fatal("handle hashes must differ per purpose")
	}
	if staff.MaskEmail("ana@ops.example") != "a***@ops.example" {
		t.Fatal("mask")
	}
	now := time.Unix(1_800_000_000, 0)
	s := staff.Session{LastSeenAt: now.Add(-29 * time.Minute), ExpiresAt: now.Add(time.Hour)}
	if !s.Active(now) {
		t.Fatal("active")
	}
	s.LastSeenAt = now.Add(-31 * time.Minute)
	if s.Active(now) {
		t.Fatal("idle")
	}
}

func TestOpsRoutesGating(t *testing.T) {
	t.Parallel()
	// Not configured: every ops route answers 503.
	off := httpapi.NewMux(httpapi.Deps{InternalKey: "internal-key-0123456789abcdef0123"})
	for _, p := range []string{"/ops/auth/login", "/ops/auth/token", "/internal/v1/ops/introspect"} {
		rec := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodPost, p, strings.NewReader(`{}`))
		req.Header.Set("Content-Type", "application/json")
		off.ServeHTTP(rec, req)
		if rec.Code != http.StatusServiceUnavailable || !strings.Contains(rec.Body.String(), "ops_disabled") {
			t.Errorf("%s disabled: %d %s", p, rec.Code, rec.Body)
		}
	}
	// Configured: /ops/auth/* needs the ops BFF key, never the internal key.
	const bffKey = "ops-bff-key-0123456789abcdef01234"
	on := httpapi.NewMux(httpapi.Deps{InternalKey: "internal-key-0123456789abcdef0123", Ops: httpapi.OpsDeps{
		BFFKey: bffKey, Login: &stafflogin.Service{},
	}})
	cases := []struct {
		key, ctype string
		want       int
	}{
		{"", "application/json", http.StatusUnauthorized},
		{"internal-key-0123456789abcdef0123", "application/json", http.StatusUnauthorized},
		{bffKey, "text/plain", http.StatusUnsupportedMediaType},
		{bffKey, "application/json", http.StatusBadRequest}, // reaches the handler: unknown field
	}
	for _, c := range cases {
		rec := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodPost, "/ops/auth/login", strings.NewReader(`{"user":"x"}`))
		req.Header.Set("Content-Type", c.ctype)
		if c.key != "" {
			req.Header.Set("X-Glitch-Internal-Key", c.key)
		}
		on.ServeHTTP(rec, req)
		if rec.Code != c.want {
			t.Errorf("key=%q ctype=%s: %d, want %d", c.key, c.ctype, rec.Code, c.want)
		}
	}
}
