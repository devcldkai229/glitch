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
	"os"
	"sync/atomic"
	"testing"
	"time"

	"github.com/devcldkai229/glitch/services/gateway-auth/internal/application/verify"
	"github.com/devcldkai229/glitch/services/gateway-auth/internal/config"
	"github.com/golang-jwt/jwt/v5"
)

func TestConfig_JWKS_DerivesIssuer(t *testing.T) {
	t.Setenv("AUTH_MODE", "jwks")
	t.Setenv("COGNITO_REGION", "ap-southeast-1")
	t.Setenv("COGNITO_USER_POOL_ID", "ap-southeast-1_Example")
	t.Setenv("COGNITO_CLIENT_ID", "client123")
	os.Unsetenv("COGNITO_ISSUER")
	os.Unsetenv("JWKS_URL")

	cfg, err := config.Load("8080")
	if err != nil {
		t.Fatal(err)
	}
	wantIssuer := "https://cognito-idp.ap-southeast-1.amazonaws.com/ap-southeast-1_Example"
	if cfg.Issuer != wantIssuer {
		t.Fatalf("issuer=%q", cfg.Issuer)
	}
	if cfg.JWKSURL != wantIssuer+"/.well-known/jwks.json" {
		t.Fatalf("jwks=%q", cfg.JWKSURL)
	}
}

func TestConfig_JWKS_RejectsHTTPIssuer(t *testing.T) {
	t.Setenv("AUTH_MODE", "jwks")
	t.Setenv("COGNITO_CLIENT_ID", "client123")
	t.Setenv("COGNITO_ISSUER", "http://evil.example/pool")
	t.Setenv("JWKS_URL", "http://evil.example/pool/.well-known/jwks.json")
	os.Unsetenv("COGNITO_REGION")
	os.Unsetenv("COGNITO_USER_POOL_ID")

	if _, err := config.Load("8080"); err == nil {
		t.Fatal("expected rejection of non-cognito issuer")
	}
}

func TestConfig_JWKS_MismatchRegionPool(t *testing.T) {
	t.Setenv("AUTH_MODE", "jwks")
	t.Setenv("COGNITO_REGION", "ap-southeast-1")
	t.Setenv("COGNITO_USER_POOL_ID", "ap-southeast-1_Example")
	t.Setenv("COGNITO_CLIENT_ID", "client123")
	t.Setenv("COGNITO_ISSUER", "https://cognito-idp.ap-southeast-1.amazonaws.com/other")
	t.Setenv("JWKS_URL", "https://cognito-idp.ap-southeast-1.amazonaws.com/other/.well-known/jwks.json")

	if _, err := config.Load("8080"); err == nil {
		t.Fatal("expected mismatch error")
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

	issuer := "https://cognito-idp.ap-southeast-1.amazonaws.com/ap-southeast-1_Example"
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

	issuer := "https://cognito-idp.ap-southeast-1.amazonaws.com/ap-southeast-1_Example"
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
