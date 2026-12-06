package unit_test

import (
	"context"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"math/big"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/devcldkai229/glitch/services/identity/internal/adapters/outbound/googleoidc"
	"github.com/devcldkai229/glitch/services/identity/internal/application/oauthgoogle"
	"github.com/devcldkai229/glitch/services/identity/internal/ports"
	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"
)

type memOAuthStore struct {
	mu sync.Mutex
	m  map[string][]byte
}

func (s *memOAuthStore) Put(_ context.Context, kind, k string, v []byte, _ time.Duration) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.m == nil {
		s.m = map[string][]byte{}
	}
	s.m[kind+":"+k] = v
	return nil
}

func (s *memOAuthStore) Take(_ context.Context, kind, k string) ([]byte, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	v, ok := s.m[kind+":"+k]
	if !ok {
		return nil, ports.ErrOAuthNotFound
	}
	delete(s.m, kind+":"+k)
	return v, nil
}

type fakeGoogle struct {
	id        ports.GoogleIdentity
	lastNonce string
}

func (g *fakeGoogle) AuthCodeURL(state, nonce, challenge string) string {
	return "https://accounts.example/auth?state=" + state + "&nonce=" + nonce + "&cc=" + challenge
}

func (g *fakeGoogle) Exchange(_ context.Context, code, _, nonce string) (ports.GoogleIdentity, error) {
	g.lastNonce = nonce
	return g.id, nil
}

type fakeLinker struct{ id uuid.UUID }

func (f *fakeLinker) LinkGoogle(context.Context, ports.GoogleIdentity, time.Time) (uuid.UUID, error) {
	return f.id, nil
}

type fakeIssuer struct{ got uuid.UUID }

func (f *fakeIssuer) IssueSession(_ context.Context, id uuid.UUID, _ time.Time) (ports.AuthTokens, error) {
	f.got = id
	return ports.AuthTokens{AccessToken: "a", RefreshToken: "r", ExpiresIn: 900, TokenType: "Bearer"}, nil
}

func binding(proof string) string {
	s := sha256.Sum256([]byte(proof))
	return base64.RawURLEncoding.EncodeToString(s[:])
}

func TestGoogleFlowBindsCodeToBrowser(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	acct := uuid.Must(uuid.NewV7())
	issuer := &fakeIssuer{}
	g := &fakeGoogle{id: ports.GoogleIdentity{Subject: "g-1", Email: "ana@example.com", EmailVerified: true}}
	h := &oauthgoogle.Handler{Google: g, Store: &memOAuthStore{}, Accounts: &fakeLinker{id: acct}, Sessions: issuer, WebBaseURL: "http://localhost:3000"}

	if _, err := h.Start(ctx, "short"); err != oauthgoogle.ErrInvalidInput {
		t.Fatalf("bad binding: %v", err)
	}
	proof := "browser-cookie-value-0123456789"
	to, err := h.Start(ctx, binding(proof))
	if err != nil {
		t.Fatal(err)
	}
	u, _ := url.Parse(to)
	state := u.Query().Get("state")

	// Unknown state, Google error, and a replayed state all land on /login.
	if got := h.Callback(ctx, strings.Repeat("A", 43), "c", ""); !strings.HasSuffix(got, "/login?error=oauth_failed") {
		t.Fatalf("unknown state: %s", got)
	}
	done := h.Callback(ctx, state, "auth-code", "")
	if !strings.HasPrefix(done, "http://localhost:3000/api/auth/oauth/complete?code=") {
		t.Fatalf("callback: %s", done)
	}
	if g.lastNonce != u.Query().Get("nonce") {
		t.Fatal("nonce from Start must reach the token check")
	}
	if got := h.Callback(ctx, state, "auth-code", ""); !strings.Contains(got, "error=oauth_failed") {
		t.Fatalf("replayed state: %s", got)
	}

	cu, _ := url.Parse(done)
	code := cu.Query().Get("code")
	if _, err := h.Exchange(ctx, code, "another-browser"); err != oauthgoogle.ErrInvalidCode {
		t.Fatalf("wrong proof: %v", err)
	}
	// The failed attempt consumed the code: a stolen code cannot be retried.
	if _, err := h.Exchange(ctx, code, proof); err != oauthgoogle.ErrInvalidCode {
		t.Fatalf("code must be single-use: %v", err)
	}

	to, _ = h.Start(ctx, binding(proof))
	u, _ = url.Parse(to)
	done = h.Callback(ctx, u.Query().Get("state"), "auth-code", "")
	cu, _ = url.Parse(done)
	tok, err := h.Exchange(ctx, cu.Query().Get("code"), proof)
	if err != nil || tok.AccessToken == "" || issuer.got != acct {
		t.Fatalf("exchange: %+v %v", tok, err)
	}
}

