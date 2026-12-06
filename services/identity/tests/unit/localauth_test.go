package unit_test

import (
	"context"
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"encoding/json"
	"encoding/pem"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/devcldkai229/glitch/services/identity/internal/adapters/outbound/localauth"
	"github.com/devcldkai229/glitch/services/identity/internal/auth"
	"github.com/golang-jwt/jwt/v5"
)

const (
	testIssuer = "https://auth.glitch.local"
	testClient = "glitch-web"
)

// writeKey generates an RSA key at runtime (no key material in the repo).
func writeKey(t *testing.T, bits int) (string, *rsa.PrivateKey) {
	t.Helper()
	k, err := rsa.GenerateKey(rand.Reader, bits)
	if err != nil {
		t.Fatal(err)
	}
	der, err := x509.MarshalPKCS8PrivateKey(k)
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "signer")
	if err := os.WriteFile(path, pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: der}), 0o600); err != nil {
		t.Fatal(err)
	}
	return path, k
}

func newSigner(t *testing.T, ttl time.Duration) (*localauth.Signer, *rsa.PrivateKey) {
	t.Helper()
	path, k := writeKey(t, 2048)
	s, err := localauth.NewSigner(localauth.SignerConfig{Issuer: testIssuer, ClientID: testClient, AccessTTL: ttl, KeyFile: path})
	if err != nil {
		t.Fatal(err)
	}
	return s, k
}

func TestPasswordHashRoundTrip(t *testing.T) {
	t.Parallel()
	h, err := localauth.NewHasher(2)
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	enc, err := h.Hash(ctx, "Correct-Horse-9")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(enc, "$argon2id$v=19$m=19456,t=2,p=1$") {
		t.Fatalf("unexpected encoding %q", enc)
	}
	if ok, err := h.Verify(ctx, "Correct-Horse-9", enc); err != nil || !ok {
		t.Fatalf("right password: ok=%v err=%v", ok, err)
	}
	if ok, _ := h.Verify(ctx, "correct-horse-9", enc); ok {
		t.Fatal("wrong password accepted")
	}
	again, _ := h.Hash(ctx, "Correct-Horse-9")
	if again == enc {
		t.Fatal("salt must differ per hash")
	}
}

func TestPasswordHashRejectsTamperedParameters(t *testing.T) {
	t.Parallel()
	h, _ := localauth.NewHasher(1)
	for _, bad := range []string{
		"",
		"$2a$10$abcdefghijklmnopqrstuv", // bcrypt
		"$argon2id$v=19$m=999999999,t=2,p=1$c2FsdA$a2V5", // memory bomb
		"$argon2id$v=19$m=19456,t=99,p=1$c2FsdA$a2V5",    // too many passes
		"$argon2id$v=16$m=19456,t=2,p=1$c2FsdA$a2V5",     // old version
		"$argon2i$v=19$m=19456,t=2,p=1$c2FsdA$a2V5",      // wrong variant
		"$argon2id$v=19$m=19456,t=2,p=1$***$a2V5",        // bad salt
	} {
		if ok, err := h.Verify(context.Background(), "x", bad); ok || !errors.Is(err, localauth.ErrBadHash) {
			t.Fatalf("%q: ok=%v err=%v", bad, ok, err)
		}
	}
}

func TestSignerRejectsShortKey(t *testing.T) {
	t.Parallel()
	path, _ := writeKey(t, 1024)
	if _, err := localauth.NewSigner(localauth.SignerConfig{Issuer: testIssuer, ClientID: testClient, KeyFile: path}); err == nil {
		t.Fatal("1024-bit key must be refused")
	}
	if _, err := localauth.NewSigner(localauth.SignerConfig{Issuer: testIssuer, ClientID: testClient, KeyFile: ""}); err == nil {
		t.Fatal("missing key file must be refused")
	}
}

