package unit_test

import (
	"context"
	"crypto/rand"
	"crypto/rsa"
	"testing"
	"time"

	"github.com/devcldkai229/glitch/services/gateway-auth/internal/application/fixture"
	"github.com/devcldkai229/glitch/services/gateway-auth/internal/application/verify"
	"github.com/golang-jwt/jwt/v5"
)

func TestStaticVerifier_ValidToken(t *testing.T) {
	keys, err := fixture.Ensure("https://fixture.glitch.local/local", "glitch-local-client")
	if err != nil {
		t.Fatal(err)
	}
	v := &verify.StaticVerifier{
		Issuer:    keys.Issuer,
		ClientID:  keys.Client,
		PublicKey: keys.Public,
		KeyID:     keys.KeyID,
	}
	tok, err := keys.MintAccessToken("user-1", time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	claims, err := v.Verify(context.Background(), "Bearer "+tok)
	if err != nil {
		t.Fatalf("verify: %v", err)
	}
	if claims.Subject != "user-1" {
		t.Fatalf("subject=%q", claims.Subject)
	}
	if claims.TokenUse != "access" {
		t.Fatalf("token_use=%q", claims.TokenUse)
	}
}

func TestStaticVerifier_Expired(t *testing.T) {
	keys, err := fixture.Ensure("https://fixture.glitch.local/local", "glitch-local-client")
	if err != nil {
		t.Fatal(err)
	}
	v := &verify.StaticVerifier{
		Issuer:    keys.Issuer,
		ClientID:  keys.Client,
		PublicKey: keys.Public,
	}
	now := time.Now()
	claims := jwt.MapClaims{
		"sub":       "user-1",
		"iss":       keys.Issuer,
		"client_id": keys.Client,
		"token_use": "access",
		"iat":       now.Add(-2 * time.Hour).Unix(),
		"exp":       now.Add(-time.Hour).Unix(),
	}
	token := jwt.NewWithClaims(jwt.SigningMethodRS256, claims)
	token.Header["kid"] = keys.KeyID
	tok, err := token.SignedString(keys.Private)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := v.Verify(context.Background(), tok); err == nil {
		t.Fatal("expected expired error")
	}
}

func TestStaticVerifier_AlgNone(t *testing.T) {
	keys, err := fixture.Ensure("https://fixture.glitch.local/local", "glitch-local-client")
	if err != nil {
		t.Fatal(err)
	}
	v := &verify.StaticVerifier{
		Issuer:    keys.Issuer,
		ClientID:  keys.Client,
		PublicKey: keys.Public,
	}
	// Unsigned "none" token must be rejected by WithValidMethods(RS256).
	header := "eyJhbGciOiJub25lIn0" // {"alg":"none"}
	payload := "eyJzdWIiOiJ1MSIsImlzcyI6Imh0dHBzOi8vZml4dHVyZS5nbGl0Y2gubG9jYWwvbG9jYWwiLCJjbGllbnRfaWQiOiJnbGl0Y2gtbG9jYWwtY2xpZW50IiwiZXhwIjo5OTk5OTk5OTk5fQ"
	tok := header + "." + payload + "."
	if _, err := v.Verify(context.Background(), tok); err == nil {
		t.Fatal("expected alg=none rejection")
	}
}

func TestStaticVerifier_WrongIssuer(t *testing.T) {
	keys, err := fixture.Ensure("https://fixture.glitch.local/local", "glitch-local-client")
	if err != nil {
		t.Fatal(err)
	}
	v := &verify.StaticVerifier{
		Issuer:    keys.Issuer,
		ClientID:  keys.Client,
		PublicKey: keys.Public,
	}
	now := time.Now()
	claims := jwt.MapClaims{
		"sub":       "user-1",
		"iss":       "https://evil.example",
		"client_id": keys.Client,
		"token_use": "access",
		"iat":       now.Unix(),
		"exp":       now.Add(time.Hour).Unix(),
	}
	token := jwt.NewWithClaims(jwt.SigningMethodRS256, claims)
	tok, err := token.SignedString(keys.Private)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := v.Verify(context.Background(), tok); err == nil {
		t.Fatal("expected wrong issuer rejection")
	}
}

func TestStaticVerifier_WrongClientID(t *testing.T) {
	keys, err := fixture.Ensure("https://fixture.glitch.local/local", "glitch-local-client")
	if err != nil {
		t.Fatal(err)
	}
	v := &verify.StaticVerifier{
		Issuer:    keys.Issuer,
		ClientID:  keys.Client,
		PublicKey: keys.Public,
	}
	now := time.Now()
	claims := jwt.MapClaims{
		"sub":       "user-1",
		"iss":       keys.Issuer,
		"client_id": "other-client",
		"token_use": "access",
		"iat":       now.Unix(),
		"exp":       now.Add(time.Hour).Unix(),
	}
	token := jwt.NewWithClaims(jwt.SigningMethodRS256, claims)
	tok, err := token.SignedString(keys.Private)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := v.Verify(context.Background(), tok); err == nil {
		t.Fatal("expected wrong client_id rejection")
	}
}

func TestStaticVerifier_MissingToken(t *testing.T) {
	priv, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	v := &verify.StaticVerifier{
		Issuer:    "https://fixture.glitch.local/local",
		ClientID:  "glitch-local-client",
		PublicKey: &priv.PublicKey,
	}
	if _, err := v.Verify(context.Background(), ""); err == nil {
		t.Fatal("expected missing token")
	}
}

func TestStaticVerifier_RejectsIDToken(t *testing.T) {
	keys, err := fixture.Ensure("https://fixture.glitch.local/local", "glitch-local-client")
	if err != nil {
		t.Fatal(err)
	}
	v := &verify.StaticVerifier{
		Issuer:    keys.Issuer,
		ClientID:  keys.Client,
		PublicKey: keys.Public,
	}
	now := time.Now()
	claims := jwt.MapClaims{
		"sub":       "user-1",
		"iss":       keys.Issuer,
		"aud":       keys.Client,
		"token_use": "id",
		"iat":       now.Unix(),
		"exp":       now.Add(time.Hour).Unix(),
	}
	token := jwt.NewWithClaims(jwt.SigningMethodRS256, claims)
	tok, err := token.SignedString(keys.Private)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := v.Verify(context.Background(), tok); err == nil {
		t.Fatal("expected id token rejection")
	}
}

func TestStaticVerifier_RejectsAudOnlyWithoutClientID(t *testing.T) {
	keys, err := fixture.Ensure("https://fixture.glitch.local/local", "glitch-local-client")
	if err != nil {
		t.Fatal(err)
	}
	v := &verify.StaticVerifier{
		Issuer:    keys.Issuer,
		ClientID:  keys.Client,
		PublicKey: keys.Public,
	}
	now := time.Now()
	claims := jwt.MapClaims{
		"sub":       "user-1",
		"iss":       keys.Issuer,
		"aud":       keys.Client,
		"token_use": "access",
		"iat":       now.Unix(),
		"exp":       now.Add(time.Hour).Unix(),
	}
	token := jwt.NewWithClaims(jwt.SigningMethodRS256, claims)
	tok, err := token.SignedString(keys.Private)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := v.Verify(context.Background(), tok); err == nil {
		t.Fatal("expected missing client_id rejection")
	}
}
