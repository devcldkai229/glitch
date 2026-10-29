package unit_test

import (
	"context"
	"crypto/rand"
	"crypto/rsa"
	"testing"
	"time"

	"github.com/devcldkai229/glitch/services/identity/internal/auth"
	"github.com/golang-jwt/jwt/v5"
)

func newTestKey(t *testing.T) *rsa.PrivateKey {
	t.Helper()
	k, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	return k
}

func mintAccess(t *testing.T, priv *rsa.PrivateKey, iss, client, sub string, exp time.Time) string {
	t.Helper()
	claims := jwt.MapClaims{
		"sub":       sub,
		"iss":       iss,
		"client_id": client,
		"token_use": "access",
		"iat":       exp.Add(-time.Hour).Unix(),
		"exp":       exp.Unix(),
	}
	tok := jwt.NewWithClaims(jwt.SigningMethodRS256, claims)
	tok.Header["kid"] = "test-kid"
	s, err := tok.SignedString(priv)
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func TestStaticVerifier_Valid(t *testing.T) {
	priv := newTestKey(t)
	iss := "https://cognito-idp.ap-southeast-1.amazonaws.com/pool"
	client := "client-1"
	v := &auth.StaticVerifier{Issuer: iss, ClientID: client, PublicKey: &priv.PublicKey}
	tok := mintAccess(t, priv, iss, client, "sub-1", time.Now().Add(time.Hour))
	c, err := v.Verify(context.Background(), "Bearer "+tok)
	if err != nil {
		t.Fatal(err)
	}
	if c.Subject != "sub-1" || c.TokenUse != "access" {
		t.Fatalf("claims=%+v", c)
	}
}

func TestStaticVerifier_RejectIDToken(t *testing.T) {
	priv := newTestKey(t)
	iss := "https://cognito-idp.ap-southeast-1.amazonaws.com/pool"
	client := "client-1"
	v := &auth.StaticVerifier{Issuer: iss, ClientID: client, PublicKey: &priv.PublicKey}
	claims := jwt.MapClaims{
		"sub": "sub-1", "iss": iss, "aud": client, "token_use": "id",
		"exp": time.Now().Add(time.Hour).Unix(),
	}
	tok := jwt.NewWithClaims(jwt.SigningMethodRS256, claims)
	s, _ := tok.SignedString(priv)
	if _, err := v.Verify(context.Background(), s); err == nil {
		t.Fatal("expected id token rejection")
	}
}

func TestStaticVerifier_WrongClient(t *testing.T) {
	priv := newTestKey(t)
	iss := "https://cognito-idp.ap-southeast-1.amazonaws.com/pool"
	v := &auth.StaticVerifier{Issuer: iss, ClientID: "expected", PublicKey: &priv.PublicKey}
	tok := mintAccess(t, priv, iss, "other", "sub-1", time.Now().Add(time.Hour))
	if _, err := v.Verify(context.Background(), tok); err == nil {
		t.Fatal("expected client_id rejection")
	}
}

func TestStaticVerifier_AlgNone(t *testing.T) {
	priv := newTestKey(t)
	iss := "https://fixture.example/pool"
	v := &auth.StaticVerifier{Issuer: iss, ClientID: "c", PublicKey: &priv.PublicKey}
	header := "eyJhbGciOiJub25lIn0"
	payload := "eyJzdWIiOiJ1MSIsImlzcyI6Imh0dHBzOi8vZml4dHVyZS5leGFtcGxlL3Bvb2wiLCJjbGllbnRfaWQiOiJjIiwiZXhwIjo5OTk5OTk5OTk5LCJ0b2tlbl91c2UiOiJhY2Nlc3MifQ"
	if _, err := v.Verify(context.Background(), header+"."+payload+"."); err == nil {
		t.Fatal("expected alg=none rejection")
	}
}

func TestStaticVerifier_Expired(t *testing.T) {
	priv := newTestKey(t)
	iss := "https://cognito-idp.ap-southeast-1.amazonaws.com/pool"
	client := "client-1"
	v := &auth.StaticVerifier{Issuer: iss, ClientID: client, PublicKey: &priv.PublicKey}
	tok := mintAccess(t, priv, iss, client, "sub-1", time.Now().Add(-time.Hour))
	if _, err := v.Verify(context.Background(), tok); err == nil {
		t.Fatal("expected expired rejection")
	}
}