func TestIssuedTokenVerifies(t *testing.T) {
	t.Parallel()
	s, _ := newSigner(t, 15*time.Minute)
	authAt := time.Now().Add(-time.Hour).Truncate(time.Second)
	tok, err := s.Sign("0190f3c2-0000-7000-8000-000000000001", "0190f3c2-0000-7000-8000-0000000000aa", authAt, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	v := &auth.KeySetVerifier{Issuer: testIssuer, ClientID: testClient, Key: s.PublicKey}
	c, err := v.Verify(context.Background(), "Bearer "+tok)
	if err != nil {
		t.Fatal(err)
	}
	if c.Subject != "0190f3c2-0000-7000-8000-000000000001" || c.Issuer != testIssuer || c.ClientID != testClient || c.TokenUse != "access" || c.SessionID != "0190f3c2-0000-7000-8000-0000000000aa" {
		t.Fatalf("claims %+v", c)
	}
	// The same token passes the JWKS-based verifier every other service uses.
	var doc struct {
		Keys []struct{ Kid, Kty, Alg, Use, N, E string } `json:"keys"`
	}
	if err := json.Unmarshal(s.JWKS(), &doc); err != nil || len(doc.Keys) != 1 {
		t.Fatalf("jwks %s err=%v", s.JWKS(), err)
	}
	k := doc.Keys[0]
	if k.Kty != "RSA" || k.Alg != "RS256" || k.Use != "sig" || k.Kid == "" || k.N == "" || k.E == "" {
		t.Fatalf("jwk %+v", k)
	}
}

func TestVerifierNegativeCases(t *testing.T) {
	t.Parallel()
	s, priv := newSigner(t, 15*time.Minute)
	kid := localauth.KeyID(&priv.PublicKey)
	sign := func(m jwt.MapClaims, method jwt.SigningMethod, key any, kid string) string {
		tok := jwt.NewWithClaims(method, m)
		if kid != "" {
			tok.Header["kid"] = kid
		}
		out, err := tok.SignedString(key)
		if err != nil {
			t.Fatal(err)
		}
		return out
	}
	base := func() jwt.MapClaims {
		now := time.Now()
		return jwt.MapClaims{
			"iss": testIssuer, "sub": "u1", "token_use": "access", "client_id": testClient,
			"auth_time": now.Unix(), "iat": now.Unix(), "exp": now.Add(time.Minute).Unix(),
		}
	}
	other, _ := rsa.GenerateKey(rand.Reader, 2048)
	expired, _ := localauth.NewSigner(localauth.SignerConfig{Issuer: testIssuer, ClientID: testClient, AccessTTL: time.Minute, KeyFile: mustKeyFile(t, priv)})
	expiredTok, _ := expired.Sign("u1", "", time.Now().Add(-2*time.Hour), time.Now().Add(-time.Hour))

	cases := map[string]string{
		"expired":        expiredTok,
		"wrong issuer":   sign(with(base(), "iss", "https://evil.example"), jwt.SigningMethodRS256, priv, kid),
		"wrong client":   sign(with(base(), "client_id", "other"), jwt.SigningMethodRS256, priv, kid),
		"id token":       sign(with(base(), "token_use", "id"), jwt.SigningMethodRS256, priv, kid),
		"no exp":         sign(without(base(), "exp"), jwt.SigningMethodRS256, priv, kid),
		"HS256":          sign(base(), jwt.SigningMethodHS256, []byte("secret-secret-secret-secret-32by"), kid),
		"none":           sign(base(), jwt.SigningMethodNone, jwt.UnsafeAllowNoneSignatureType, kid),
		"unknown kid":    sign(base(), jwt.SigningMethodRS256, other, "not-a-kid"),
		"no kid":         sign(base(), jwt.SigningMethodRS256, priv, ""),
		"foreign signer": sign(base(), jwt.SigningMethodRS256, other, kid),
		"empty":          "",
	}
	v := &auth.KeySetVerifier{Issuer: testIssuer, ClientID: testClient, Key: s.PublicKey}
	for name, tok := range cases {
		if _, err := v.Verify(context.Background(), tok); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
}

func mustKeyFile(t *testing.T, k *rsa.PrivateKey) string {
	t.Helper()
	der, _ := x509.MarshalPKCS8PrivateKey(k)
	path := filepath.Join(t.TempDir(), "signer")
	if err := os.WriteFile(path, pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: der}), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func with(m jwt.MapClaims, k string, v any) jwt.MapClaims { m[k] = v; return m }

func without(m jwt.MapClaims, k string) jwt.MapClaims { delete(m, k); return m }

func TestSignerPublishesPreviousKeys(t *testing.T) {
	t.Parallel()
	oldPath, oldKey := writeKey(t, 2048)
	newPath, _ := writeKey(t, 2048)
	s, err := localauth.NewSigner(localauth.SignerConfig{
		Issuer: testIssuer, ClientID: testClient, KeyFile: newPath, PreviousKeys: []string{oldPath},
	})
	if err != nil {
		t.Fatal(err)
	}
	if s.PublicKey(localauth.KeyID(&oldKey.PublicKey)) == nil {
		t.Fatal("previous key must stay verifiable after rotation")
	}
	var doc struct{ Keys []json.RawMessage }
	_ = json.Unmarshal(s.JWKS(), &doc)
	if len(doc.Keys) != 2 {
		t.Fatalf("want 2 keys, got %d", len(doc.Keys))
	}
}
