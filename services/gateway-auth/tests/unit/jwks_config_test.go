package unit_test

import (
	"context"
	"crypto/rand"
	"crypto/rsa"
	"encoding/base64"
	"encoding/json"
	"math/big"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	"github.com/devcldkai229/glitch/services/gateway-auth/internal/application/verify"
	"github.com/devcldkai229/glitch/services/gateway-auth/internal/config"
	"github.com/golang-jwt/jwt/v5"
)

func TestConfig_JWKS_IdentityIssuer(t *testing.T) {
	t.Setenv("AUTH_MODE", "jwks")
	t.Setenv("AUTH_ISSUER", "https://auth.glitch.local")
	t.Setenv("AUTH_CLIENT_ID", "glitch-web")
	t.Setenv("JWKS_URL", "http://host.docker.internal:8081/.well-known/jwks.json")
	cfg, err := config.Load("8080")
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Issuer != "https://auth.glitch.local" || cfg.ClientID != "glitch-web" {
		t.Fatalf("cfg=%+v", cfg)
	}
}

func TestConfig_JWKS_RejectsBadSettings(t *testing.T) {
	cases := map[string][3]string{
		"http issuer":       {"http://auth.glitch.local", "glitch-web", "http://localhost:8081/.well-known/jwks.json"},
		"missing client":    {"https://auth.glitch.local", "", "http://localhost:8081/.well-known/jwks.json"},
		"missing jwks":      {"https://auth.glitch.local", "glitch-web", ""},
		"http remote jwks":  {"https://auth.glitch.local", "glitch-web", "http://evil.example/jwks.json"},
		"issuer with query": {"https://auth.glitch.local?x=1", "glitch-web", "http://localhost:8081/.well-known/jwks.json"},
	}
	for name, v := range cases {
		t.Run(name, func(t *testing.T) {
			t.Setenv("AUTH_MODE", "jwks")
			t.Setenv("AUTH_ISSUER", v[0])
			t.Setenv("AUTH_CLIENT_ID", v[1])
			t.Setenv("JWKS_URL", v[2])
			if _, err := config.Load("8080"); err == nil {
				t.Fatal("expected rejection")
			}
		})
	}
}

func TestJWKSVerifier_ValidAccessToken(t *testing.T) {
	priv, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	kid := "test-kid-1"
	n := base64.RawURLEncoding.EncodeToString(priv.N.Bytes())
	e := base64.RawURLEncoding.EncodeToString(big.NewInt(int64(priv.E)).Bytes())
	doc, _ := json.Marshal(map[string]any{
		"keys": []map[string]string{{
			"kid": kid, "kty": "RSA", "alg": "RS256", "use": "sig", "n": n, "e": e,
		}},
	})

	var hits atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		hits.Add(1)
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write(doc)
	}))
	t.Cleanup(srv.Close)

	issuer := "https://auth.glitch.test"
	clientID := "client123"
	v := &verify.JWKSVerifier{
		Issuer:     issuer,
		ClientID:   clientID,
		JWKSURL:    srv.URL,
		TTL:        time.Hour,
		MinRefresh: time.Minute,
		Client:     srv.Client(),
	}

	now := time.Now()
	claims := jwt.MapClaims{
		"sub":       "user-1",
		"iss":       issuer,
		"client_id": clientID,
		"token_use": "access",
		"iat":       now.Unix(),
		"exp":       now.Add(time.Hour).Unix(),
	}
	token := jwt.NewWithClaims(jwt.SigningMethodRS256, claims)
	token.Header["kid"] = kid
	tok, err := token.SignedString(priv)
	if err != nil {
		t.Fatal(err)
	}
	got, err := v.Verify(context.Background(), "Bearer "+tok)
	if err != nil {
		t.Fatalf("verify: %v", err)
	}
	if got.Subject != "user-1" {
		t.Fatalf("subject=%q", got.Subject)
	}
	if hits.Load() != 1 {
		t.Fatalf("jwks hits=%d", hits.Load())
	}

	// Second verify should use cache (TTL) — no extra JWKS fetch.
	if _, err := v.Verify(context.Background(), "Bearer "+tok); err != nil {
		t.Fatal(err)
	}
	if hits.Load() != 1 {
		t.Fatalf("expected cached jwks, hits=%d", hits.Load())
	}
}

func TestJWKSVerifier_ThrottleUnknownKid(t *testing.T) {
	priv, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	kid := "known"
	n := base64.RawURLEncoding.EncodeToString(priv.N.Bytes())
	e := base64.RawURLEncoding.EncodeToString(big.NewInt(int64(priv.E)).Bytes())
	doc, _ := json.Marshal(map[string]any{
		"keys": []map[string]string{{
			"kid": kid, "kty": "RSA", "alg": "RS256", "use": "sig", "n": n, "e": e,
		}},
	})
	var hits atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		hits.Add(1)
		_, _ = w.Write(doc)
	}))
	t.Cleanup(srv.Close)

	issuer := "https://auth.glitch.test"
	v := &verify.JWKSVerifier{
		Issuer:     issuer,
		ClientID:   "client123",
		JWKSURL:    srv.URL,
		TTL:        time.Millisecond, // expire quickly
		MinRefresh: time.Hour,        // but throttle refresh
		Client:     srv.Client(),
	}

	now := time.Now()
	good := jwt.MapClaims{
		"sub": "u", "iss": issuer, "client_id": "client123", "token_use": "access",
		"iat": now.Unix(), "exp": now.Add(time.Hour).Unix(),
	}
	tokGood := jwt.NewWithClaims(jwt.SigningMethodRS256, good)
	tokGood.Header["kid"] = kid
	s, _ := tokGood.SignedString(priv)
	if _, err := v.Verify(context.Background(), s); err != nil {
		t.Fatal(err)
	}

	bad := jwt.NewWithClaims(jwt.SigningMethodRS256, good)
	bad.Header["kid"] = "unknown"
	sBad, _ := bad.SignedString(priv)
	if _, err := v.Verify(context.Background(), sBad); err == nil {
		t.Fatal("expected unknown kid")
	}
	if hits.Load() != 1 {
		t.Fatalf("throttle failed, hits=%d", hits.Load())
	}
}

// The fixture mode minted tokens without a login; it must not come back.
func TestConfig_RejectsFixtureMode(t *testing.T) {
	t.Setenv("AUTH_MODE", "fixture")
	t.Setenv("AUTH_ISSUER", "https://auth.glitch.local")
	t.Setenv("AUTH_CLIENT_ID", "glitch-web")
	t.Setenv("JWKS_URL", "http://localhost:8081/.well-known/jwks.json")
	if _, err := config.Load("8080"); err == nil {
		t.Fatal("AUTH_MODE=fixture must fail at startup")
	}
}

func TestConfig_DefaultsToJWKS(t *testing.T) {
	t.Setenv("AUTH_MODE", "")
	t.Setenv("AUTH_ISSUER", "")
	t.Setenv("AUTH_CLIENT_ID", "")
	t.Setenv("JWKS_URL", "")
	if _, err := config.Load("8080"); err == nil {
		t.Fatal("no settings must fail closed, not fall back to a local key")
	}
}