func TestGoogleUnverifiedEmailRefused(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	g := &fakeGoogle{id: ports.GoogleIdentity{Subject: "g-2", Email: "x@example.com", EmailVerified: false}}
	h := &oauthgoogle.Handler{Google: g, Store: &memOAuthStore{}, Accounts: &fakeLinker{}, Sessions: &fakeIssuer{}, WebBaseURL: "http://w"}
	to, _ := h.Start(ctx, binding("p"))
	u, _ := url.Parse(to)
	if got := h.Callback(ctx, u.Query().Get("state"), "c", ""); !strings.Contains(got, "error=oauth_failed") {
		t.Fatalf("unverified email must fail: %s", got)
	}
}

func TestGoogleIDTokenVerification(t *testing.T) {
	t.Parallel()
	key, _ := rsa.GenerateKey(rand.Reader, 2048)
	jwks := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{"keys": []map[string]string{{
			"kid": "k1", "kty": "RSA",
			"n": base64.RawURLEncoding.EncodeToString(key.N.Bytes()),
			"e": base64.RawURLEncoding.EncodeToString(big.NewInt(int64(key.E)).Bytes()),
		}}})
	}))
	t.Cleanup(jwks.Close)
	c, err := googleoidc.New(googleoidc.Config{ClientID: "cid", ClientSecret: "s", RedirectURL: "http://localhost:8081/cb", JWKSURL: jwks.URL})
	if err != nil {
		t.Fatal(err)
	}
	mk := func(mod func(jwt.MapClaims), kid string) string {
		m := jwt.MapClaims{"iss": "https://accounts.google.com", "aud": "cid", "sub": "g-1", "email": "Ana@Example.com",
			"email_verified": true, "nonce": "n1", "exp": time.Now().Add(time.Hour).Unix(), "iat": time.Now().Unix()}
		mod(m)
		tk := jwt.NewWithClaims(jwt.SigningMethodRS256, m)
		tk.Header["kid"] = kid
		s, _ := tk.SignedString(key)
		return s
	}
	ctx := context.Background()
	id, err := c.Verify(ctx, mk(func(jwt.MapClaims) {}, "k1"), "n1")
	if err != nil || id.Subject != "g-1" || id.Email != "ana@example.com" || !id.EmailVerified {
		t.Fatalf("valid: %+v %v", id, err)
	}
	bad := map[string]string{
		"wrong aud":    mk(func(m jwt.MapClaims) { m["aud"] = "other" }, "k1"),
		"wrong iss":    mk(func(m jwt.MapClaims) { m["iss"] = "https://evil.example" }, "k1"),
		"expired":      mk(func(m jwt.MapClaims) { m["exp"] = time.Now().Add(-time.Hour).Unix() }, "k1"),
		"wrong nonce":  mk(func(m jwt.MapClaims) { m["nonce"] = "n2" }, "k1"),
		"no nonce":     mk(func(m jwt.MapClaims) { delete(m, "nonce") }, "k1"),
		"unknown kid":  mk(func(jwt.MapClaims) {}, "k9"),
		"not a token":  "abc.def.ghi",
		"empty string": "",
		"other azp":    mk(func(m jwt.MapClaims) { m["azp"] = "someone-else" }, "k1"),
	}
	for name, tok := range bad {
		if _, err := c.Verify(ctx, tok, "n1"); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
	if _, err := c.Verify(ctx, mk(func(m jwt.MapClaims) { m["azp"] = "cid" }, "k1"), "n1"); err != nil {
		t.Fatalf("own azp: %v", err)
	}

	// With a hosted domain, only signed hd claims of that domain pass.
	hd, err := googleoidc.New(googleoidc.Config{ClientID: "cid", ClientSecret: "s", RedirectURL: "http://localhost:8081/cb",
		JWKSURL: jwks.URL, HostedDomain: "glitch.example"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := hd.Verify(ctx, mk(func(m jwt.MapClaims) { m["hd"] = "glitch.example" }, "k1"), "n1"); err != nil {
		t.Fatalf("workspace account: %v", err)
	}
	for name, tok := range map[string]string{
		"no hd":    mk(func(jwt.MapClaims) {}, "k1"),
		"other hd": mk(func(m jwt.MapClaims) { m["hd"] = "evil.example" }, "k1"),
	} {
		if _, err := hd.Verify(ctx, tok, "n1"); err == nil {
			t.Errorf("%s: accepted with a hosted domain", name)
		}
	}
	if !strings.Contains(c.AuthCodeURL("s", "n", "cc"), "code_challenge_method=S256") {
		t.Fatal("PKCE S256 must be requested")
	}
}
